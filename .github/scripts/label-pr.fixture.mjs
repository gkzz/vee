import assert from 'node:assert/strict'

const activation = '2026-12-01T00:00:00Z'
export function fixture(branch = 'feat/example') {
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
    context: { repo, payload: { action: 'completed', workflow, workflow_run: run, repository } },
    core: { info() {}, warning(message) { warnings.push(message) } },
    github: { rest: {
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
