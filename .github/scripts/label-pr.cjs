const categories = new Map([
  ['renovate', 'Dependencies'], ['feat', 'Feature'], ['feature', 'Feature'],
  ['fix', 'Bug'], ['docs', 'Documentation'], ['refactor', 'Refactoring'],
  ['test', 'Testing'], ['ci', 'CI'], ['chore', 'Maintenance']
])

function classify(branch) {
  const [prefix, topic] = branch.split('/')
  if (!topic) return
  if ((prefix === 'chore' || prefix === 'build') && topic === 'deps') return 'Dependencies'
  return categories.get(prefix)
}

module.exports = async function label({ github, context, core, activation }) {
  const skip = reason => core.info('Skipping classification: ' + reason)
  const start = Date.parse(activation)
  if (!Number.isFinite(start) || new Date(start).toISOString().replace('.000Z', 'Z') !== activation) {
    return skip('missing or invalid UTC activation time')
  }

  const { action, workflow, workflow_run: run, repository } = context.payload
  const id = repository.id
  if (action !== 'completed' || workflow?.name !== 'PR label trigger' ||
      workflow.path !== '.github/workflows/label-trigger.yml' ||
      !workflow.id || workflow.id !== run.workflow_id ||
      (run.path !== undefined && run.path !== workflow.path) ||
      run.event !== 'pull_request' || run.conclusion !== 'success' ||
      !id || run.repository?.id !== id || run.head_repository?.id !== id ||
      !run.head_sha || !run.head_branch || run.pull_requests?.length !== 1) {
    return skip('unexpected trigger or ambiguous PR association')
  }
  const number = run.pull_requests[0].number
  if (!Number.isSafeInteger(number) || number < 1) return skip('invalid PR number')

  const read = async () => {
    const { data: pr } = await github.rest.pulls.get({ ...context.repo, pull_number: number })
    if (pr.number !== number || pr.state !== 'open' || pr.base.repo.id !== id ||
        pr.head.repo?.id !== id || pr.head.sha !== run.head_sha ||
        pr.head.ref !== run.head_branch || !(Date.parse(pr.created_at) >= start)) {
      return skip('legacy, closed or stale PR')
    }
    const names = pr.labels.map(label => label.name.toLowerCase())
    return {
      excluded: names.includes('release: exclude'),
      types: names.filter(name => name.startsWith('type:'))
    }
  }

  const canAdd = async () => {
    const state = await read()
    if (!state) return false
    if (state.types.length > 1) core.warning('Review conflicting PR categories')
    if (state.excluded || state.types.length) {
      skip('excluded or already classified')
      return false
    }
    return true
  }

  if (!await canAdd()) return
  const category = classify(run.head_branch)
  if (!category) return skip('no branch rule')
  const name = 'Type: ' + category
  // Refresh immediately before adding. A maintainer can still edit during the write.
  if (!await canAdd()) return
  await github.rest.issues.addLabels({ ...context.repo, issue_number: number, labels: [name] })
  const after = await read()
  if (!after || after.excluded || after.types.length !== 1 || after.types[0] !== name.toLowerCase()) {
    core.warning('Review concurrent PR changes. No labels were removed.')
  }
}
