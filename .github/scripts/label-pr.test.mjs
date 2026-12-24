import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const workflow = readFileSync(new URL('../workflows/label-pr.yml', import.meta.url), 'utf8')
const scriptStart = workflow.indexOf('          script: |\n')
if (scriptStart < 0) throw new Error('missing inline labeler script')
const scriptLines = workflow.slice(scriptStart + '          script: |\n'.length).split('\n')
const script = scriptLines.filter(line => line.startsWith('            ')).map(line => line.slice(12)).join('\n')
const runScript = new Function('github', 'context', 'core', 'process', 'Buffer', `return (async () => {\n${script}\n})()`)
const label = f => runScript(f.github, f.context, f.core, { env: { ACTIVE_FROM: f.activation } }, Buffer)

const activation = '2026-12-01T00:00:00Z'
function fixture(branch = 'feat/example') {
  const repository = { id: 1 }
  const workflow = { id: 2, name: 'PR label trigger', path: '.github/workflows/label-trigger.yml' }
  const run = {
    workflow_id: workflow.id, path: workflow.path, event: 'pull_request',
    conclusion: 'success', head_sha: 'abc', head_branch: branch,
    head_repository: repository, repository, pull_requests: [{ number: 42 }]
  }
  const pr = {
    state: 'open', number: 42, created_at: activation, labels: [{ name: 'keep' }],
    head: { sha: 'abc', ref: branch, repo: repository }, base: { repo: repository }
  }
  const writes = [], warnings = []
  let reads = 0
  const repo = { owner: 'example', repo: 'project' }
  const f = {
    activation, run, pr, writes, warnings,
    context: { repo, sha: 'trusted-sha', payload: { action: 'completed', workflow, workflow_run: run, repository } },
    core: { info() {}, warning(message) { warnings.push(message) } },
    github: { rest: {
      repos: { async getContent(args) {
        assert.deepEqual(args, { ...repo, path: '.github/labeler.yml', ref: 'trusted-sha' })
        const rules = JSON.parse(readFileSync(new URL('../labeler.yml', import.meta.url), 'utf8'))
        return { data: { type: 'file', encoding: 'base64', content: Buffer.from(JSON.stringify(rules)).toString('base64') } }
      } },
      pulls: { async get(args) {
        assert.deepEqual(args, { ...repo, pull_number: 42 })
        f.beforeRead?.(++reads, pr)
        return { data: structuredClone(pr) }
      } },
      issues: { async addLabels(args) {
        assert.deepEqual(args, { ...repo, issue_number: 42, labels: [args.labels[0]] })
        writes.push(args.labels[0])
        pr.labels.push({ name: args.labels[0] })
      } }
    } }
  }
  return f
}

test('inclusive boundary, specific rules and idempotence', async () => {
  for (const [branch, category] of Object.entries({
    'chore/deps': 'Dependencies', 'build/deps': 'Dependencies',
    'chore/deps/tool': 'Dependencies', 'build/deps/tool': 'Dependencies',
    'renovate/go': 'Dependencies', 'chore/deps-other': 'Maintenance',
    'feat/a': 'Feature', 'feature/a': 'Feature', 'fix/a': 'Bug',
    'test/a': 'Testing', 'docs/a': 'Documentation', 'refactor/a': 'Refactoring', 'ci/a': 'CI'
  })) {
    const f = fixture(branch)
    await label(f)
    await label(f)
    assert.deepEqual(f.writes, ['Type: ' + category], branch)
    assert.equal(f.pr.labels[0].name, 'keep')
  }
})

test('skip disabled, legacy, stale, untrusted and ambiguous runs', async () => {
  for (const change of [
    f => f.activation = '', f => f.activation = '2026-02-30T00:00:00Z',
    f => f.pr.created_at = '2026-11-30T23:59:59Z',
    f => delete f.context.payload.workflow, f => f.context.payload.workflow.path = 'other', f => f.run.workflow_id++, f => f.run.path = 'other', f => f.run.event = 'push',
    f => f.run.conclusion = 'failure', f => f.run.pull_requests = [],
    f => f.run.pull_requests.push({ number: 2 }), f => f.run.head_repository = null,
    f => f.pr.head.repo = { id: 3 }, f => f.pr.head.sha = 'new',
    f => f.pr.head.ref = 'fix/other', f => f.pr.state = 'closed',
    f => f.pr.labels.push({ name: 'Type: Bug' }), f => f.pr.labels.push({ name: 'release: exclude' })
  ]) {
    const f = fixture()
    change(f)
    await label(f)
    assert.deepEqual(f.writes, [], String(change))
  }
  for (const branch of ['security/a', 'breaking/a', 'mixed/a', 'remove/a', 'other/feat/a', 'build/deps-other', 'feat/', 'FIX/x']) {
    const f = fixture(branch)
    await label(f)
    assert.deepEqual(f.writes, [])
  }
})

test('preserve overrides and report conflicts', async () => {
  for (const n of [1, 2, 3]) {
    const f = fixture()
    f.beforeRead = (read, pr) => {
      if (read === n) pr.labels.push({ name: 'Type: Bug' })
    }
    await label(f)
    assert.equal(f.writes.length, n === 3 ? 1 : 0)
    assert.equal(f.warnings.length, n === 3 ? 1 : 0)
  }
  const f = fixture()
  f.pr.labels.push({ name: 'Type: Bug' }, { name: 'Type: Feature' })
  await label(f)
  assert.equal(f.warnings.length, 1)
  f.pr.labels.push({ name: 'release: exclude' })
  await label(f)
  assert.deepEqual(f.writes, [])
})

test('accept a verified workflow even when the run omits the duplicate path', async () => {
  const f = fixture()
  delete f.run.path
  await label(f)
  assert.deepEqual(f.writes, ['Type: Feature'])
})

test('recheck the head and exclusion before writing and report races afterward', async () => {
  for (const n of [2, 3]) {
    for (const change of [
      pr => pr.head.sha = 'new',
      pr => pr.labels.push({ name: 'release: exclude' })
    ]) {
      const f = fixture()
      f.beforeRead = (read, pr) => { if (read === n) change(pr) }
      await label(f)
      assert.equal(f.writes.length, n === 2 ? 0 : 1)
      assert.equal(f.warnings.length, n === 2 ? 0 : 1)
    }
  }
})

test('flag existing category conflicts even without a matching branch rule', async () => {
  const f = fixture('mixed/example')
  f.pr.labels.push({ name: 'Type: Feature' }, { name: 'Type: Documentation' })
  await label(f)
  assert.equal(f.warnings.length, 1)
  assert.deepEqual(f.writes, [])
})
