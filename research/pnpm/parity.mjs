// Compare the last pre-migration implementation with this checkout. Never
// import code from a reviewed repository or print a private report on failure.
import { execFileSync, spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { isDeepStrictEqual } from 'node:util'
import { createHash } from 'node:crypto'
import { git, researchLockfileSha256 } from './inputs.mjs'
import * as current from './diff.mjs'

const baseline = '64809b37e016fbec25648930a05bc5e719778a41'
const expected = {
  Unchanged: 'Root pnpm lockfile unchanged.',
  Partial: 'Partial comparison. Some paths could not be compared.',
  Unavailable: 'Comparison unavailable. Check local history and both root lockfiles.',
  Unsupported: 'Unsupported pnpm lockfile input.'
}
const read = file => readFileSync(join('testdata/traversal',file),'utf8')
const fixture = name => read('pnpm-lock.'+name+'.yaml')
class ParityError extends Error {}

function check(ok, reason) {
  if (!ok) throw new ParityError(reason)
}

function build(dir, output) {
  execFileSync('go',['build','-C',dir,'-mod=readonly','-buildvcs=false','-o',output,'.'],
    {stdio:'pipe'})
}

function publicResult(binary, repo, base, head, status, args = []) {
  const run = spawnSync(binary,args,{encoding:'utf8',env:{
    PATH:process.env.PATH,REPO:repo,BASE:base,HEAD_SHA:head,SHOW_COUNTS:'false'
  }})
  const exit = ['Unavailable','Unsupported'].includes(status) ? 2 : 0
  check(run.status === exit && run.stderr === '' && run.stdout === expected[status]+'\n',
    'public summary or exit status differs from baseline')
}

export function comparableReport({researchLockfileSha256, ...report}, digest) {
  check(researchLockfileSha256 === digest,'unexpected research lockfile digest')
  return report
}

function privateResult(api, repo, base, head, missing, digest) {
  let report
  try {
    report = api.review(repo,base,head)
  } catch (error) {
    if (missing && error.status === 128 && error.message.includes('pnpm-lock.yaml')) return null
    throw new ParityError('private review failed')
  }
  check(!missing,'unexpected report for missing lockfile')
  return comparableReport(report,digest)
}

const fixtureNames = ['base','downgrade','peer','ambiguous','removed','unsupported']

export function replayRows(text, pinned) {
  const pattern = /^\| (vee|dotfiles|maestro-playground|corp) \| `([0-9a-f]{40})` \| `([0-9a-f]{40})` \| (\w+) \|$/gm
  const parse = markdown => [...markdown.matchAll(pattern)].map(match => match.slice(1))
  const rows = parse(text)
  const keys = entries => entries.map(row => row.join(' ')).sort()
  check(rows.length === 6 && isDeepStrictEqual(keys(rows),keys(parse(pinned))),
    'expected each of the six pinned replay ranges exactly once')
  return rows
}

export function repoPath(root,name) {
  return name === 'vee' ? root : resolve(root,'..',name)
}

export function checkFixture(name, actual, pinned) {
  check(actual === pinned,name+' fixture differs from baseline')
}

export function checkPublicTests(events, actual, pinned) {
  check(actual === pinned,'public fixture test differs from the pinned baseline')
  const prefix = 'TestTraversalBaseline/'
  const passed = events.filter(e => e.Action === 'pass' && e.Test?.startsWith(prefix))
    .map(e => e.Test.slice(prefix.length))
  check(isDeepStrictEqual(passed.sort(),fixtureNames.toSorted()),
    'expected all six public fixture subtests to pass')
}

export function installHistoricalDependencies(dir, install = execFileSync) {
  try {
    install('pnpm',['install','--offline','--frozen-lockfile','--ignore-scripts'],
      {cwd:dir,stdio:'pipe'})
  } catch {
    throw new ParityError('Historical dependency installation failed. See research/pnpm/testdata/traversal/README.md#migration-parity.')
  }
}

async function run(dir) {
  const source = file => git('../..','show',baseline+':research/pnpm/'+file)
  mkdirSync(join(dir,'summary'))
  for (const file of ['diff.mjs','package.json','pnpm-lock.yaml','summary/go.mod','summary/go.sum',
    'summary/main.go','summary/compare.go','summary/baseline_test.go']) {
    writeFileSync(join(dir,file),source(file))
  }
  installHistoricalDependencies(dir)
  const old = await import(pathToFileURL(join(dir,'diff.mjs')))
  const hash = file => createHash('sha256').update(readFileSync(file)).digest('hex')
  const originalDigest = hash(join(dir,'pnpm-lock.yaml'))
  const digest = hash('pnpm-lock.yaml')
  check(old.researchLockfileSha256() === originalDigest && researchLockfileSha256() === digest,
    'unexpected research lockfile digest')

  const before = join(dir,'before'), after = join(dir,'after')
  build(join(dir,'summary'),before)
  build('summary',after)
  mkdirSync(join(dir,'testdata/traversal'),{recursive:true})
  for (const name of fixtureNames) {
    const file = 'testdata/traversal/pnpm-lock.'+name+'.yaml'
    const original = source(file)
    checkFixture(name,fixture(name),original)
    writeFileSync(join(dir,file),original)
    const args = [fixture('base'),original]
    check(isDeepStrictEqual(old.compare(...args),current.compare(...args)),name+' fixture differs')
  }
  const pinned = readFileSync(join(dir,'summary','baseline_test.go'),'utf8')
  for (const module of [join(dir,'summary'),'summary']) {
    const actual = readFileSync(join(module,'baseline_test.go'),'utf8')
    const output = execFileSync('go',['test','-C',module,'-json','-mod=readonly','-count=1','-run','^TestTraversalBaseline$','.'],
      {encoding:'utf8',stdio:'pipe'})
    checkPublicTests(output.trim().split('\n').map(line => JSON.parse(line)),actual,pinned)
  }
  console.log('Public and private fixture reports match')

  const rows = replayRows(read('README.md'),source('testdata/traversal/README.md'))
  for (const [name,base,head,status] of rows) {
    const repo = repoPath(resolve('../..'),name)
    const common = git(repo,'merge-base','--all',base,head).trim()
    check(/^[0-9a-f]{40}$/.test(common),'expected a unique merge base')
    const missing = [common,head].some(sha => !git(repo,'ls-tree',sha,'--','pnpm-lock.yaml'))
    check(missing === (status === 'Unavailable'),'unexpected root lockfile presence')
    publicResult(before,repo,base,head,status)
    publicResult(after,repo,base,head,status,['--root-only'])
    const args = [repo,base,head,missing]
    const left = privateResult(old,...args,originalDigest)
    const right = privateResult(current,...args,digest)
    check(isDeepStrictEqual(left,right),name+' private report differs')
    if (right) {
      for (const stage of ['3a','3b','4']) {
        check(old.render(left,stage) === current.render(right,stage),name+' rendered report differs')
      }
    }
    console.log(name,head.slice(0,8),status,'matched')
  }
}

if (import.meta.main) {
  // Keep the historical parser isolated from the current research install.
  const dir = mkdtempSync(join(import.meta.dirname,'.parity-'))
  try {
    await run(dir)
  } catch (error) {
    console.error(error instanceof ParityError
      ? error.message : 'Parity check failed. Check local dependencies and repository history.')
    process.exitCode = 1
  } finally {
    rmSync(dir,{recursive:true,force:true})
  }
}
