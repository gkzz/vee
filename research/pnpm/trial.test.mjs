import test from 'node:test'
import assert from 'node:assert/strict'
import { impact } from './trial.mjs'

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
test('match only the current immediate parent range', () => {
  assert.deepEqual(impact(lock).matches, [
    {selector:'tool@1>lib', target:'2.0.0', path:['tool@1.0.0','lib@2.0.0']}
  ])
})

import { trial } from './trial.mjs'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

test('history stops at BASE', t => {
  const repo = mkdtempSync(join(tmpdir(),'vee-policy-'))
  t.after(() => rmSync(repo, {recursive:true,force:true}))
  const git = (...args) => execFileSync('git', ['-C',repo,'-c','core.hooksPath=/dev/null',
    '-c','user.name=Test','-c','user.email=test@example.org',...args],
    {encoding:'utf8',env:{PATH:process.env.PATH,GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1'}})
  git('init','-q')
  for (const version of ['1.0.0','1.1.0','1.2.0']) {
    writeFileSync(join(repo,'pnpm-lock.yaml'), lock.replaceAll('1.0.0',version))
    git('add','pnpm-lock.yaml')
    git('commit','-qm',version)
  }
  const opts = {repo,base:'HEAD~1'}
  const b = trial(opts)
  const c = trial({...opts,history:true})
  assert.deepEqual(c.matches,b.matches)
  assert.deepEqual(c.history.entries.map(e => e.subject),['1.1.0'])
  assert.equal(c.history.entries[0].changes[0].name,'tool')
  assert.equal(b.history,undefined)
})
