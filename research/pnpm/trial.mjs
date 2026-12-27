import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { readLockfile, researchLockfileSha256, resolveCommit } from './inputs.mjs'
import { load, walk, isMap } from './lockfile.mjs'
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
  return analyze(load(lock))
}

function analyze(input) {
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

export function trial({repo,base,history,configs}) {
  if (!repo || !base) throw Error('expected REPO and BASE')
  const sha = resolveCommit(repo,base)
  const input = load(readLockfile(repo,sha),history ? [repo,sha] : [])
  const graph = analyze(input)
  const result = {sha,researchLockfileSha256:researchLockfileSha256(),...graph}
  if (configs) {
    const { compareRules } = createRequire(import.meta.url)('./rules.mjs')
    const gaps = new Set()
    result.rows = compareRules(input,configs[0],configs[1],gaps)
    result.gaps = [...gaps]
  }
  if (history) result.history = input.graph.History
  return result
}

if (import.meta.main) {
  const {REPO,BASE,HISTORY,BEFORE,AFTER} = process.env
  const configs = process.argv[2] === "policy"
    ? [BEFORE,AFTER].map(file => readFileSync(file,"utf8")) : undefined
  console.log(JSON.stringify(trial({repo:REPO,base:BASE,configs,history:HISTORY === '1'}),null,2))
}
