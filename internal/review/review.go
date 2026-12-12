// Package review evaluates staged Go changes against local evidence and prints the result.
//
// See docs/specs/internal/review/README.md for the package specification.
package review

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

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

type Options struct {
	EvidenceFile           string
	GoEvidenceFile         string
	VersionEvidenceFile    string
	RetractionEvidenceFile string
	ReleaseEvidenceFile    string
	ExplicitEvidence       bool
	VulnerabilityCoverage  string
}

func Run(ctx context.Context, opts Options, now time.Time) (Report, int, error) {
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
	result.ManifestMoves = stagedChanges.ManifestMoves
	result.ManifestConflicts = stagedChanges.ManifestConflicts
	vulnerabilities := loadVulnerabilities(&result, opts.EvidenceFile, now)
	requirements := loadGoRequirements(&result, opts.GoEvidenceFile, now)
	versions := loadVersionMetadata(&result, opts.VersionEvidenceFile, now)
	retractions := loadRetractions(&result, opts.RetractionEvidenceFile, now)
	releases := loadReleaseNotes(&result, opts.ReleaseEvidenceFile, now)
	for i := range result.Changes {
		evaluateRetraction(&result.Changes[i], retractions, now, result.RetractionEvidenceError != "")
		evaluateVersionMetadata(&result.Changes[i], versions, now, result.VersionEvidenceError != "")
		evaluateReleaseNotes(&result.Changes[i], releases, result.ReleaseEvidenceError != "")
	}
	evaluateChanges(&result, vulnerabilities, requirements)
	status := applyPolicy(&result, opts, stagedChanges.Reasons, vulnerabilities)

	if issue := stagedChanges.RevalidationIssue(); issue != "" {
		result.Reasons = append(result.Reasons, issue)
		result.Policy.BlockingReasons = append(result.Policy.BlockingReasons, PolicyReason{Reason: issue})
		return result, statusFatal, nil
	}
	if status == statusAllowed {
		result.Decision = "ALLOW"
	}
	return result, status, nil
}

func prepareChanges(requirements []staged.RequirementChange) []Change {
	changes := make([]Change, 0, len(requirements))
	for _, requirement := range requirements {
		item := Change{
			Path: requirement.Path, Module: requirement.Module,
			Before: requirement.Before, After: requirement.After,
			Scanner: "vuln", GoRequirements: &GoRequirementReview{Project: requirement.ProjectGo},
		}
		unsupportedCoordinate := (item.Before != "" && !evidence.Supported(item.Module, item.Before)) ||
			(item.After != "" && !evidence.Supported(item.Module, item.After))
		item.observeAmbiguous = requirement.ObserveAmbiguous && !unsupportedCoordinate
		if !item.observeAmbiguous && (requirement.Unsupported || unsupportedCoordinate) {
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
	targets      map[evidence.Coordinate]evidence.Observation
	candidates   map[string][]evidence.Observation
	unavailable  string
	missingFile  bool
	freshnessGap bool
}

func loadVulnerabilities(result *Report, file string, now time.Time) vulnerabilityEvidence {
	if !needsVulnerabilityEvidence(result.Changes) {
		return vulnerabilityEvidence{}
	}

	data, snapshot, err := evidence.Read(file)
	if err != nil {
		result.Reasons = append(result.Reasons, fmt.Sprintf("evidence_unavailable: %s", err))
		return vulnerabilityEvidence{unavailable: "evidence_unavailable", missingFile: os.IsNotExist(err)}
	}
	result.Evidence, result.EvidenceID = &snapshot.Provenance, evidence.ID(data)
	if issue := snapshot.FreshnessIssue(now); issue != "" {
		loaded := vulnerabilityEvidence{unavailable: issue}
		switch issue {
		case "evidence_stale", "dataset_stale", "dataset_freshness_unknown", "provider_version_unknown":
			// A stale observation can mask a contradictory dataset timestamp in FreshnessIssue.
			loaded.freshnessGap = snapshot.DatasetUpdatedAt == nil || !snapshot.DatasetUpdatedAt.After(snapshot.GeneratedAt)
		}
		return loaded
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

func evaluateChanges(result *Report, vulnerabilities vulnerabilityEvidence, requirements map[evidence.Coordinate]evidence.GoRequirement) {
	for i := range result.Changes {
		item := &result.Changes[i]
		evaluateGoRequirements(item, requirements, result.GoEvidenceError != "")
		evaluateVulnerabilities(item, vulnerabilities.targets, vulnerabilities.candidates[item.Module], vulnerabilities.unavailable)
	}
}
