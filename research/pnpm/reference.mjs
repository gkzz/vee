import yaml from 'js-yaml'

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

export { isMap, load, pathKey, sections, sorted, walk }
