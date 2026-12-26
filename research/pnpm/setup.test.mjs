import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  copyFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync,
  readlinkSync, realpathSync, rmSync, symlinkSync, writeFileSync
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), 'pnpm-setup-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const cwd = join(root, 'research/pnpm')
  mkdirSync(cwd, { recursive: true })
  copyFileSync(new URL('./Makefile', import.meta.url), join(cwd, 'Makefile'))
  const cache = (name, version) => {
    const path = join(root, 'node_modules/.pnpm', name + '@' + version, 'node_modules', name)
    mkdirSync(path, { recursive: true })
    return realpathSync(path)
  }
  const yaml = cache('js-yaml', '4.3.2')
  const other = cache('js-yaml', '5.5.0')
  cache('semver', '7.8.6')
  cache('json5', '2.2.3')
  const setup = () => spawnSync('make', ['-s', 'setup'], { cwd, encoding: 'utf8' })
  return { root, modules: join(cwd, 'node_modules'), setup, yaml, other }
}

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

test('setup accepts the pinned links and rejects a different cached version without replacing it', t => {
  const { modules, setup, yaml, other } = fixture(t)
  const link = join(modules, 'js-yaml')
  assert.equal(setup().status, 0)
  assert.equal(setup().status, 0)
  assert.equal(realpathSync(link), yaml)
  rmSync(link)
  symlinkSync(other, link)
  const result = setup()
  assert.notEqual(result.status, 0)
  assert.match(result.stderr, /js-yaml@4\.3\.2/)
  assert.equal(realpathSync(link), other)
})
