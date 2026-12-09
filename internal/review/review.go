// Package review evaluates staged Go changes against local evidence and prints the result.
package review

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/semver"
)

func Run(ctx context.Context, evidenceFile, goEvidenceFile string, now time.Time) (Report, int, error) {
	changes, err := staged.ReadChanges(ctx)
	result := Report{
		Schema: 1, EvaluatedAt: now, Decision: "BLOCK",
		Head: changes.Head, Index: changes.Index,
	}
	if err != nil {
		return result, 1, err
	}

	result.Changes = reviewChanges(changes.Requirements)
	result.Reasons = changes.Reasons
	vulnerabilities := loadVulnerabilities(&result, evidenceFile, now)
	requirements := loadGoRequirements(&result, goEvidenceFile, now)
	status := evaluateChanges(&result, vulnerabilities, requirements)

	if issue := changes.RevalidationIssue(); issue != "" {
		result.Reasons = append(result.Reasons, issue)
		return result, 1, nil
	}
	if status == 0 {
		result.Decision = "ALLOW"
	}
	return result, status, nil
}

func reviewChanges(requirements []staged.RequirementChange) []Change {
	changes := make([]Change, 0, len(requirements))
	for _, requirement := range requirements {
		item := Change{
			Path: requirement.Path, Module: requirement.Module,
			Before: requirement.Before, After: requirement.After,
			Scanner: "vuln", GoRequirements: &GoRequirementReview{Project: requirement.ProjectGo},
		}
		if requirement.Unsupported ||
			(item.Before != "" && !evidence.Supported(item.Module, item.Before)) ||
			(item.After != "" && !evidence.Supported(item.Module, item.After)) {
			item.Result, item.Reason = "UNKNOWN", "unsupported_target"
		}
		if requirement.GoCheckUnsupported || item.Reason == "unsupported_target" {
			item.GoRequirements.Reason = "unsupported_target"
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
	if !slices.ContainsFunc(result.Changes, func(item Change) bool {
		return item.Result == "" && item.After != ""
	}) {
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

func evaluateChanges(result *Report, vulnerabilities vulnerabilityEvidence, requirements map[evidence.Coordinate]evidence.GoRequirement) int {
	status := 0
	if len(result.Reasons) != 0 {
		status = 3
	}
	for i := range result.Changes {
		item := &result.Changes[i]
		evaluateGoRequirements(item, requirements, result.GoEvidenceError != "")
		evaluateVulnerabilities(item, vulnerabilities.targets, vulnerabilities.candidates[item.Module], vulnerabilities.unavailable)
		switch item.Result {
		case "UNKNOWN":
			status = 3
		case "FAIL":
			if status == 0 {
				status = 4
			}
		}
	}
	return status
}
