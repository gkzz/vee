import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

export function git(repo,...args) {
  return execFileSync('git',['--no-pager','--no-replace-objects','-c','core.fsmonitor=false',
    '-c','core.hooksPath=/dev/null','-C',repo,...args],{
    encoding:'utf8',maxBuffer:16*1024*1024,stdio:['ignore','pipe','pipe'],
    env:{PATH:process.env.PATH,GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1',
      GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'',GIT_TERMINAL_PROMPT:'0',GIT_OPTIONAL_LOCKS:'0'}
  })
}

export function researchLockfileSha256() {
  const bytes = readFileSync(new URL('./pnpm-lock.yaml',import.meta.url))
  return createHash('sha256').update(bytes).digest('hex')
}

export function resolveCommit(repo, rev) {
  return git(repo,'rev-parse','--verify','--end-of-options',rev+'^{commit}').trim()
}

export function readLockfile(repo, rev) {
  return git(repo,'cat-file','blob',rev+':pnpm-lock.yaml')
}
