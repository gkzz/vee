import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { checkFixture, checkPublicTests, replayRows, repoPath } from './parity.mjs'

const table = readFileSync(new URL('./testdata/traversal/README.md',import.meta.url),'utf8')

test('replay inputs must cover each pinned range once, in any order', () => {
  const rows = table.split('\n').filter(line => line.startsWith('| ') && line.includes('`'))
  const reversed = rows.toReversed().join('\n')
  assert.equal(replayRows(reversed,table).length,6)
  assert.throws(() => replayRows(reversed.replace(rows.at(-1),rows[0]),table))
  assert.throws(() => replayRows(reversed.replace('dotfiles','vee'),table))
})

test('a renamed vee checkout uses its own history and sibling clones', () => {
  assert.equal(repoPath('/work/vee-parity','vee'),'/work/vee-parity')
  assert.equal(repoPath('/work/vee-parity','dotfiles'),'/work/dotfiles')
})

test('public fixture checks require the pinned test and six passing subtests', () => {
  const events = ['base','downgrade','peer','ambiguous','removed','unsupported']
    .map(name => ({Test:'TestTraversalBaseline/'+name,Action:'pass'}))
  const verify = (results,source='original') => checkPublicTests(results,source,'original')
  verify(events)
  assert.throws(() => verify([]))
  assert.throws(() => verify(events.slice(1)))
  assert.throws(() => verify(events,'changed expectations'))
  assert.throws(() => verify([...events.slice(1),{...events[0],Action:'skip'}]))
})

test('peer fixture cannot be replaced by another partial comparison', () => {
  const read = name => readFileSync(new URL('./testdata/traversal/pnpm-lock.'+name+'.yaml',import.meta.url),'utf8')
  const peer = read('peer')
  checkFixture('peer',peer,peer)
  assert.throws(() => checkFixture('peer',read('ambiguous'),peer),/peer fixture differs from baseline/)
})
