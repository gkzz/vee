import { review } from './diff.mjs'

// Only fixed text and counts may reach Actions. Parser errors can quote the input.
export function summary(report, counts = false) {
  if (report.status === 'unsupported') return 'Unsupported pnpm lockfile input.'
  if (!report.lockfileChanged) return 'Root pnpm lockfile unchanged.'
  const coverage = report.status === 'partial'
    ? 'Partial comparison. Some paths could not be compared.'
    : 'Compared reachable paths in the root pnpm lockfile.'
  if (!counts) return coverage
  const downgrades = report.transitive.filter(row => row.direction === 'downgrade').length
  return coverage + '\n\nMatched paths: ' + report.direct.length + ' direct, ' +
    report.transitive.length + ' transitive, transitive downgrades: ' + downgrades
}

if (import.meta.main) {
  const { REPO, BASE, HEAD_SHA, SHOW_COUNTS } = process.env
  try {
    const report = review(REPO, BASE, HEAD_SHA)
    console.log(summary(report, SHOW_COUNTS === 'true'))
    if (report.status === 'unsupported') process.exitCode = 2
  } catch {
    console.log('Comparison unavailable. Check local history and both root lockfiles.')
    process.exitCode = 2
  }
}
