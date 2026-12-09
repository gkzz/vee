package review

import (
	"go/version"

	"github.com/gkzz/vee/internal/evidence"
)

type GoRequirementReview struct {
	Before        *evidence.GoRequirement `json:"before,omitempty"`
	After         *evidence.GoRequirement `json:"after,omitempty"`
	Project       string                  `json:"project,omitempty"`
	Change        string                  `json:"change"`
	Compatibility string                  `json:"compatibility"`
	Reason        string                  `json:"reason"`
}

func evaluateGoRequirements(item *Change, requirements map[evidence.Coordinate]evidence.GoRequirement, invalidEvidence bool) {
	check := item.GoRequirements
	check.Change = "go_requirement_change_unknown"
	check.Compatibility = "UNKNOWN"
	if check.Reason == "unsupported_target" {
		return
	}
	before, hasBefore := requirements[evidence.Coordinate{Module: item.Module, Version: item.Before}]
	after, hasAfter := requirements[evidence.Coordinate{Module: item.Module, Version: item.After}]
	if hasBefore {
		check.Before = &before
	}
	if hasAfter {
		check.After = &after
	}
	switch {
	case item.Before == "" || item.After == "":
		check.Change = "go_requirement_change_not_applicable"
	case before.GoVersion != "" && after.GoVersion != "":
		switch version.Compare("go"+after.GoVersion, "go"+before.GoVersion) {
		case -1:
			check.Change = "go_requirement_decreased"
		case 0:
			check.Change = "go_requirement_unchanged"
		case 1:
			check.Change = "go_requirement_increased"
		}
	}
	switch {
	case item.After == "":
		check.Compatibility, check.Reason = "NOT APPLICABLE", "requirement_removed"
	case invalidEvidence:
		check.Reason = "go_evidence_unavailable"
	case !hasAfter:
		check.Reason = "target_go_evidence_missing"
	case after.GoVersion == "":
		check.Reason = "target_go_directive_missing"
	case check.Project == "":
		check.Reason = "project_go_directive_missing"
	case !version.IsValid("go" + check.Project):
		check.Reason = "project_go_directive_invalid"
	case version.Compare("go"+after.GoVersion, "go"+check.Project) > 0:
		check.Compatibility, check.Reason = "REVIEW REQUIRED", "project_go_too_low"
	default:
		check.Compatibility, check.Reason = "PASS", "project_go_meets_requirement"
	}
}
