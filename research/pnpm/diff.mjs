import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import yaml from 'js-yaml'
import semver from 'semver'
import { execFileSync } from 'node:child_process'

const isMap = x => x && typeof x === 'object' && !Array.isArray(x)
const sorted = xs => [...new Set(xs)].sort()
const pathKey = path => JSON.stringify(path.map(n => n.name))
const sections = ['dependencies', 'devDependencies', 'optionalDependencies']
function load(text) {
  // Keep unquoted versions as strings. load rejects extra documents and duplicate keys.
  const doc = yaml.load(text, {schema: yaml.FAILSAFE_SCHEMA})
  if (doc?.lockfileVersion !== '9.0') throw Error('expected lockfileVersion 9.0')
  if (!isMap(doc.importers) || Object.keys(doc.importers).length !== 1)
    throw Error('expected one importer')
  const [importer] = Object.keys(doc.importers)
  return {doc, importer}
}

function walk({doc, importer}, side, report) {
  const paths = new Map(), blocked = new Set(), reached = new Set()
  const cycles = new Map()
  const snapshots = doc.snapshots === undefined ? {} : doc.snapshots
  if (!isMap(snapshots)) throw Error('invalid snapshots')
  let budget = 50000
  function gap(path, reason, refs = []) {
    blocked.add(pathKey(path))
    report.unsupported.push({side, path, reason, refs})
  }
  function visit(node, path) {
    if (!isMap(node)) return gap(path,'invalid dependency table')
    const edges = new Map()
    for (const section of sections) {
      if (!Object.hasOwn(node,section)) continue
      if (!isMap(node[section])) return gap(path,'invalid ' + section)
      for (const [name, value] of Object.entries(node[section])) {
        const ref = path.length ? value : value?.version
        if (!edges.has(name)) edges.set(name, [])
        edges.get(name).push({section, ref: typeof ref === 'string' ? ref : null})
      }
    }
    for (const name of sorted(edges.keys())) {
      if (--budget < 0) throw Error('path limit exceeded')
      const refs = edges.get(name), here = [...path, {name}]
      const {ref,section} = refs[0]
      if (refs.some(e => e.ref !== ref)) {
        blocked.add(pathKey(here))
        report.ambiguous.push({side, path:here, refs})
        continue
      }
      // Never strip context to find a snapshot. Only follow an exact edge.
      if (!ref || !/^(@[^/@\s]+\/)?[^/@\s]+$/.test(name) ||
          !/^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][a-zA-Z0-9.+-]+)?(?:\([^)]+\))*$/.test(ref)) {
        gap(here,'unsupported reference',refs)
        continue
      }
      const id = name + '@' + ref
      if (!Object.hasOwn(snapshots,id) || !isMap(snapshots[id])) {
        gap(here,'missing or invalid snapshot',refs)
        continue
      }
      if (path.length >= 100) {
        gap(here,'depth limit',refs)
        continue
      }
      reached.add(id)
      const version = ref.split('(')[0]
      const next = [...path, {name, version, id, section, context:ref.slice(version.length)}]
      const key = pathKey(next)
      paths.set(key,next)
      const ancestor = path.findIndex(n => n.id === id)
      if (ancestor >= 0) {
        cycles.set(key,ancestor)
        report.cycles.push({side,path:next,ancestor})
        continue
      }
      visit(snapshots[id],next)
    }
  }
  visit(doc.importers[importer],[])
  report.unvisited[side] = Object.keys(snapshots).filter(k => !reached.has(k)).sort()
  return {paths, blocked, cycles}
}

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
    if (left.importer !== right.importer) throw Error('different importers')
    r.importer = left.importer
    a = walk(left,'before',r)
    b = walk(right,'after',r)
  } catch (e) {
    r.unsupported.push({reason:e.reason || e.message})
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

function git(repo,...args) {
  return execFileSync('git',['--no-pager','--no-replace-objects','-c','core.fsmonitor=false',
    '-c','core.hooksPath=/dev/null','-C',repo,...args],{
    encoding:'utf8',maxBuffer:16*1024*1024,stdio:['ignore','pipe','pipe'],
    env:{PATH:process.env.PATH,GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1',
      GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'',GIT_TERMINAL_PROMPT:'0',GIT_OPTIONAL_LOCKS:'0'}
  })
}
export function researchLockfileSha256() {
  const bytes = readFileSync(new URL('./pnpm-lock.yaml',import.meta.url))
  return createHash('sha256').update(bytes).digest('hex')
}

function review(repo,left,right) {
  const resolve = rev => git(repo,'rev-parse','--verify','--end-of-options',rev+'^{commit}').trim()
  const base = resolve(left), head = resolve(right)
  const mergeBase = git(repo,'merge-base','--all',base,head).trim()
  if (!/^[0-9a-f]+$/.test(mergeBase)) throw Error('expected one merge base')
  const read = sha => git(repo,'cat-file','blob',sha+':pnpm-lock.yaml')
  return {base,head,mergeBase,researchLockfileSha256:researchLockfileSha256(),...compare(read(mergeBase),read(head))}
}
export { compare, render, review, git, load, walk, isMap, sections }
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
