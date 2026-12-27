import { execFileSync } from 'node:child_process'
import JSON5 from 'json5'
import { load, isMap, sections } from './lockfile.mjs'

function config(text) {
  const value = JSON5.parse(text)
  if (!isMap(value)) throw Error('expected configuration objects')
  if (!Object.hasOwn(value,'packageRules')) value.packageRules = []
  if (!Array.isArray(value.packageRules)) throw Error('invalid packageRules')
  if (!value.packageRules.every(isMap)) throw Error('invalid rule')
  return {keys:Object.keys(value),rules:value.packageRules}
}

export function policy(lock, before, after, gaps = new Set()) {
  return compareRules(load(lock),before,after,gaps)
}

export function compareRules({doc,importer}, before, after, gaps) {
  const root = doc.importers[importer]
  if (!isMap(root)) throw Error('invalid importer')
  const deps = []
  for (const section of sections) {
    if (!Object.hasOwn(root,section)) continue
    if (!isMap(root[section])) throw Error('invalid '+section)
    for (const name of Object.keys(root[section]).sort()) deps.push({name,section})
  }
  const input = JSON.stringify({deps,before:config(before),after:config(after)}, (key,value) => {
    if (!key.isWellFormed() || (typeof value === 'string' && !value.isWellFormed()))
      throw Error('unpaired surrogate in policy input')
    if (typeof value === 'number' && !Number.isFinite(value)) throw Error('non-finite JSON5 number')
    return value
  })
  const result = JSON.parse(execFileSync(process.env.POLICY_BIN,[],{
    input,encoding:'utf8',maxBuffer:64*1024*1024
  }))
  for (const gap of result.gaps) gaps.add(gap)
  return result.rows
}
