import test from 'node:test'
import assert from 'node:assert/strict'
import { summary } from './summary.mjs'

const row = { name: '::warning::private', direction: 'downgrade' }
const report = { status: 'compared', lockfileChanged: true, direct: [row],
  transitive: [row, { direction: 'upgrade' }], unsupported: [], ambiguous: [] }

test('blind summary excludes changes and untrusted data', () => {
  assert.equal(summary(report), 'Compared reachable paths in the root pnpm lockfile.')
  assert.equal(summary({...report, lockfileChanged: false}), 'Root pnpm lockfile unchanged.')
})

test('counts are opt-in and limited to matched paths', () => {
  const partial = {...report, status: 'partial', unsupported: [row]}
  assert.equal(summary(partial), 'Partial comparison. Some paths could not be compared.')
  assert.match(summary(partial, true), /Version changes on matched paths: 1 direct, 2 transitive, transitive downgrades: 1/)
  assert.ok(!summary(partial, true).includes('private'))
})

test('unsupported input never suggests a zero count', () => {
  assert.equal(summary({...report, status: 'unsupported', lockfileChanged: false}, true),
    'Unsupported pnpm lockfile input.')
})

test('unchanged input preserves partial coverage with or without counts', () => {
  const partial = {...report, lockfileChanged: false, status: 'partial',
    direct: [], transitive: [], unsupported: [row]}
  for (const counts of [false, true]) {
    assert.equal(summary(partial, counts),
      'Root pnpm lockfile unchanged.\n\nPartial comparison. Some paths could not be compared.')
  }
})

test('three paths with the same transitive downgrade count as one version change', () => {
  const shared = {...report, direct: [], transitive: [{...row, pathCount: 3}]}
  assert.match(summary(shared, true),
    /Version changes on matched paths: 0 direct, 1 transitive, transitive downgrades: 1/)
})
