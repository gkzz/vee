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
			if warnOnGap && canWarnOnCoverage(item.Reason, opts.ExplicitEvidence, vulnerabilities) {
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

func canWarnOnCoverage(reason string, explicitFile bool, vulnerabilities vulnerabilityEvidence) bool {
	switch reason {
	case "observation_missing":
		return true
	case "evidence_unavailable":
		return vulnerabilities.missingFile && !explicitFile
	default:
		return reason == vulnerabilities.unavailable && vulnerabilities.freshnessGap
	}
}
