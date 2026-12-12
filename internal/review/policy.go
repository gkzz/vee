package review

const (
	CoverageRequired = "required"
	CoverageAdvisory = "advisory"
)

type PolicyReport struct {
	VulnerabilityCoverage string         `json:"vulnerability_coverage"`
	BlockingReasons       []PolicyReason `json:"blocking_reasons,omitempty"`
	Warnings              []PolicyReason `json:"warnings,omitempty"`
}

type PolicyReason struct {
	Reason string `json:"reason"`
	Path   string `json:"path,omitempty"`
	Module string `json:"module,omitempty"`
}

func applyPolicy(result *Report, opts Options, scopeReasons []string, vulnerabilities vulnerabilityEvidence) int {
	mode := CoverageRequired
	if opts.VulnerabilityCoverage == CoverageAdvisory {
		mode = CoverageAdvisory
	}
	result.Policy.VulnerabilityCoverage = mode
	warnOnGap := mode == CoverageAdvisory && len(scopeReasons) == 0
	status := statusAllowed
	for _, reason := range scopeReasons {
		result.Policy.BlockingReasons = append(result.Policy.BlockingReasons, PolicyReason{Reason: reason})
		status = statusIncomplete
	}
	for _, item := range result.Changes {
		reason := PolicyReason{Reason: item.Reason, Path: item.Path, Module: item.Module}
		switch item.Result {
		case "UNKNOWN":
			// FreshnessIssue can report age before detecting a contradictory dataset timestamp.
			if reason.Reason == "evidence_stale" && vulnerabilities.datasetAfterObservation {
				reason.Reason = "dataset_after_observation"
			}
			if warnOnGap && canWarnOnCoverage(reason.Reason, opts.ExplicitEvidence, vulnerabilities.missingFile) {
				result.Policy.Warnings = append(result.Policy.Warnings, reason)
				continue
			}
			result.Policy.BlockingReasons = append(result.Policy.BlockingReasons, reason)
			status = statusIncomplete
		case "FAIL":
			result.Policy.BlockingReasons = append(result.Policy.BlockingReasons, reason)
			if status == statusAllowed {
				status = statusNewAdvisory
			}
		}
	}
	return status
}

func canWarnOnCoverage(reason string, explicitFile, missingFile bool) bool {
	switch reason {
	case "observation_missing", "evidence_stale", "dataset_stale", "dataset_freshness_unknown", "provider_version_unknown":
		return true
	case "evidence_unavailable":
		return missingFile && !explicitFile
	default:
		return false
	}
}
