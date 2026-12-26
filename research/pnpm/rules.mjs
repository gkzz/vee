import JSON5 from 'json5'
import { load, isMap, sections } from './diff.mjs'

const namePattern = /^(@[\w.-]+\/)?[\w.-]+$/
const fields = ['automerge','dependencyDashboardApproval','groupName']
const matchers = ['matchManagers','matchPackageNames','matchDepTypes','matchUpdateTypes']
function configGaps(config) {
  const gaps = new Set()
  for (const key of Object.keys(config)) {
    if (!['$schema','packageRules','description'].includes(key))
      gaps.add(key === 'extends' ? 'unresolved presets' : 'unsupported option: '+key)
  }
  return gaps
}

function settings(config, values, gaps) {
  const local = {}
  for (const [i,rule] of config.packageRules.entries()) {
    let skip = false, unsupported = !matchers.some(key => Object.hasOwn(rule,key))
    for (const key of Object.keys(rule)) {
      if (fields.includes(key) || key === 'description') continue
      const list = rule[key]
      if (!matchers.includes(key) || !Array.isArray(list) || !list.length ||
          !list.every(x => typeof x === 'string' && namePattern.test(x))) unsupported = true
      else if (key === 'matchPackageNames' || key === 'matchDepTypes') {
        if (!list.some(item => item.toLowerCase() === values[key].toLowerCase())) skip = true
      } else if (!list.includes(values[key])) skip = true
    }
    if (skip) continue
    if (unsupported) {
      gaps.add('unsupported conditions in rule '+i)
      continue
    }
    for (const key of fields) {
      if (!Object.hasOwn(rule,key)) continue
      const value = rule[key]
      if (key === 'groupName' ? value === null || typeof value === 'string' : typeof value === 'boolean')
        local[key] = value
      else gaps.add('invalid '+key+' in rule '+i)
    }
  }
  const unknown = {unknown:gaps.size ? [...gaps] : ['no explicit setting']}
  const effective = Object.fromEntries(fields.map(key =>
    [key,!gaps.size && Object.hasOwn(local,key) ? local[key] : unknown]))
  return {...effective, local}
}

export function policy(lock, before, after, gaps = new Set()) {
  const {doc,importer} = load(lock)
  const root = doc.importers[importer]
  if (!isMap(root)) throw Error('invalid importer')
  const configs = [before,after].map(text => {
    const config = JSON5.parse(text)
    if (!isMap(config)) throw Error('expected configuration objects')
    if (!Object.hasOwn(config,'packageRules')) config.packageRules = []
    if (!Array.isArray(config.packageRules)) throw Error('invalid packageRules')
    if (!config.packageRules.every(isMap)) throw Error('invalid rule')
    return config
  })
  const globalGaps = configs.map(configGaps)
  const prefixes = ['before: ','after: ']
  globalGaps.forEach((reasons,i) => {
    for (const reason of reasons) gaps.add(prefixes[i]+reason)
  })
  const rows = []
  for (const section of sections) {
    if (!Object.hasOwn(root,section)) continue
    const deps = root[section]
    if (!isMap(deps)) throw Error('invalid '+section)
    for (const name of Object.keys(deps).sort()) {
      for (const type of ['major','minor','patch']) {
        const values = {matchManagers:'npm',matchPackageNames:name,
          matchDepTypes:section,matchUpdateTypes:type}
        const [a,b] = configs.map((config,i) => {
          const reasons = new Set(globalGaps[i])
          const result = settings(config,values,reasons)
          for (const reason of reasons) gaps.add(prefixes[i]+reason)
          return result
        })
        const indeterminate = fields.filter(k => a[k]?.unknown || b[k]?.unknown)
        rows.push({name,section,type,before:a,after:b,
          changed:fields.filter(k => !indeterminate.includes(k) && a[k] !== b[k]),
          localChanged:fields.filter(k => a.local[k] !== b.local[k]),
          indeterminate})
      }
    }
  }
  return rows
}
