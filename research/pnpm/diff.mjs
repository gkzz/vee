import semver from 'semver'
import { git, readLockfile, researchLockfileSha256, resolveCommit } from './inputs.mjs'
import { UnsupportedInput, load, pathKey, sorted, walk } from './lockfile.mjs'

function direction(a,b) {
  if (!semver.valid(a) || !semver.valid(b)) return 'unknown'
  const order = semver.compare(a,b)
  return order > 0 ? 'downgrade' : order < 0 ? 'upgrade' : 'unknown'
}

function compare(before,after) {
  const r = {scope:'Reachable resolved versions only. Excludes declarations, settings, overrides and package metadata.',
    lockfileChanged:before !== after, importer:null, direct:[], transitive:[], added:[], removed:[],
    ambiguous:[], unsupported:[], cycles:[], unvisited:{}, status:'unsupported'}
  let a,b
  try {
    const left = load(before), right = load(after)
    if (left.importer !== right.importer) throw new UnsupportedInput('different importers')
    r.importer = left.importer
    a = walk(left,'before',r)
    b = walk(right,'after',r)
  } catch (e) {
    if (!(e instanceof UnsupportedInput)) throw e
    r.unsupported.push({reason:e.message})
    return r
  }
  const groups = new Map(), blocked = new Set([...a.blocked, ...b.blocked])
  const keys = sorted([...a.paths.keys(), ...b.paths.keys()])
  // Parents precede descendants. A gap on either side hides that subtree on both.
  const depth = k => (a.paths.get(k) || b.paths.get(k)).length
  keys.sort((x,y) => depth(x) - depth(y))
  for (const key of keys) {
    const old = a.paths.get(key), next = b.paths.get(key), path = old || next
    if (blocked.has(key) || blocked.has(pathKey(path.slice(0,-1)))) {
      blocked.add(key)
      continue
    }
    if (!old || !next) {
      r[old ? 'removed' : 'added'].push(path)
      continue
    }
    const from = old.at(-1), to = next.at(-1)
    if (from.context !== to.context) {
      blocked.add(key)
      r.unsupported.push({reason:'resolution context changed',before:old,after:next})
      continue
    }
    if (a.cycles.get(key) !== b.cycles.get(key)) {
      // The edge itself is comparable, but expansion diverges below it.
      blocked.add(key)
      r.unsupported.push({reason:'cycle boundary changed',before:old,after:next})
    }
    if (from.version === to.version) continue
    const row = {name:from.name,before:from.version,after:to.version,
      direction:direction(from.version,to.version)}
    const paths = {before:old,after:next}
    if (path.length === 1) {
      r.direct.push({...row,pathCount:1,paths:[paths]})
      continue
    }
    const transition = JSON.stringify([row.name,row.before,row.after])
    if (!groups.has(transition)) groups.set(transition,{...row,paths:[]})
    groups.get(transition).paths.push(paths)
  }
  for (const key of sorted(groups.keys())) {
    const row = groups.get(key)
    r.transitive.push({...row,pathCount:row.paths.length})
  }
  r.status = r.unsupported.length || r.ambiguous.length ? 'partial' : 'compared'
  return r
}

function render(r,stage) {
  if (stage === '4') return JSON.stringify(r,null,2)
  if (!['3a','3b'].includes(stage)) throw Error('expected stage 3a, 3b or 4')
  if (r.status === 'unsupported') return 'Unsupported input: ' + r.unsupported.at(-1).reason
  const lines = ['Direct dependencies']
  const show = x => lines.push('  ' + ({upgrade:'↑',downgrade:'↓',unknown:'?'})[x.direction]
    + ' ' + x.name + ' ' + x.before + ' → ' + x.after)
  r.direct.forEach(show)
  let direct = r.direct.length
  for (const [kind,mark] of [['added','+'],['removed','-']]) {
    for (const path of r[kind]) if (path.length === 1) {
      lines.push('  '+mark+' '+path[0].name+' '+path[0].version)
      direct++
    }
  }
  if (!direct) lines.push('  0 observed changes')
  lines.push('', 'Transitive dependencies')
  if (!r.transitive.length) lines.push('  No version changes on matched dependency paths.')
  else for (const kind of ['upgrade','downgrade','unknown']) {
    const count = r.transitive.filter(x => x.direction === kind).length
    if (count || kind !== 'unknown') lines.push('  '+count+' '+(kind === 'unknown' ?
      'unknown direction' : kind)+(count === 1 ? '' : 's'))
  }
  if (stage === '3b') r.transitive.filter(x => x.direction === 'downgrade').forEach(show)
  if (r.status === 'partial') {
    const reasons = r.unsupported.map(x => x.reason)
    if (r.ambiguous.length) reasons.push('ambiguous references')
    lines.push('', 'Incomplete comparison: '+sorted(reasons).join(', '),
      'Counts cover compared paths only.')
  }
  return lines.join('\n')
}

function review(repo,left,right) {
  const base = resolveCommit(repo,left), head = resolveCommit(repo,right)
  const mergeBase = git(repo,'merge-base','--all',base,head).trim()
  if (!/^[0-9a-f]+$/.test(mergeBase)) throw Error('expected one merge base')
  return {
    base, head, mergeBase, researchLockfileSha256: researchLockfileSha256(),
    ...compare(readLockfile(repo,mergeBase), readLockfile(repo,head))
  }
}
export { compare, render, review }
if (import.meta.main) {
  const [repo,base,head,stage] = process.argv.slice(2)
  try {
    if (!repo || !base || !head) throw Error('expected repository, base and head')
    const result = review(repo,base,head)
    console.log(render(result,stage))
    if (stage !== '4') console.log('Research lockfile SHA-256:',result.researchLockfileSha256)
    if (result.status === 'unsupported') process.exitCode = 2
  } catch (e) {
    console.error('Cannot compare local snapshots:',e.message)
    process.exitCode = 2
  }
}
