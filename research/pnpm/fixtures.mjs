import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { compare, render } from './diff.mjs'

// JSON is a YAML subset. Keep expected transitions independent of the traversal.
const high = '14.0.6', low = '13.0.7'
function graph(a, b, parent = false) {
  const roots = {}, snapshots = {}
  for (const [name, version] of [['package-a', a], ['package-b', b]]) {
    if (!version) continue
    roots[name] = '1.0.0'
    snapshots[name + '@1.0.0'] = {dependencies: {glob: version}}
    snapshots['glob@' + version] = {}
  }
  const dependencies = {}
  if (parent) {
    dependencies.textlint = {version: '1.0.0'}
    snapshots['textlint@1.0.0'] = {dependencies: roots}
  } else {
    for (const name in roots) dependencies[name] = {version: '1.0.0'}
  }
  return {lockfileVersion: '9.0', importers: {'.': {dependencies}}, snapshots}
}
const run = (a,b) => compare(JSON.stringify(a), JSON.stringify(b))
const directions = r => r.transitive.map(x => x.direction).sort()
test('replaced parent', () => {
  const r = run(graph(high,null,true), graph(null,low,true))
  assert.deepEqual(directions(r), [])
  assert.deepEqual(r.added.map(p => p.at(-1).name), ['package-b','glob'])
  assert.deepEqual(r.removed.map(p => p.at(-1).name), ['package-a','glob'])
})
test('coexisting versions swap paths', () => {
  const r = run(graph(high,low), graph(low,high))
  assert.deepEqual(directions(r), ['downgrade','upgrade'])
  assert.equal(r.transitive.find(t => t.direction === 'downgrade').paths[0].before[0].name,'package-a')
})
test('repeated transitions', () => {
  const r = run(graph(high,high), graph(low,low))
  assert.deepEqual(directions(r), ['downgrade'])
  assert.equal(r.transitive[0].paths.length, 2)
  assert.equal(r.transitive[0].pathCount, 2)
  assert.ok(!render(r,'3a').includes('glob'))
  assert.match(render(r,'3b'), /glob 14\.0\.6 → 13\.0\.7/)
})
test('added and removed paths', () => {
  const a = graph(high), b = graph(high,low)
  const f = run(a,b), r = run(b,a)
  assert.deepEqual(f.added, r.removed)
  assert.equal(f.added.length,2)
  assert.equal(f.added[1][1].version, low)
  assert.deepEqual([...directions(f),...directions(r)], [])
})
test('unsupported inputs', () => {
  const a = JSON.stringify(graph(high))
  for (const b of ['lockfileVersion: 8.0', a+'\n---\n'+a, 'invalid: [',
    JSON.stringify({...graph(low), importers:{a:{},b:{}}}), JSON.stringify(graph('link:foo'))]) {
    const r = compare(a,b)
    assert.ok(r.unsupported.length)
    assert.match(render(r,'3a'), /unsupported/i)
    assert.deepEqual(r.removed, [])
    assert.deepEqual(directions(r), [])
  }
})
test('ambiguous references block direction', () => {
  const b = graph(low)
  b.snapshots['package-a@1.0.0'].optionalDependencies = {glob:high}
  const r = run(graph(high), b)
  assert.equal(r.ambiguous.length,1)
  assert.match(render(r,'3a'), /Incomplete comparison: ambiguous references/)
  assert.deepEqual(directions(r),[])
})
test('unknown direction and SemVer precedence', () => {
  assert.deepEqual(directions(run(graph('1.0.0+x'),graph('1.0.0+y'))),['unknown'])
  assert.deepEqual(directions(run(graph('1.0.0-beta.2'),graph('1.0.0-beta.10'))),['upgrade'])
})
test('cycle and alias are visible', () => {
  const b = graph(low)
  b.snapshots['glob@'+low].dependencies = {'package-a':'1.0.0'}
  assert.equal(run(graph(high),b).cycles[0].side,'after')
  assert.equal(run(graph(high),b).added.length,1)
  assert.equal(run(b,graph(high)).removed.length,1)
  const r = run(graph(high),graph('other@1.0.0'))
  assert.ok(r.unsupported.length)
  assert.deepEqual(directions(r),[])
})
test('a cycle returning to a direct dependency repeats its downgrade in 3b', () => {
  function loop(version) {
    return {
      lockfileVersion:'9.0',
      importers:{'.':{dependencies:{'package-a':{version}}}},
      snapshots:{
        ['package-a@'+version]:{dependencies:{'package-b':'1.0.0'}},
        'package-b@1.0.0':{dependencies:{'package-a':version}}
      }
    }
  }
  const r = run(loop('2.0.0'),loop('1.0.0'))
  assert.equal(r.status,'compared')
  assert.deepEqual(r.cycles.map(x => [x.side,x.ancestor]),[['before',0],['after',0]])
  for (const rows of [r.direct,r.transitive]) {
    assert.deepEqual(rows.map(x => [x.name,x.before,x.after,x.direction]),
      [['package-a','2.0.0','1.0.0','downgrade']])
  }
  const detail = '  ↓ package-a 2.0.0 → 1.0.0'
  const summary = render(r,'3a')
  assert.deepEqual(summary.split('\n').filter(line => line.includes('package-a')), [detail])
  assert.match(summary, /1 downgrade/)
  assert.equal(render(r,'3b'), summary+'\n'+detail)
})
test('matched cycles compare the closing edge and preserve sibling changes', () => {
  function loop(version) {
    const g = graph(version)
    g.snapshots['glob@'+version].dependencies = {glob:version, sibling:version}
    g.snapshots['sibling@'+version] = {}
    return g
  }
  const r = run(loop(high),loop(low))
  assert.equal(r.status,'compared')
  assert.equal(r.cycles.length,2)
  assert.deepEqual(r.transitive.map(x => [x.name,x.pathCount]),[['glob',2],['sibling',1]])
  assert.doesNotMatch(render(r,'3a'),/cycle|incomplete|glob/i)
  assert.match(render(r,'3b'),/glob 14\.0\.6 → 13\.0\.7/)
})
test('one-sided cycle compares the edge but blocks descendants in both directions', () => {
  const a = graph(high), b = graph(high)
  a.snapshots['glob@'+high].dependencies = {glob:high}
  b.snapshots['glob@'+high].dependencies = {glob:low}
  b.snapshots['glob@'+low] = {dependencies:{child:low}}
  b.snapshots['child@'+low] = {}
  for (const r of [run(a,b),run(b,a)]) {
    assert.equal(r.status,'partial')
    assert.equal(r.transitive.length,1)
    assert.deepEqual([...r.added,...r.removed],[])
    for (const stage of ['3a','3b']) assert.match(render(r,stage),/Incomplete comparison.*cycle/)
  }
})
test('path-only changes stay in JSON and zero matches are explicit', () => {
  const a = graph(high), b = graph(high)
  delete b.snapshots['package-a@1.0.0'].dependencies
  const r = run(a,b)
  assert.equal(JSON.parse(render(r,'4')).removed.length,1)
  for (const stage of ['3a','3b']) {
    assert.match(render(r,stage),/No version changes on matched dependency paths/)
    assert.doesNotMatch(render(r,stage),/added|removed/)
  }
})
test('different cycle targets leave a coverage gap', () => {
  function loop(target) {
    const g = graph(high)
    g.snapshots['glob@'+high].dependencies = {glob:low}
    g.snapshots['glob@'+low] = {dependencies:{glob:target}}
    return g
  }
  const r = run(loop(high),loop(low))
  assert.equal(r.status,'partial')
  assert.deepEqual(r.cycles.map(x => x.ancestor),[1,2])
  assert.match(render(r,'3b'), /cycle boundary changed/)
})
test('peer context changes block descendants', () => {
  function peer(version,context) {
    const g = graph(version)
    const ref = '1.0.0(peer@'+context+')'
    g.importers['.'].dependencies['package-a'].version = ref
    g.snapshots['package-a@'+ref] = g.snapshots['package-a@1.0.0']
    delete g.snapshots['package-a@1.0.0']
    return g
  }
  const a = peer(high,'1.0.0')
  assert.deepEqual(directions(run(a,peer(low,'1.0.0'))),['downgrade'])
  const r = run(a,peer(low,'2.0.0'))
  assert.deepEqual(directions(r),[])
  assert.equal(r.unsupported[0].reason,'resolution context changed')
})
test('optional edge and unreachable snapshot', () => {
  const a = graph(high), b = graph(low)
  const n = b.snapshots['package-a@1.0.0']
  n.optionalDependencies = n.dependencies
  delete n.dependencies
  b.snapshots['unused@1.0.0'] = {}
  const r = run(a,b)
  assert.deepEqual(directions(r),['downgrade'])
  assert.deepEqual(r.unvisited.after,['unused@1.0.0'])
})
test('different importer and duplicate YAML keys', () => {
  const a = graph(high)
  assert.equal(run(a,{...a,importers:{app:a.importers['.']}}).status,'unsupported')
  assert.equal(compare('lockfileVersion: 9.0\nlockfileVersion: 9.0',JSON.stringify(a)).status,'unsupported')
})
test('same package, different transitions and no changes', () => {
  const a = graph(high,high)
  assert.equal(run(a,graph(low,'12.0.0')).transitive.length,2)
  assert.equal(run(a,a).status,'compared')
  assert.deepEqual(directions(run(a,a)),[])
})

// The public summary tests consume these same lockfiles.
test('private traversal baseline', () => {
  const read = name => readFileSync(new URL('./testdata/traversal/pnpm-lock.' + name + '.yaml', import.meta.url), 'utf8')
  const before = read('base')
  const check = (name, status) => {
    const r = compare(before, read(name))
    assert.equal(r.status, status, name)
    assert.equal(r.lockfileChanged, name !== 'base', name)
    assert.deepEqual(r.direct, [], name)
    assert.deepEqual(r.added, [], name)
    assert.equal(r.removed.length, name === 'removed' ? 1 : 0, name)
    return r
  }
  const same = check('base', 'compared')
  assert.deepEqual(same.transitive, [])
  assert.deepEqual(same.cycles.map(c => [c.side, c.ancestor]), [['before', 0], ['after', 0]])

  for (const name of ['downgrade', 'removed']) {
    const r = check(name, 'compared')
    assert.deepEqual(directions(r), ['downgrade'])
    const [row] = r.transitive
    assert.equal(row.pathCount, 1)
    assert.deepEqual(row.paths[0].before.map(n => n.id), ['app@1.0.0(peer@1.0.0)', 'lib@2.0.0'])
    assert.deepEqual(row.paths[0].after.map(n => n.id), ['app@1.0.0(peer@1.0.0)', 'lib@1.5.0'])
    assert.deepEqual(r.unvisited, {before: ['unused@1.0.0'], after: ['unused@3.0.0']})
    if (name === 'removed') assert.deepEqual(r.removed[0].map(n => n.name), ['app', 'app'])
  }
  const peer = check('peer', 'partial')
  assert.deepEqual(peer.unsupported.map(g => g.reason), ['resolution context changed'])
  assert.equal(peer.unsupported[0].before[0].id,'app@1.0.0(peer@1.0.0)')
  assert.equal(peer.unsupported[0].after[0].id,'app@1.0.0(peer@2.0.0)')
  assert.deepEqual(peer.unvisited.after,['unused@3.0.0'])
  assert.deepEqual(peer.transitive, [])
  const ambiguous = check('ambiguous', 'partial')
  assert.deepEqual(ambiguous.unsupported, [])
  assert.deepEqual(ambiguous.ambiguous.map(g => g.path.map(n => n.name)), [['app', 'lib']])
  assert.deepEqual(ambiguous.unvisited.after,['lib@1.5.0','lib@2.0.0','unused@3.0.0'])
  assert.deepEqual(ambiguous.transitive, [])
  const unsupported = check('unsupported', 'unsupported')
  assert.deepEqual(unsupported.unsupported.map(g => g.reason), ['expected lockfileVersion 9.0'])
  assert.deepEqual(unsupported.transitive, [])
})

test('invalid importer keeps private root diagnostics and unvisited snapshots', () => {
  const bad = "lockfileVersion: '9.0'\nimporters: {.: null}\nsnapshots: {'lib@1.0.0': {}}\n"
  const result = compare(bad,JSON.stringify(graph(high)))
  assert.equal(result.status,'partial')
  assert.equal(result.importer,'.')
  assert.deepEqual(result.unsupported,[{side:'before',path:[],reason:'invalid dependency table',refs:[]}])
  assert.deepEqual(result.unvisited.before,['lib@1.0.0'])
  assert.deepEqual(result.added,[])
})

test('private metadata nesting counts the document root as level one', () => {
  for (const depth of [98,99,100,101]) {
    const text = "lockfileVersion: '9.0'\nimporters: {.: {}}\nmetadata: " +
      '['.repeat(depth) + 'x' + ']'.repeat(depth)
    if (depth === 98) {
      assert.equal(compare(text,text).status,'compared')
    } else {
      assert.equal(compare(text,text).status,'unsupported',String(depth))
    }
  }
})

test('private reports explain why a second YAML document is unsupported', () => {
  const lock = "lockfileVersion: '9.0'\nimporters: {.: {}}\n"
  const documents = lock+'---\n'+lock
  const result = compare(lock,documents)
  assert.equal(result.status,'unsupported')
  assert.deepEqual(result.unsupported,[{reason:'expected a single document in the stream, but found more'}])
})

test('private reports reject incomplete reads of a boot and project stream', () => {
  const stream = readFileSync(new URL('./testdata/documents/pnpm-lock.yaml',import.meta.url),'utf8')
  const project = stream.split('\n---\n')[1]
  const multiple = 'expected a single document in the stream, but found more'
  for (const [before,after,reason] of [
    [stream,stream,multiple],
    [stream,stream.replaceAll('12.1.0','12.2.0'),multiple],
    [stream,stream.replaceAll('1.0.0','2.0.0'),multiple],
    [stream,project,multiple],
    [project,stream,multiple],
    [project,project+'---\n[','invalid YAML document']
  ]) {
    const report = compare(before,after)
    assert.equal(report.status,'unsupported')
    assert.equal(report.lockfileChanged,before !== after)
    for (const stage of ['3a','3b']) assert.equal(render(report,stage),'Unsupported input: '+reason)
    assert.deepEqual(JSON.parse(render(report,'4')).unsupported,[{reason}])
  }
})
