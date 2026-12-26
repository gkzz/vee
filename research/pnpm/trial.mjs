import { git, load, walk, isMap } from './diff.mjs'
import semver from 'semver'

const namePattern = /^(@[\w.-]+\/)?[\w.-]+$/
function selectorMatch(selector) {
  const parts = selector.split('>')
  const child = parts.pop()
  if (!namePattern.test(child) || parts.length > 1) return
  if (!parts.length) return path => path.at(-1).name === child
  const parent = parts[0]
  const split = parent.lastIndexOf('@')
  const name = split > 0 ? parent.slice(0,split) : parent
  const range = split > 0 ? parent.slice(split+1) : '*'
  if (!namePattern.test(name) || !range || !semver.validRange(range)) return
  return path => path.at(-1).name === child && path.at(-2)?.name === name &&
    semver.satisfies(path.at(-2).version, range)
}

export function impact(lock) {
  const input = load(lock)
  const coverage = {unsupported:[], ambiguous:[], cycles:[], unvisited:{}}
  const graph = walk(input, 'base', coverage)
  const paths = [...graph.paths.values()]
  const overrides = input.doc.overrides ?? {}
  if (!isMap(overrides)) throw Error('invalid lockfile overrides')
  const matches = [], checks = []
  for (const [selector,target] of Object.entries(overrides)) {
    const match = selectorMatch(selector)
    if (!match || typeof target !== 'string') {
      coverage.unsupported.push({selector, reason:'unsupported override'})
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
  const entries = [], gaps = []
  const run = (...args) => git(repo,...args).trim()
  if (run('rev-parse','--is-shallow-repository') === 'true') gaps.push('shallow history')
  const commits = run('rev-list','--first-parent','-n','21',sha,'--','pnpm-lock.yaml')
    .split('\n').filter(Boolean)
  if (commits.length > 20) gaps.push('20 commit limit')
  const names = versions(lock).packages
  const snapshot = rev => versions(git(repo,'cat-file','blob',rev+':pnpm-lock.yaml'))
  for (const commit of commits.slice(0,20)) {
    try {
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
        if (a !== b) changes.push({selector,before:a,after:b})
      }
      if (changes.length) entries.push({commit,subject:run('show','-s','--format=%s',commit),changes})
    } catch {
      gaps.push(commit+': missing parent, missing lockfile or unsupported graph')
    }
  }
  return {entries,gaps}
}

export function trial({repo,base,history}) {
  if (!repo || !base) throw Error('expected REPO and BASE')
  const sha = git(repo,'rev-parse','--verify','--end-of-options',base+'^{commit}').trim()
  const lock = git(repo,'cat-file','blob',sha+':pnpm-lock.yaml')
  const result = {sha,...impact(lock)}
  if (history) {
    try { result.history = context(repo,sha,lock) }
    catch { result.history = {entries:[],gaps:['history unavailable or incomplete graph']} }
  }
  return result
}

if (import.meta.main) {
  const {REPO,BASE,HISTORY} = process.env
  console.log(JSON.stringify(trial({repo:REPO,base:BASE,history:HISTORY === '1'}),null,2))
}
