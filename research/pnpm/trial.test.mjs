import test from 'node:test'
import assert from 'node:assert/strict'
import { compare, review } from './diff.mjs'
import { impact } from './trial.mjs'
import { policy } from './rules.mjs'

const lock = `lockfileVersion: '9.0'
overrides: { 'tool@1>lib': '2.0.0', 'tool@3>lib': '3.0.0' }
importers:
  .:
    devDependencies:
      tool: {version: 1.0.0}
snapshots:
  tool@1.0.0:
    dependencies: {lib: 2.0.0}
  lib@2.0.0: {}
`
test('a name-only parent matches prereleases without relaxing explicit ranges', () => {
  const prerelease = lock.replaceAll('1.0.0','1.0.0-beta.1')
    .replace('tool@3>lib','tool>lib').replace('tool@1>lib','tool@*>lib')
  assert.deepEqual(impact(prerelease).matches.map(m => m.selector),['tool>lib'])
})

test('the last delimiter preserves parent comparators and rejects nested selectors', () => {
  const input = lock.replace(/^overrides:.*$/m,
    "overrides: { 'tool@>=1.0.0>lib': '2', 'tool@>1.0.0>lib': '3', 'a>tool>lib': '4' }")
  const {matches,checks,coverage} = impact(input)
  assert.deepEqual(matches.map(m => m.selector),['tool@>=1.0.0>lib'])
  assert.deepEqual(checks.map(c => c.selector),['tool@>=1.0.0>lib','tool@>1.0.0>lib'])
  assert.deepEqual(coverage.unsupportedOverrides.map(c => c.selector),['a>tool>lib'])
})

test('match only the current immediate parent range', () => {
  assert.deepEqual(impact(lock).matches, [
    {selector:'tool@1>lib', target:'2.0.0', path:['tool@1.0.0','lib@2.0.0']}
  ])
})

const config = value => `{packageRules:[{matchManagers:['npm'], matchPackageNames:['tool'],
  matchDepTypes:['devDependencies'], matchUpdateTypes:['minor'], automerge:${value},},]}`
test('compare local settings on a fixed graph', () => {
  const rows = policy(lock, config(false), config(true))
  assert.equal(rows.length, 3)
  const minor = rows.find(row => row.type === 'minor')
  assert.equal(minor.before.automerge, false)
  assert.equal(minor.after.automerge, true)
  assert.deepEqual(rows.find(row => row.type === 'major').after.automerge, {unknown:['no explicit setting']})
})

test('a preset leaves effective values unknown but preserves local evidence', () => {
  const gaps = new Set()
  const rows = policy(lock, '{}', config(true).replace('{packageRules',"{extends:['github>example/config'],packageRules"), gaps)
  const {after, changed} = rows.find(row => row.type === 'minor')
  assert.deepEqual(after.automerge, {unknown:['unresolved presets']})
  assert.equal(after.local.automerge, true)
  assert.deepEqual(changed, [])
  assert.ok(gaps.has('after: unresolved presets'))
})

test('a matching unsupported condition cannot grant approval', () => {
  const rows = policy(lock, '{}', '{packageRules:[{matchCurrentVersion:"<2",automerge:true}]}')
  assert.deepEqual(rows[0].after.automerge, {unknown:['unsupported conditions in rule 0']})
})

test('group and approval changes survive an unrelated manager rule', () => {
  const settings = (group, approval) => JSON.stringify({packageRules:[
    {matchManagers:['npm'], groupName:group, dependencyDashboardApproval:approval},
    {matchManagers:['mise'], matchDepNames:['tool'], groupName:'ignore'}
  ]})
  const rows = policy(lock, settings(null,false), settings('tools',true))
  assert.deepEqual(rows[2].changed, ['dependencyDashboardApproval','groupName'])
})

import { createHash } from 'node:crypto'
import { trial } from './trial.mjs'
import { execFileSync, spawnSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, symlinkSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

function fixture(t) {
  const repo = mkdtempSync(join(tmpdir(),'vee-policy-'))
  t.after(() => rmSync(repo, {recursive:true,force:true}))
  const git = (...args) => execFileSync('git', ['-C',repo,'-c','core.hooksPath=/dev/null',
    '-c','user.name=Test','-c','user.email=test@example.org',...args],
    {encoding:'utf8',env:{PATH:process.env.PATH,GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1'}})
  git('init','-q')
  const commit = (text,subject) => {
    writeFileSync(join(repo,'pnpm-lock.yaml'),text)
    git('add','pnpm-lock.yaml')
    git('commit','-qm',subject)
  }
  return {repo,git,commit}
}

test('history stops at BASE and preserves graph evidence', t => {
  const {repo,commit} = fixture(t)
  for (const version of ['1.0.0','1.1.0','1.2.0'])
    commit(lock.replaceAll('1.0.0',version),version)
  const opts = {repo,base:'HEAD~1'}
  const {history,...graph} = trial({...opts,history:true})
  assert.deepEqual(graph,trial(opts))
  assert.deepEqual(history.entries.map(e => e.subject),['1.1.0'])
  assert.equal(history.entries[0].changes[0].name,'tool')
  assert.deepEqual(history.gaps,[])
  assert.equal(history.boundaries[0].reason,'root commit')
})

test('unsupported overrides preserve version changes and raw override-only changes', t => {
  const {repo,commit} = fixture(t)
  const first = lock.replace('tool@3>lib','lib@<3')
  const second = first.replaceAll('1.0.0','1.1.0')
  commit(first,'initial')
  commit(second,'version')
  commit(second.replace('3.0.0','3.1.0'),'override')
  const {history,coverage,checks} = trial({repo,base:'HEAD',history:true})
  assert.deepEqual(coverage.unsupported,[])
  assert.deepEqual(coverage.unsupportedOverrides.map(x => x.selector),['lib@<3'])
  assert.deepEqual(checks.map(x => x.selector),['tool@1>lib'])
  assert.deepEqual(history.gaps,[])
  assert.deepEqual(history.entries.map(e => e.changes),[
    [{selector:'lib@<3',before:'3.0.0',after:'3.1.0'}],
    [{name:'tool',before:['1.0.0'],after:['1.1.0']}]
  ])
})

test('initial lockfile addition has no previous state', t => {
  const {repo,git,commit} = fixture(t)
  git('commit','--allow-empty','-qm','root')
  commit(lock,'add lockfile')
  assert.throws(() => review(repo, 'HEAD^', 'HEAD'), error =>
    error.status === 128 && error.message.includes('pnpm-lock.yaml'))
  const {history} = trial({repo,base:'HEAD',history:true})
  assert.deepEqual(history.entries,[])
  assert.deepEqual(history.gaps,[])
  assert.equal(history.boundaries[0].reason,'lockfile added')
})

test('missing graph evidence cannot yield a version comparison', t => {
  const {repo,commit} = fixture(t)
  commit(lock,'initial')
  commit(lock.replace('  lib@2.0.0: {}',''),'missing snapshot')
  const broken = trial({repo,base:'HEAD',history:true})
  assert.equal(broken.coverage.unsupported.length,1)
  assert.equal(broken.history.gaps.length,1)
  commit(lock,'restore')
  const {history} = trial({repo,base:'HEAD',history:true})
  assert.deepEqual(history.entries,[])
  assert.equal(history.gaps.length,2)
  assert.ok(history.gaps.every(reason => reason.includes('unsupported snapshot')))
})

test('a shallow boundary is not a root commit', t => {
  const {repo,commit,git} = fixture(t)
  commit(lock,'initial')
  commit(lock.replaceAll('1.0.0','1.1.0'),'update')
  writeFileSync(join(repo,'.git','shallow'),git('rev-parse','HEAD'))
  const {history} = trial({repo,base:'HEAD',history:true})
  assert.ok(history.gaps.includes('shallow history'))
  assert.ok(history.gaps.includes(git('rev-parse','HEAD').trim()+': missing parent'))
  assert.deepEqual(history.entries,[])
  assert.deepEqual(history.boundaries,[])
})

test('history leaves policy rows unchanged', t => {
  const {repo,commit} = fixture(t)
  commit(lock,'initial')
  commit(lock.replaceAll('1.0.0','1.1.0'),'update')
  const opts = {repo,base:'HEAD',configs:[config(false),config(true)]}
  const baseline = trial(opts)
  assert.equal(baseline.rows.length,3)
  assert.deepEqual(trial({...opts,history:true}).rows,baseline.rows)
})

const rules = (...packageRules) => JSON.stringify({packageRules})
const all = {matchManagers:['npm']}
const fields = ['automerge','dependencyDashboardApproval','groupName']

test('mixed-case scoped package and dependency type restrict a broad grant', () => {
  const multi = lock.replace('      tool:',"      '@org/lint': {version: 1.0.0}\n      tool:")
  const grant = {...all,automerge:true}
  const restrict = {matchPackageNames:['@ORG/Lint'],matchDepTypes:['devdependencies'],automerge:false}
  const rows = policy(multi,rules(grant),rules(grant,restrict))
  assert.equal(rows.length,6)
  assert.deepEqual(rows.filter(row => row.changed.length).map(row => row.name),
    Array(3).fill('@org/lint'))
  assert.equal(rows[0].after.automerge,false)
  const broad = policy(multi,rules(grant),rules(grant,{...all,automerge:false}))
  assert.equal(broad.filter(row => row.changed.includes('automerge')).length,6)
})

test('explicit additions and removals distinguish false and null from absence', () => {
  const explicit = rules({...all,automerge:true,dependencyDashboardApproval:false,groupName:null})
  for (const [a,b] of [['{}',explicit],[explicit,'{}']]) {
    const [row] = policy(lock,a,b)
    assert.deepEqual(row.localChanged,fields)
    assert.deepEqual(row.indeterminate,fields)
    assert.deepEqual(row.changed,[])
  }
})

test('literal unknown group name survives serialization as a known value', () => {
  const [row] = policy(lock,rules({...all,groupName:null}),rules({...all,groupName:'unknown'}))
  const result = JSON.parse(JSON.stringify(row))
  assert.equal(result.after.groupName,'unknown')
  assert.deepEqual(result.changed,['groupName'])
  assert.deepEqual(result.localChanged,['groupName'])
  assert.deepEqual(result.indeterminate,fields.slice(0,2))
})

test('an unresolved preset keeps local automerge evidence separate', () => {
  const preset = value => JSON.stringify({extends:['github>org/config'],packageRules:[{...all,automerge:value}]})
  const [row] = policy(lock,preset(false),preset(true))
  assert.deepEqual(row.localChanged,['automerge'])
  assert.deepEqual(row.changed,[])
  assert.deepEqual(row.indeterminate,fields)
})

test('unsupported patterns leave an explanation without claiming a match', () => {
  for (const pattern of ['to*','/tool/','!tool']) {
    const [row] = policy(lock,'{}',rules({matchPackageNames:[pattern],automerge:true}))
    assert.deepEqual(row.after.local,{})
    assert.deepEqual(row.after.automerge,{unknown:['unsupported conditions in rule 0']})
  }
})

test('private reports identify the research lockfile independently of the reviewed snapshot', t => {
  const {repo,commit} = fixture(t)
  commit(lock,'initial')
  const prototype = join(repo,'prototype')
  mkdirSync(prototype)
  for (const file of ['trial.mjs','diff.mjs','inputs.mjs','lockfile.mjs'])
    copyFileSync(new URL(file,import.meta.url),join(prototype,file))
  const modules = join(prototype,'node_modules')
  mkdirSync(modules)
  for (const name of ['semver','js-yaml'])
    symlinkSync(new URL('node_modules/'+name,import.meta.url),join(modules,name),'dir')
  const run = (...args) => execFileSync(process.execPath,args,{
    cwd:repo,encoding:'utf8',env:{GRAPH_BIN:process.env.GRAPH_BIN,PATH:process.env.PATH,REPO:repo,BASE:'HEAD'}
  })
  const compare = stage => run('prototype/diff.mjs',repo,'HEAD','HEAD',stage)
  const reports = []
  for (const text of [lock, lock + '# research only\n']) {
    writeFileSync(join(prototype,'pnpm-lock.yaml'),text)
    const digest = createHash('sha256').update(text).digest('hex')
    // Phase 1 still runs without the Go evaluator or JSON5.
    const {researchLockfileSha256,...report} = JSON.parse(run('prototype/trial.mjs','impact'))
    assert.equal(researchLockfileSha256,digest)
    assert.deepEqual(report.matches,impact(lock).matches)
    reports.push(report)
    assert.equal(JSON.parse(compare('4')).researchLockfileSha256,digest)
    for (const stage of ['3a','3b']) assert.ok(compare(stage).includes(digest))
  }
  assert.deepEqual(reports[0],reports[1])
})

test('make policy reads both JSON5 files and emits rows and coverage gaps', t => {
  const {repo,commit} = fixture(t)
  commit(lock,'initial')
  const before = join(repo,'before rules.json5')
  const after = join(repo,'after rules.json5')
  writeFileSync(before,config(false))
  writeFileSync(after,config(true).replace('{packageRules',"{extends:['github>org/preset'],packageRules"))
  const output = execFileSync('make',['-s','policy'],{
    cwd:import.meta.dirname,encoding:'utf8',
    env:{PATH:process.env.PATH,HOME:process.env.HOME,GOCACHE:process.env.GOCACHE,
      GOPATH:process.env.GOPATH,GOMODCACHE:process.env.GOMODCACHE,REPO:repo,BASE:'HEAD',BEFORE:before,AFTER:after}
  })
  const {rows,gaps,researchLockfileSha256} = JSON.parse(output)
  assert.match(researchLockfileSha256,/^[a-f0-9]{64}$/)
  assert.deepEqual(gaps,['after: unresolved presets'])
  assert.equal(rows.length,3)
  const changes = rows.filter(row => row.localChanged.length)
  assert.deepEqual(changes.map(row => row.type),['minor'])
  const [minor] = changes
  assert.equal(minor.before.automerge,false)
  assert.equal(minor.after.local.automerge,true)
  assert.deepEqual(minor.localChanged,['automerge'])
  assert.deepEqual(minor.changed,[])
  assert.deepEqual(minor.indeterminate,fields)
})

const importerLock = value => "lockfileVersion: '9.0'\nimporters:\n  .: "+value+"\n"

test('only omitted packageRules default to an empty list', () => {
  assert.equal(policy(lock,'{}','{packageRules:[]}').length,3)
  assert.throws(() => policy(lock,'{packageRules:null}','{}'), /invalid packageRules/)
  assert.throws(() => policy(importerLock('{}'),'{}','{packageRules:null}'), /invalid packageRules/)
})

test('reject a null importer or dependency section but allow omitted sections', () => {
  assert.deepEqual(policy(importerLock('{}'),'{}','{}'),[])
  assert.throws(() => policy(importerLock('null'),'{}','{}'), /invalid importer/)
  for (const key of ['dependencies','devDependencies','optionalDependencies'])
    assert.throws(() => policy(importerLock('{'+key+': null}'),'{}','{}'), new RegExp('invalid '+key))
})

test('configuration gaps remain visible without direct dependencies', () => {
  const gaps = new Set()
  assert.deepEqual(policy(importerLock('{}'),'{enabled:false}',"{extends:['config:recommended']}",gaps),[])
  assert.deepEqual([...gaps],['before: unsupported option: enabled','after: unresolved presets'])
})

test('non-finite JSON5 values cannot become explicit null settings', () => {
  assert.throws(() => policy(lock,'{}',"{packageRules:[{matchManagers:['npm'],groupName:NaN}]}"), /non-finite/)
})

test('reject unpaired surrogates in rule keys and values before Go decoding', () => {
  for (const bad of ['\ud800','\ud801','\udc00']) {
    for (const rule of [{...all,groupName:bad},{...all,[bad]:true}])
      assert.throws(() => policy(lock,'{}',rules(rule)), /unpaired surrogate/)
  }
})

test('preserve valid surrogate pairs in group names', () => {
  const [row] = policy(lock,rules({...all,groupName:'📦'}),rules({...all,groupName:'🚀'}))
  assert.equal(row.before.groupName,'📦')
  assert.equal(row.after.groupName,'🚀')
  assert.deepEqual(row.changed,['groupName'])
})

test('history reports an empty version list before a package is added', t => {
  const {repo,commit} = fixture(t)
  commit(importerLock('{}'),'empty')
  commit(lock,'add packages')
  const {history} = trial({repo,base:'HEAD',history:true})
  assert.deepEqual(history.entries[0].changes[0],{name:'tool',before:[],after:['1.0.0']})
})

test('private diagnostics distinguish YAML structure from lockfile versions', () => {
  for (const [extra,reason] of [
    ['metadata: {a: x, a: y}', 'duplicate YAML key'],
    ['metadata: &m {}\ncopy: *m', 'unsupported YAML alias'],
    ['metadata: {[a, b]: x}', 'unsupported YAML mapping key'],
    ['metadata: '+'['.repeat(101)+'x'+']'.repeat(101), 'YAML nesting limit exceeded']
  ]) {
    assert.deepEqual(compare(lock,lock+extra+'\n').unsupported,[{reason}])
  }
  assert.deepEqual(compare(lock,lock.replace('9.0','8.0')).unsupported,
    [{reason:'expected lockfileVersion 9.0'}])
})

test('a missing graph executable fails the command without a coverage report', t => {
  const {repo,commit} = fixture(t)
  commit(lock,'initial')
  const result = spawnSync(process.execPath,['diff.mjs',repo,'HEAD','HEAD','4'],{
    cwd:import.meta.dirname,encoding:'utf8',env:{PATH:process.env.PATH,GRAPH_BIN:join(repo,'absent')}
  })
  assert.equal(result.status,2)
  assert.equal(result.stdout,'')
  assert.match(result.stderr,/Cannot compare local snapshots: .*ENOENT/)
})

test('history separates deletion from reintroduction', t => {
  const {repo,commit,git} = fixture(t)
  commit(lock,'initial')
  git('rm','-q','pnpm-lock.yaml')
  git('commit','-qm','delete')
  const deleted = git('rev-parse','HEAD').trim()
  commit(lock.replaceAll('1.0.0','1.1.0'),'restore')
  const {history,sha} = trial({repo,base:'HEAD',history:true})
  assert.deepEqual(history.entries,[])
  assert.deepEqual(history.gaps,[deleted+': missing snapshot'])
  assert.deepEqual(history.boundaries[0],{commit:sha,reason:'lockfile added'})
})
