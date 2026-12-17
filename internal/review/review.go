// Package review evaluates staged Go changes against vulnerability and supporting evidence.
//
// See docs/specs/internal/review/README.md for the package specification.
package review

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/semver"
)

const (
	statusAllowed     = 0
	statusFatal       = 1
	statusIncomplete  = 3
	statusNewAdvisory = 4
)

func Run(ctx context.Context, evidenceFile, goEvidenceFile, versionEvidenceFile, retractionEvidenceFile, releaseEvidenceFile string, now time.Time) (Report, int, error) {
	return run(ctx, goEvidenceFile, versionEvidenceFile, retractionEvidenceFile, releaseEvidenceFile, now, func(result *Report) {
		vulns := loadVulnerabilities(result, evidenceFile, now)
		for i := range result.Changes {
			item := &result.Changes[i]
			evaluateVulnerabilities(item, vulns.targets, vulns.candidates[item.Module], vulns.unavailable)
		}
	})
}

func run(ctx context.Context, goEvidenceFile, versionEvidenceFile, retractionEvidenceFile, releaseEvidenceFile string, now time.Time, evaluateVulns func(*Report)) (Report, int, error) {
	stagedChanges, err := staged.ReadChanges(ctx)
	result := Report{
		Schema: 1, EvaluatedAt: now, Decision: "BLOCK",
		Head: stagedChanges.Head, Index: stagedChanges.Index,
	}
	if err != nil {
		return result, statusFatal, err
	}

	result.Changes = prepareChanges(stagedChanges.Requirements)
	result.Reasons = stagedChanges.Reasons
	if len(stagedChanges.Reasons) > 0 {
		result.BlockingReasons = append(result.BlockingReasons, BlockingReason{Code: "unsupported_scope"})
	}
	result.ManifestMoves = stagedChanges.ManifestMoves
	result.ManifestConflicts = stagedChanges.ManifestConflicts
	evaluateVulns(&result)
	requirements := loadGoRequirements(&result, goEvidenceFile, now)
	versions := loadVersionMetadata(&result, versionEvidenceFile, now)
	retractions := loadRetractions(&result, retractionEvidenceFile, now)
	releases := loadReleaseNotes(&result, releaseEvidenceFile, now)
	for i := range result.Changes {
		evaluateRetraction(&result.Changes[i], retractions, now, result.RetractionEvidenceError != "")
		evaluateVersionMetadata(&result.Changes[i], versions, now, result.VersionEvidenceError != "")
		evaluateReleaseNotes(&result.Changes[i], releases, result.ReleaseEvidenceError != "")
	}
	status := evaluateChanges(&result, requirements)
	result.Checklist = reviewChecklist(result.Changes)

	if issue := stagedChanges.RevalidationIssue(); issue != "" {
		result.Reasons = append(result.Reasons, issue)
		return result, statusFatal, nil
	}
	if status == statusAllowed {
		result.Decision = "ALLOW"
	}
	return result, status, nil
}

func prepareChanges(requirements []diff.RequirementChange) []Change {
	changes := make([]Change, 0, len(requirements))
	for _, requirement := range requirements {
		item := Change{
			Path: requirement.Path, Module: requirement.Module,
			Before: requirement.Before, After: requirement.After,
			Scanner: "vuln", GoRequirements: &GoRequirementReview{Project: requirement.ProjectGo},
		}
		unsupportedCoordinate := (item.Before != "" && !evidence.Supported(item.Module, item.Before)) ||
			(item.After != "" && !evidence.Supported(item.Module, item.After))
		item.observeAmbiguous = requirement.ObserveAmbiguous
		item.unsupportedContext = requirement.Unsupported && !item.observeAmbiguous
		if item.unsupportedContext || unsupportedCoordinate {
			item.Result, item.Reason = "UNKNOWN", "unsupported_target"
		}
		if !requirement.SupportsGoCheck() || unsupportedCoordinate {
			item.GoRequirements.Reason = "unsupported_target"
			item.Retraction.Reason = "unsupported_target"
			item.VersionMetadata.Change, item.VersionMetadata.Reason = "unknown", "unsupported_target"
		}
		changes = append(changes, item)
	}
	return changes
}

type vulnerabilityEvidence struct {
	targets     map[evidence.Coordinate]evidence.Observation
	candidates  map[string][]evidence.Observation
	unavailable string
}

func loadVulnerabilities(result *Report, file string, now time.Time) vulnerabilityEvidence {
	if !needsVulnerabilityEvidence(result.Changes) {
		return vulnerabilityEvidence{}
	}

	data, snapshot, err := evidence.Read(file)
	if err != nil {
		result.Reasons = append(result.Reasons, fmt.Sprintf("evidence_unavailable: %s", err))
		return vulnerabilityEvidence{unavailable: "evidence_unavailable"}
	}
	result.Evidence, result.EvidenceID = &snapshot.Provenance, evidence.ID(data)
	if issue := snapshot.FreshnessIssue(now); issue != "" {
		return vulnerabilityEvidence{unavailable: issue}
	}

	loaded := vulnerabilityEvidence{
		targets:    make(map[evidence.Coordinate]evidence.Observation),
		candidates: make(map[string][]evidence.Observation),
	}
	for _, target := range snapshot.Targets {
		key := evidence.Coordinate{Module: target.Module, Version: target.Version}
		loaded.targets[key] = target
		loaded.candidates[target.Module] = append(loaded.candidates[target.Module], target)
	}
	for name := range loaded.candidates {
		slices.SortFunc(loaded.candidates[name], func(a, b evidence.Observation) int {
			if order := semver.Compare(a.Version, b.Version); order != 0 {
				return order
			}
			return strings.Compare(a.Version, b.Version)
		})
	}
	return loaded
}

func needsVulnerabilityEvidence(changes []Change) bool {
	for _, item := range changes {
		if item.Result == "" && (item.observeAmbiguous || item.After != "") {
			return true
		}
	}
	return false
}

func loadGoRequirements(result *Report, file string, now time.Time) map[evidence.Coordinate]evidence.GoRequirement {
	if file == "" || len(result.Changes) == 0 {
		return nil
	}
	requirements, err := evidence.ReadGoRequirements(file, now)
	if err != nil {
		result.GoEvidenceError = err.Error()
	}
	return requirements
}

func evaluateChanges(result *Report, requirements map[evidence.Coordinate]evidence.GoRequirement) int {
	for i := range result.Changes {
		item := &result.Changes[i]
		evaluateGoRequirements(item, requirements, result.GoEvidenceError != "")
		block := BlockingReason{ChangeIndex: &i}
		switch item.Result {
		case "FAIL":
			block.Code = "advisory_newly_reported"
		case "UNKNOWN":
			switch item.Reason {
			case "unsupported_target", diff.AmbiguousCorrespondence:
				block.Code = "unsupported_scope"
			default:
				block.Check = "vulnerability"
				block.Code = coverageCode(item.Reason)
			}
		default:
			continue
		}
		result.BlockingReasons = append(result.BlockingReasons, block)
	}
	if len(result.BlockingReasons) == 0 {
		return statusAllowed
	}
	for _, block := range result.BlockingReasons {
		if block.Code != "advisory_newly_reported" {
			return statusIncomplete
		}
	}
	return statusNewAdvisory
}

func coverageCode(reason string) string {
	switch reason {
	case "observation_missing":
		return "evidence_missing"
	case "evidence_stale", "dataset_stale":
		return "evidence_stale"
	default:
		return "evidence_incomplete"
	}
}
