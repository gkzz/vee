import { isDeepStrictEqual } from 'node:util'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { git, load, walk, isMap, researchLockfileSha256 } from './diff.mjs'
import semver from 'semver'

const namePattern = /^(@[\w.-]+\/)?[\w.-]+$/
function selectorMatch(selector) {
  const delimiter = selector.lastIndexOf('>')
  const child = selector.slice(delimiter+1)
  if (!namePattern.test(child)) return
  if (delimiter < 0) return path => path.at(-1).name === child
  const parent = selector.slice(0,delimiter)
  const split = parent.lastIndexOf('@')
  const name = split > 0 ? parent.slice(0,split) : parent
  const range = split > 0 ? parent.slice(split+1) : null
  if (!namePattern.test(name) || range === '' || (range && !semver.validRange(range))) return
  return path => path.at(-1).name === child && path.at(-2)?.name === name &&
    (range === null || semver.satisfies(path.at(-2).version, range))
}

export function impact(lock) {
  const input = load(lock)
  const coverage = {unsupported:[], unsupportedOverrides:[], ambiguous:[], cycles:[], unvisited:{}}
  const graph = walk(input, 'base', coverage)
  const paths = [...graph.paths.values()]
  const overrides = input.doc.overrides ?? {}
  if (!isMap(overrides)) throw Error('invalid lockfile overrides')
  const matches = [], checks = []
  for (const [selector,target] of Object.entries(overrides)) {
    const match = selectorMatch(selector)
    if (!match || typeof target !== 'string') {
      coverage.unsupportedOverrides.push({selector, reason:'unsupported override'})
      continue
    }
    const hits = paths.filter(match)
    for (const path of hits) matches.push({selector,target,path:path.map(n => n.id)})
    checks.push({selector, check:hits.length ? 'Recheck these paths after updating.' :
      'Check why no observed path matches.'})
  }
  return {paths:paths.map(path => path.map(n => n.id)), matches, checks, coverage}
}

function versions(lock) {
  const graph = impact(lock)
  if (graph.coverage.unsupported.length || graph.coverage.ambiguous.length)
    throw Error('incomplete graph')
  const packages = new Map()
  for (const path of graph.paths) {
    const id = path.at(-1).split('(')[0]
    const name = id.slice(0,id.lastIndexOf('@'))
    if (!packages.has(name)) packages.set(name,new Set())
    packages.get(name).add(id.slice(name.length+1))
  }
  return {packages, overrides:load(lock).doc.overrides ?? {}}
}

function context(repo, sha, lock) {
  const entries = [], gaps = [], boundaries = []
  const run = (...args) => git(repo,...args).trim()
  if (run('rev-parse','--is-shallow-repository') === 'true') gaps.push('shallow history')
  const commits = run('rev-list','--first-parent','-n','21',sha,'--','pnpm-lock.yaml')
    .split('\n').filter(Boolean)
  if (commits.length > 20) gaps.push('20 commit limit')
  const names = versions(lock).packages
  function snapshot(rev) {
    const text = git(repo,'cat-file','blob',rev+':pnpm-lock.yaml')
    try { return versions(text) }
    catch { throw Error('unsupported snapshot at '+rev) }
  }
  for (const commit of commits.slice(0,20)) {
    try {
      // A shallow boundary hides parents from rev-list but retains the raw headers.
      const headers = run('cat-file','commit',commit).split('\n\n',1)[0]
      if (!/^parent /m.test(headers)) {
        boundaries.push({commit,reason:'root commit'})
        continue
      }
      if (!run('ls-tree',commit+'^1','--','pnpm-lock.yaml')) {
        boundaries.push({commit,reason:'lockfile added'})
        continue
      }
      const before = snapshot(commit+'^1'), after = snapshot(commit)
      const changes = []
      for (const name of names.keys()) {
        const a = [...before.packages.get(name) ?? []].sort()
        const b = [...after.packages.get(name) ?? []].sort()
        if (a.join() !== b.join()) changes.push({name,before:a,after:b})
      }
      for (const selector of new Set([...Object.keys(before.overrides),...Object.keys(after.overrides)])) {
        const value = obj => Object.hasOwn(obj,selector) ? obj[selector] : null
        const a = value(before.overrides), b = value(after.overrides)
        if (!isDeepStrictEqual(a,b)) changes.push({selector,before:a,after:b})
      }
      if (changes.length) entries.push({commit,subject:run('show','-s','--format=%s',commit),changes})
    } catch (error) {
      gaps.push(commit+': '+(error.code || error.status ? 'missing parent or snapshot' : error.message))
    }
  }
  return {entries,gaps,boundaries}
}

export function trial({repo,base,history,configs}) {
  if (!repo || !base) throw Error('expected REPO and BASE')
  const sha = git(repo,'rev-parse','--verify','--end-of-options',base+'^{commit}').trim()
  const lock = git(repo,'cat-file','blob',sha+':pnpm-lock.yaml')
  const result = {sha,researchLockfileSha256:researchLockfileSha256(),...impact(lock)}
  if (configs) {
    const { policy } = createRequire(import.meta.url)('./rules.mjs')
    const gaps = new Set()
    result.rows = policy(lock,configs[0],configs[1],gaps)
    result.gaps = [...gaps]
  }
  if (history) {
    try { result.history = context(repo,sha,lock) }
    catch { result.history = {entries:[],boundaries:[],gaps:['history unavailable or incomplete graph']} }
  }
  return result
}

if (import.meta.main) {
  const {REPO,BASE,HISTORY,BEFORE,AFTER} = process.env
  const configs = process.argv[2] === "policy"
    ? [BEFORE,AFTER].map(file => readFileSync(file,"utf8")) : undefined
  console.log(JSON.stringify(trial({repo:REPO,base:BASE,configs,history:HISTORY === '1'}),null,2))
}
