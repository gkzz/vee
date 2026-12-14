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
	observeAmbiguous   bool
	unsupportedContext bool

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
	BeforeOSV         *OSVCoverage         `json:"before_osv,omitempty"`
	AfterOSV          *OSVCoverage         `json:"after_osv,omitempty"`
	OSVDetailFailures []OSVDetailFailure   `json:"osv_detail_failures,omitempty"`
	OSVIdentityIDs    []string             `json:"osv_identity_ids,omitempty"`
	Introduced        []evidence.Finding   `json:"introduced,omitempty"`
	Resolved          []evidence.Finding   `json:"resolved,omitempty"`
	StillReported     []evidence.Finding   `json:"still_reported,omitempty"`
	Suggestion        string               `json:"suggestion,omitempty"`
	AlternativeStatus string               `json:"alternative_status,omitempty"`
}

type BlockingReason struct {
	Code        string `json:"code"`
	Check       string `json:"check,omitempty"`
	ChangeIndex *int   `json:"change_index,omitempty"`
}

type Report struct {
	BlockingReasons         []BlockingReason          `json:"blocking_reasons,omitzero"`
	Checklist               []ChecklistItem           `json:"checklist,omitempty"`
	Recovery                []RecoveryStep            `json:"recovery,omitempty"`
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
	OnlineOSV               *OSVReview                `json:"online_osv,omitempty"`
	EvidenceID              string                    `json:"evidence_id,omitempty"`
	Changes                 []Change                  `json:"changes"`
	Reasons                 []string                  `json:"reasons"`
	Decision                string                    `json:"decision"`
}

func Print(writer io.Writer, format string, result Report) error {
	if format == "json" {
		// A nil slice on a blocked review means structured reasons are unavailable.
		if result.Decision == "ALLOW" && result.BlockingReasons == nil {
			result.BlockingReasons = []BlockingReason{}
		}
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)
	}

	var text strings.Builder
	if result.Evidence != nil {
		fmt.Fprintf(&text, "Evidence %q (%q), generated %s, %s\n", result.Evidence.Source, result.Evidence.Dataset, result.Evidence.GeneratedAt.Format(time.RFC3339), result.EvidenceID)
		if result.Evidence.DatasetUpdatedAt != nil {
			fmt.Fprintf(&text, "  Provider %q, dataset updated %s\n", result.Evidence.ProviderVersion, result.Evidence.DatasetUpdatedAt.Format(time.RFC3339))
		}
	}
	if result.OnlineOSV != nil {
		batch := result.OnlineOSV
		fmt.Fprintf(&text, "OSV %s (%s), server build %s, database revision %s\n",
			batch.Endpoint, batch.APIVersion, batch.ServerBuild, batch.DatabaseRevision)
		if !batch.StartedAt.IsZero() {
			fmt.Fprintf(&text, "  %d queries, %s to %s\n", len(batch.Targets),
				batch.StartedAt.Format(time.RFC3339Nano), batch.FinishedAt.Format(time.RFC3339Nano))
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
	goBlocks := result.goBlocks()
	for i, item := range result.Changes {
		fmt.Fprintf(&text, "[%s] %s %q %s %s → %s (%s)\n", item.Result, item.Scanner, item.Path, item.Module, item.Before, item.After, item.Reason)
		if item.EvidenceReason != "" {
			fmt.Fprintf(&text, "  Evidence (%s)\n", item.EvidenceReason)
		}
		if result.OnlineOSV != nil {
			fmt.Fprintln(&text, "  Required check — OSV vulnerability comparison")
		}
		printOSVCoverage(&text, "Before", item.BeforeOSV, item.BeforeFindings)
		printOSVCoverage(&text, "After", item.AfterOSV, item.AfterFindings)
		for _, failure := range item.OSVDetailFailures {
			fmt.Fprintf(&text, "  OSV advisory detail %q (%s)\n", failure.ID, failure.Reason)
		}
		for _, advisory := range item.Introduced {
			fmt.Fprintf(&text, "  Newly reported %q %q\n", advisory.ID, advisory.URL)
		}
		for _, advisory := range item.Resolved {
			fmt.Fprintf(&text, "  No longer reported %q %q\n", advisory.ID, advisory.URL)
		}
		for _, advisory := range item.StillReported {
			fmt.Fprintf(&text, "  Still reported %q\n", advisory.ID)
		}
		if item.BeforeOSV == nil && item.Reason == staged.AmbiguousCorrespondence && len(item.BeforeFindings) != 0 {
			fmt.Fprint(&text, "  Advisories observed at baseline")
			for _, advisory := range item.BeforeFindings {
				fmt.Fprintf(&text, " %q", advisory.ID)
			}
			fmt.Fprintln(&text)
		}
		if item.AfterOSV == nil && len(item.AfterFindings) > 0 {
			printTargetSummary(&text, item)
		}
		if result.OnlineOSV != nil {
			fmt.Fprintln(&text, "  Supporting checks")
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
			level := "advisory"
			if _, blocked := goBlocks[i]; blocked {
				level = "blocking"
			}
			fmt.Fprintf(&text, "  [%s] Go requirement (%s) (%s)\n", check.Compatibility, level, check.Reason)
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
	printChecklist(&text, result)
	if hasAdvisory && result.OnlineOSV == nil {
		fmt.Fprintln(&text, "Advisory checks do not affect the decision.")
	}
	printRecovery(&text, result)
	fmt.Fprintln(&text, result.Decision)
	_, err := io.WriteString(writer, text.String())
	return err
}

func printTargetSummary(text *strings.Builder, item Change) {
	seen := findingIDs(item.Introduced)
	for _, finding := range item.StillReported {
		seen[finding.ID] = struct{}{}
	}
	started := false
	for _, finding := range item.AfterFindings {
		if _, ok := seen[finding.ID]; ok {
			continue
		}
		seen[finding.ID] = struct{}{}
		if !started {
			fmt.Fprint(text, "  Advisories observed at target")
			started = true
		}
		fmt.Fprintf(text, " %q", finding.ID)
	}
	if started {
		fmt.Fprintln(text)
	}
}

func printOSVCoverage(text *strings.Builder, side string, coverage *OSVCoverage, findings []evidence.Finding) {
	if coverage == nil {
		return
	}
	fmt.Fprintf(text, "  %s OSV: %s", side, coverage.Status)
	if coverage.Reason != "" {
		fmt.Fprintf(text, " (%s)", coverage.Reason)
	}
	if coverage.Query != nil {
		fmt.Fprintf(text, " [query %d, pages %d]", *coverage.Query, coverage.Pages)
	}
	fmt.Fprintln(text)
	if coverage.Status == "Complete" && len(findings) == 0 {
		fmt.Fprintln(text, "    OSV reported no known vulnerabilities for this module version at lookup time.")
	}
	if len(findings) != 0 {
		fmt.Fprint(text, "    Advisory IDs:")
		for _, finding := range findings {
			fmt.Fprintf(text, " %q", finding.ID)
		}
		fmt.Fprintln(text)
	}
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
