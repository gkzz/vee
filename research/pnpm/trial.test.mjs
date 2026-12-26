import test from 'node:test'
import assert from 'node:assert/strict'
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
  assert.equal(rows.find(row => row.type === 'major').after.automerge, 'unknown')
})

test('a preset leaves effective values unknown but preserves local evidence', () => {
  const gaps = new Set()
  const rows = policy(lock, '{}', config(true).replace('{packageRules',"{extends:['github>example/config'],packageRules"), gaps)
  const {after, changed} = rows.find(row => row.type === 'minor')
  assert.equal(after.automerge, 'unknown')
  assert.equal(after.local.automerge, true)
  assert.deepEqual(changed, [])
  assert.ok(gaps.has('after: unresolved presets'))
})

test('a matching unsupported condition cannot grant approval', () => {
  const rows = policy(lock, '{}', '{packageRules:[{matchCurrentVersion:"<2",automerge:true}]}')
  assert.equal(rows[0].after.automerge, 'unknown')
})

test('group and approval changes survive an unrelated manager rule', () => {
  const settings = (group, approval) => JSON.stringify({packageRules:[
    {matchManagers:['npm'], groupName:group, dependencyDashboardApproval:approval},
    {matchManagers:['mise'], matchDepNames:['tool'], groupName:'ignore'}
  ]})
  const rows = policy(lock, settings(null,false), settings('tools',true))
  assert.deepEqual(rows[2].changed, ['dependencyDashboardApproval','groupName'])
})

import { trial } from './trial.mjs'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs'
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
