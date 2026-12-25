import test from 'node:test'
import assert from 'node:assert/strict'
import label from './label-pr.mjs'
import { fixture } from './label-pr.fixture.mjs'

test('inclusive boundary, specific rules and idempotence', async () => {
  for (const [branch, category] of Object.entries({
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
  for (const branch of ['security/a', 'breaking/a', 'mixed/a', 'remove/a', 'other/feat/a']) {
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
