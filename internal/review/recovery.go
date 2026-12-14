package review

import (
	"fmt"
	"strings"

	"github.com/gkzz/vee/internal/staged"
)

// RecoveryStep links a blocking reason to the original evidence in the report.
type RecoveryStep struct {
	Reason      string `json:"reason"`
	Message     string `json:"message"`
	ReasonIndex *int   `json:"reason_index,omitempty"`
	ChangeIndex *int   `json:"change_index,omitempty"`
	Side        string `json:"side,omitempty"`
}

func onlineRecovery(report Report) []RecoveryStep {
	var steps []RecoveryStep
	goBlocks := report.goBlocks()
	for i, detail := range report.Reasons {
		reason, _, _ := strings.Cut(detail, ": ")
		steps = append(steps, RecoveryStep{ReasonIndex: &i, Reason: reason, Message: recoveryMessage(reason)})
	}
	for i, item := range report.Changes {
		start := len(steps)
		for _, side := range []struct {
			name, version string
			coverage      *OSVCoverage
		}{{"before", item.Before, item.BeforeOSV}, {"after", item.After, item.AfterOSV}} {
			if side.coverage == nil || side.coverage.Reason == "" {
				continue
			}
			reason := side.coverage.Reason
			// A missing declaration has no coordinate to fix. An unresolved
			// manifest mapping still needs attention on that side.
			if side.version == "" && reason != staged.AmbiguousCorrespondence {
				continue
			}
			var message string
			if reason == "target_not_authorized" {
				message = fmt.Sprintf("If public and approved for disclosure to api.osv.dev, add --allow-osv-target %s@%s to the review command.", item.Module, side.version)
			} else {
				message = recoveryMessage(reason)
			}
			steps = append(steps, RecoveryStep{ChangeIndex: &i, Side: side.name, Reason: reason, Message: message})
		}
		// Side-specific failures already explain an incomplete comparison.
		if len(steps) == start && (item.Result == "UNKNOWN" || item.Result == "FAIL") {
			step := RecoveryStep{ChangeIndex: &i, Reason: item.Reason, Message: recoveryMessage(item.Reason)}
			if item.Reason == "advisory_newly_reported" {
				step.Side = "after"
			}
			steps = append(steps, step)
		}
		if block, ok := goBlocks[i]; ok && report.OnlineOSV != nil {
			if step, ok := goRecovery(block, item); ok {
				steps = append(steps, step)
			}
		}
	}
	return steps
}

func (report Report) goBlocks() map[int]BlockingReason {
	if report.Decision != "BLOCK" || len(report.BlockingReasons) == 0 {
		return nil
	}
	blocks := make(map[int]BlockingReason)
	for _, block := range report.BlockingReasons {
		if block.ChangeIndex != nil && (block.Check == "go_requirement" || block.Code == "go_requirement_exceeded") {
			blocks[*block.ChangeIndex] = block
		}
	}
	return blocks
}

func goRecovery(block BlockingReason, item Change) (RecoveryStep, bool) {
	if item.GoRequirements == nil {
		return RecoveryStep{}, false
	}
	step := RecoveryStep{ChangeIndex: block.ChangeIndex, Reason: item.GoRequirements.Reason}
	if block.Code == "go_requirement_exceeded" && step.Reason == "project_go_too_low" {
		step.Reason = block.Code
		step.Message = fmt.Sprintf("Compare the go directive in staged %q with the target requirement. Update the directive and toolchain or choose a compatible target.", item.Path)
		return step, true
	}
	if block.Check != "go_requirement" {
		return RecoveryStep{}, false
	}
	code := "evidence_incomplete"
	switch step.Reason {
	case "project_go_directive_missing":
		step.Message = fmt.Sprintf("Add a valid go directive to staged %q.", item.Path)
	case "project_go_directive_invalid":
		step.Message = fmt.Sprintf("Correct the go directive in staged %q.", item.Path)
	case "target_go_evidence_missing":
		code = "evidence_missing"
		step.Message = fmt.Sprintf("Use --go-evidence FILE with a local observation for %s@%s.", item.Module, item.After)
		if item.AfterOSV == nil || item.AfterOSV.Reason != "private_module" {
			step.Message += fmt.Sprintf(" If this module is public and you are approved to share its path and versions from HEAD and the index with proxy.golang.org, run vee evidence go --staged --allow-module %s --out FILE separately. Choose a trusted path outside the repository for FILE.", item.Module)
		}
	case "go_evidence_unavailable":
		step.Message = "Check the --go-evidence file path, readability and contents or replace it with a valid file."
	case "target_go_directive_missing":
		step.Message = fmt.Sprintf("The upstream manifest for %s@%s has no go directive. Check upstream requirements or choose a version with a declared requirement.", item.Module, item.After)
	default:
		return RecoveryStep{}, false
	}
	return step, block.Code == code
}

func recoveryMessage(reason string) string {
	switch reason {
	case "snapshot_changed_during_review":
		return "HEAD or the staged inputs changed. Check the staged diff and rerun the review against the current snapshot."
	case "snapshot_revalidation_failed":
		return "Resolve the reported Git read or consistency error and rerun the review."
	case "unsupported_workspace_change":
		return "Review the staged workspace changes and their effect on module selection separately."
	case "unsupported_module_identity_change":
		return "Check the changed module directive and verify which declarations belong to each module."
	case "unsupported_manifest":
		return "Check that go.mod is a regular file in each snapshot where it exists."
	case "unsupported_manifest_context":
		return "Check for replace or exclude directives, workspace settings and path changes that affect this manifest."
	case staged.AmbiguousCorrespondence:
		return "Compare manifest moves and module directives to resolve ambiguous matches between HEAD and the index."
	case "unsupported_target":
		return "Check the declared module path, canonical version and any workspace or replacement overrides."
	case "private_module":
		return "GOPRIVATE excludes this module. Keep it private and review it using an approved internal process."
	case "osv_batch_limit":
		return "The batch exceeds 1,000 queries. Review smaller independent sets of staged changes."
	case "osv_http_429":
		return "OSV returned a rate limit response. Wait before retrying the review."
	case "osv_timeout", "osv_canceled", "osv_request_failed":
		return "The lookup did not finish. Check connectivity to api.osv.dev and rerun the review."
	case "osv_invalid_response", "osv_page_limit", "osv_repeated_token", "osv_response_too_large":
		return "OSV coverage is incomplete. Check the response or pagination limit before retrying. Findings may be partial."
	case "advisory_identity_conflict":
		return "Inspect the reported IDs and conflicting OSV aliases before comparing these versions again."
	case "advisory_identity_unavailable":
		return "Advisory details were unavailable. Retry when OSV can provide the records needed to compare the IDs."
	case "advisory_newly_reported":
		return "Review the newly reported IDs for the target version and check upstream fixes before staging an alternative."
	}
	if strings.HasPrefix(reason, "osv_http_") {
		return "Check the OSV HTTP status and service availability before retrying."
	}
	return "Inspect the affected staged inputs and required evidence before retrying."
}

func printRecovery(text *strings.Builder, report Report) {
	if len(report.Recovery) == 0 {
		return
	}
	fmt.Fprintln(text, "\nBlocking reasons and next steps")
	for _, step := range report.Recovery {
		if step.ReasonIndex != nil {
			_, detail, ok := strings.Cut(report.Reasons[*step.ReasonIndex], ": ")
			if ok && detail != "" {
				fmt.Fprintf(text, "  %q", detail)
			} else if step.Reason == staged.AmbiguousCorrespondence {
				fmt.Fprint(text, "  Manifest correspondence")
			} else {
				fmt.Fprint(text, "  Review")
			}
		} else if step.ChangeIndex != nil {
			item := report.Changes[*step.ChangeIndex]
			fmt.Fprintf(text, "  %q %s", item.Path, item.Module)
			if step.Side == "" {
				fmt.Fprintf(text, " %s → %s", item.Before, item.After)
			} else {
				version := item.Before
				if step.Side == "after" {
					version = item.After
				}
				fmt.Fprintf(text, " (%s)", strings.TrimSpace(step.Side+" "+version))
			}
		}
		fmt.Fprintf(text, " [%s]\n    %s\n", step.Reason, step.Message)
	}
}
