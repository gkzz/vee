package review

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
)

type Change struct {
	observeAmbiguous  bool
	ReleaseNotes      ReleaseNotesReview   `json:"release_notes"`
	Retraction        RetractionReview     `json:"retraction"`
	VersionMetadata   VersionReview        `json:"version_metadata"`
	GoRequirements    *GoRequirementReview `json:"go_requirements,omitempty"`
	Path              string               `json:"path"`
	Module            string               `json:"module"`
	Before            string               `json:"before,omitempty"`
	After             string               `json:"after,omitempty"`
	Scanner           string               `json:"scanner"`
	Result            string               `json:"result"`
	Reason            string               `json:"reason"`
	EvidenceReason    string               `json:"evidence_reason,omitempty"`
	BeforeFindings    []evidence.Finding   `json:"before_findings,omitempty"`
	AfterFindings     []evidence.Finding   `json:"after_findings,omitempty"`
	Introduced        []evidence.Finding   `json:"introduced,omitempty"`
	Resolved          []evidence.Finding   `json:"resolved,omitempty"`
	Suggestion        string               `json:"suggestion,omitempty"`
	AlternativeStatus string               `json:"alternative_status,omitempty"`
}

type Report struct {
	Policy                  PolicyReport              `json:"policy"`
	ManifestMoves           []staged.ManifestMove     `json:"manifest_moves,omitempty"`
	ManifestConflicts       []staged.ManifestConflict `json:"manifest_conflicts,omitempty"`
	RetractionEvidenceError string                    `json:"retraction_evidence_error,omitempty"`
	ReleaseEvidenceError    string                    `json:"release_evidence_error,omitempty"`
	VersionEvidenceError    string                    `json:"version_evidence_error,omitempty"`
	GoEvidenceError         string                    `json:"go_evidence_error,omitempty"`
	Schema                  int                       `json:"schema"`
	Head                    string                    `json:"head,omitempty"`
	Index                   string                    `json:"index"`
	EvaluatedAt             time.Time                 `json:"evaluated_at"`
	Evidence                *evidence.Provenance      `json:"evidence,omitempty"`
	EvidenceID              string                    `json:"evidence_id,omitempty"`
	Changes                 []Change                  `json:"changes"`
	Reasons                 []string                  `json:"reasons"`
	Decision                string                    `json:"decision"`
}

func Print(writer io.Writer, format string, result Report) error {
	if format == "json" {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Vulnerability coverage policy: %s\n", result.Policy.VulnerabilityCoverage)
	if result.Evidence != nil {
		fmt.Fprintf(&text, "Evidence %q (%q), generated %s, %s\n", result.Evidence.Source, result.Evidence.Dataset, result.Evidence.GeneratedAt.Format(time.RFC3339), result.EvidenceID)
		if result.Evidence.DatasetUpdatedAt != nil {
			fmt.Fprintf(&text, "  Provider %q, dataset updated %s\n", result.Evidence.ProviderVersion, result.Evidence.DatasetUpdatedAt.Format(time.RFC3339))
		}
	}
	for _, move := range result.ManifestMoves {
		fmt.Fprintf(&text, "Manifest move %q → %q (module declaration %q)\n", move.BeforePath, move.AfterPath, move.Module)
	}
	for _, conflict := range result.ManifestConflicts {
		fmt.Fprintf(&text, "Ambiguous manifest correspondence for %q: HEAD %q → index %q\n",
			conflict.Module, conflict.BeforePaths, conflict.AfterPaths)
		for _, cause := range conflict.Causes {
			fmt.Fprintf(&text, "  %s (HEAD %q, index %q)\n", cause.Reason, cause.BeforePaths, cause.AfterPaths)
		}
	}
	hasAdvisory := false
	for _, item := range result.Changes {
		fmt.Fprintf(&text, "[%s] %s %q %s %s → %s (%s)\n", item.Result, item.Scanner, item.Path, item.Module, item.Before, item.After, item.Reason)
		if item.EvidenceReason != "" {
			fmt.Fprintf(&text, "  Evidence (%s)\n", item.EvidenceReason)
		}
		for _, advisory := range item.Introduced {
			fmt.Fprintf(&text, "  Newly reported %q %q\n", advisory.ID, advisory.URL)
		}
		for _, advisory := range item.Resolved {
			fmt.Fprintf(&text, "  No longer reported %q %q\n", advisory.ID, advisory.URL)
		}
		if len(item.BeforeFindings) != 0 && (item.Reason == staged.AmbiguousCorrespondence || item.Reason == "advisory_identity_conflict") {
			fmt.Fprint(&text, "  Advisories observed at baseline")
			for _, advisory := range item.BeforeFindings {
				fmt.Fprintf(&text, " %q", advisory.ID)
			}
			fmt.Fprintln(&text)
		}
		if len(item.AfterFindings) > len(item.Introduced) {
			fmt.Fprint(&text, "  Advisories observed at target")
			for _, advisory := range item.AfterFindings {
				fmt.Fprintf(&text, " %q", advisory.ID)
			}
			fmt.Fprintln(&text)
		}
		printVersionMetadata(&text, item.VersionMetadata)
		printRetraction(&text, item.Retraction)
		hasAdvisory = true
		printReleaseNotes(&text, item.ReleaseNotes)
		if check := item.GoRequirements; check != nil {
			hasAdvisory = true
			fmt.Fprintf(&text, "  Upstream Go requirement %s → %s (%s)\n",
				endpointGoVersion(check.Before, item.Before), endpointGoVersion(check.After, item.After), check.Change)
			project := check.Project
			if project == "" {
				project = "Unknown"
			}
			fmt.Fprintf(&text, "  Project Go requirement %s\n", project)
			fmt.Fprintf(&text, "  [%s] Go requirement (advisory) (%s)\n", check.Compatibility, check.Reason)
			if check.Reason == "project_go_too_low" {
				fmt.Fprintf(&text, "  The target module requires Go %s. Review the project's Go directive and build environment before upgrading.\n", check.After.GoVersion)
			}
		}
		if item.AlternativeStatus != "" {
			fmt.Fprintf(&text, "  Alternative %s %s\n", item.AlternativeStatus, item.Suggestion)
		}
	}
	if result.GoEvidenceError != "" {
		fmt.Fprintf(&text, "  Go evidence unavailable: %q\n", result.GoEvidenceError)
	}
	if result.VersionEvidenceError != "" {
		fmt.Fprintf(&text, "  Version evidence unavailable: %q\n", result.VersionEvidenceError)
	}
	if result.RetractionEvidenceError != "" {
		fmt.Fprintf(&text, "  Retraction evidence unavailable: %q\n", result.RetractionEvidenceError)
	}
	if result.ReleaseEvidenceError != "" {
		fmt.Fprintf(&text, "  Release evidence unavailable: %q\n", result.ReleaseEvidenceError)
	}
	for _, reason := range result.Reasons {
		fmt.Fprintf(&text, "  %q\n", reason)
	}
	if hasAdvisory {
		fmt.Fprintln(&text, "Advisory checks do not affect the decision.")
	}
	for _, reason := range result.Policy.BlockingReasons {
		printPolicyReason(&text, "BLOCKING", reason)
	}
	for _, reason := range result.Policy.Warnings {
		printPolicyReason(&text, "WARNING: non-blocking vulnerability coverage", reason)
	}
	fmt.Fprintln(&text, result.Decision)
	_, err := io.WriteString(writer, text.String())
	return err
}

func printPolicyReason(text *strings.Builder, label string, reason PolicyReason) {
	if reason.Path == "" {
		fmt.Fprintf(text, "[%s] %q\n", label, reason.Reason)
		return
	}
	fmt.Fprintf(text, "[%s] %q %s (%s)\n", label, reason.Path, reason.Module, reason.Reason)
}

func endpointGoVersion(requirement *evidence.GoRequirement, dependencyVersion string) string {
	switch {
	case dependencyVersion == "":
		return "Not applicable"
	case requirement == nil || requirement.GoVersion == "":
		return "Unknown"
	default:
		return requirement.GoVersion
	}
}
