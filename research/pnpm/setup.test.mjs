import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  copyFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync,
  chmodSync, readlinkSync, rmSync, symlinkSync, writeFileSync
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), 'pnpm-setup-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const cwd = join(root, 'research/pnpm')
  mkdirSync(cwd, { recursive: true })
  copyFileSync(new URL('./Makefile', import.meta.url), join(cwd, 'Makefile'))
  const pnpm = join(root, 'pnpm')
  writeFileSync(pnpm, '#!/bin/sh\nprintf "%s\\n" "$@"\n')
  chmodSync(pnpm, 0o755)
  const setup = () => spawnSync('make', ['-s', 'install-apply'], {
    cwd, encoding: 'utf8', env: { ...process.env, PATH: root + ':' + process.env.PATH }
  })
  return { root, modules: join(cwd, 'node_modules'), setup }
}

test('install uses the frozen research lockfile without a documentation install', t => {
  const { setup } = fixture(t)
  const result = setup()
  assert.equal(result.status, 0, result.stderr)
  assert.deepEqual(result.stdout.trim().split('\n'), ['install', '--frozen-lockfile', '--ignore-scripts'])
})

for (const dangling of [false, true]) {
  test(`setup refuses a ${dangling ? 'dangling' : 'directory'} symlink at node_modules`, t => {
    const { root, modules, setup } = fixture(t)
    const target = join(root, 'external')
    if (!dangling) {
      mkdirSync(target)
      writeFileSync(join(target, 'keep'), 'original')
    }
    symlinkSync(target, modules)
    const result = setup()
    assert.notEqual(result.status, 0)
    assert.match(result.stderr, /Refusing symlinked node_modules/)
    assert.equal(readlinkSync(modules), target)
    if (dangling) {
      assert.equal(existsSync(target), false)
    } else {
      assert.deepEqual(readdirSync(target), ['keep'])
      assert.equal(readFileSync(join(target, 'keep'), 'utf8'), 'original')
    }
  })
}
