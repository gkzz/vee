package review

import (
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func evaluateVulnerabilities(item *Change, targets map[evidence.Coordinate]evidence.Observation, candidates []evidence.Observation, unavailable string) {
	if item.Result != "" {
		return
	}
	if item.observeAmbiguous {
		item.Result, item.Reason = "UNKNOWN", staged.AmbiguousCorrespondence
		if unavailable != "" {
			item.EvidenceReason = unavailable
			return
		}
		before, hasBefore := targets[evidence.Coordinate{Module: item.Module, Version: item.Before}]
		after, hasAfter := targets[evidence.Coordinate{Module: item.Module, Version: item.After}]
		item.BeforeFindings, item.AfterFindings = before.Findings, after.Findings
		if (item.Before != "" && !hasBefore) || (item.After != "" && !hasAfter) {
			item.EvidenceReason = "observation_missing"
		}
		return
	}
	if item.After == "" {
		item.Result, item.Reason = "PASS", "requirement_removed"
		return
	}
	if unavailable != "" {
		item.Result, item.Reason = "UNKNOWN", unavailable
		return
	}
	before, hasBefore := targets[evidence.Coordinate{Module: item.Module, Version: item.Before}]
	after, hasAfter := targets[evidence.Coordinate{Module: item.Module, Version: item.After}]
	item.BeforeFindings, item.AfterFindings = before.Findings, after.Findings
	missingObservation := !hasAfter || (item.Before != "" && !hasBefore)
	root := advisoryRoots(before.Findings, after.Findings)
	if advisoryIdentityConflict(root, before.Findings, after.Findings) {
		item.Result, item.Reason = "UNKNOWN", "advisory_identity_conflict"
		if missingObservation {
			item.EvidenceReason = "observation_missing"
		}
		return
	}
	if missingObservation {
		item.Result, item.Reason = "UNKNOWN", "observation_missing"
		return
	}
	item.Introduced = introduced(root, before.Findings, after.Findings)
	item.Resolved = introduced(root, after.Findings, before.Findings)
	if len(item.Introduced) == 0 {
		item.Result, item.Reason = "PASS", "no_new_advisory"
	} else {
		item.Result, item.Reason = "FAIL", "advisory_newly_reported"
	}
	if len(after.Findings) > 0 {
		suggestAlternative(item, candidates)
	}
}

func suggestAlternative(item *Change, candidates []evidence.Observation) {
	item.AlternativeStatus = "no_eligible_observed_candidate"
	for _, target := range candidates {
		if target.Published && len(target.Findings) == 0 &&
			semver.Major(target.Version) == semver.Major(item.After) &&
			semver.Compare(target.Version, item.After) > 0 &&
			semver.Prerelease(target.Version) == "" && !module.IsPseudoVersion(target.Version) {
			item.Suggestion, item.AlternativeStatus = target.Version, "candidate_found"
			break
		}
	}
}

// A shared ID or alias links records transitively across both observations.
func advisoryRoots(before, after []evidence.Finding) func(string) string {
	groups := make(map[string]string)
	root := func(id string) string {
		for groups[id] != "" && groups[id] != id {
			parent := groups[id]
			if groups[parent] != "" {
				groups[id] = groups[parent]
			}
			id = parent
		}
		return id
	}
	for _, records := range [][]evidence.Finding{before, after} {
		for _, record := range records {
			for _, alias := range record.Aliases {
				groups[root(alias)] = root(record.ID)
			}
		}
	}
	return root
}

func advisoryIdentityConflict(root func(string) string, observations ...[]evidence.Finding) bool {
	type namespaceInGroup struct{ root, namespace string }
	seen := make(map[namespaceInGroup]string)
	for _, records := range observations {
		for _, record := range records {
			for _, id := range slices.Concat([]string{record.ID}, record.Aliases) {
				namespace, _, hasPrefixSeparator := strings.Cut(id, "-")
				if !hasPrefixSeparator {
					continue
				}
				switch namespace {
				case "CVE", "GHSA", "GO":
					key := namespaceInGroup{root(id), namespace}
					if previous, found := seen[key]; found && previous != id {
						return true
					}
					seen[key] = id
				}
			}
		}
	}
	return false
}

func introduced(root func(string) string, before, after []evidence.Finding) []evidence.Finding {
	known := make(map[string]bool)
	for _, record := range before {
		known[root(record.ID)] = true
	}
	var result []evidence.Finding
	for _, record := range after {
		id := root(record.ID)
		if !known[id] {
			result = append(result, record)
			known[id] = true
		}
	}
	return result
}
