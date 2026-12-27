import { execFileSync } from 'node:child_process'

export const isMap = x => x && typeof x === 'object' && !Array.isArray(x)
export const sorted = xs => [...new Set(xs)].sort()
export const pathKey = path => JSON.stringify(path.map(n => n.name))
export const sections = ['dependencies', 'devDependencies', 'optionalDependencies']

export class UnsupportedInput extends Error {}

export function load(text, historyArgs = []) {
  const graph = JSON.parse(execFileSync(process.env.GRAPH_BIN,historyArgs,{
    input:text, encoding:'utf8', maxBuffer:64*1024*1024
  }))
  if (typeof graph.Error === 'string') throw new UnsupportedInput(graph.Error)
  const overrides = graph.InvalidOverrides ? [] :
    Object.fromEntries((graph.OverrideKeys ?? []).map(key => [key,graph.Overrides[key]]))
  return {graph, importer:graph.Importer, doc:{importers:graph.Importers, overrides}}
}

// Expand parent indices only for private consumers. Go has already resolved
// every edge, including cycle boundaries and paths blocked by invalid input.
export function walk({graph}, side, report) {
  const paths = new Map(), blocked = new Set(), cycles = new Map()
  const indexed = [[]]
  for (const {Parent, Name:name, Refs:refs, Reason:reason, Cycle} of graph.Steps) {
    const parent = indexed[Parent]
    if (reason) {
      const path = name === null ? parent : [...parent,{name}]
      indexed.push(path)
      blocked.add(pathKey(path))
      if (reason === 'ambiguous') report.ambiguous.push({side,path,refs})
      else report.unsupported.push({side,path,reason,refs})
      continue
    }
    const {ref,section} = refs[0]
    const version = ref.split('(')[0]
    const path = [...parent,{name,version,id:name+'@'+ref,section,context:ref.slice(version.length)}]
    indexed.push(path)
    const key = pathKey(path)
    paths.set(key,path)
    if (Cycle) {
      cycles.set(key,Cycle-1)
      report.cycles.push({side,path,ancestor:Cycle-1})
    }
  }
  report.unvisited[side] = graph.Unvisited
  return {paths,blocked,cycles}
}
