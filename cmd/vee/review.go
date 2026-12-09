package main

import (
	"context"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type change struct {
	GoRequirements    *goRequirementReview `json:"go_requirements,omitempty"`
	Path              string               `json:"path"`
	Module            string               `json:"module"`
	Before            string               `json:"before,omitempty"`
	After             string               `json:"after,omitempty"`
	Scanner           string               `json:"scanner"`
	Result            string               `json:"result"`
	Reason            string               `json:"reason"`
	BeforeFindings    []finding            `json:"before_findings,omitempty"`
	AfterFindings     []finding            `json:"after_findings,omitempty"`
	Introduced        []finding            `json:"introduced,omitempty"`
	Resolved          []finding            `json:"resolved,omitempty"`
	Suggestion        string               `json:"suggestion,omitempty"`
	AlternativeStatus string               `json:"alternative_status,omitempty"`
}

type report struct {
	GoEvidenceError string      `json:"go_evidence_error,omitempty"`
	Schema          int         `json:"schema"`
	Head            string      `json:"head,omitempty"`
	Index           string      `json:"index"`
	EvaluatedAt     time.Time   `json:"evaluated_at"`
	Evidence        *provenance `json:"evidence,omitempty"`
	EvidenceID      string      `json:"evidence_id,omitempty"`
	Changes         []change    `json:"changes"`
	Reasons         []string    `json:"reasons"`
	Decision        string      `json:"decision"`
}

func declarations(raw, name string) (*modfile.File, error) {
	if raw == "" {
		return nil, fmt.Errorf("empty manifest %q", name)
	}
	manifest, err := modfile.Parse(name, []byte(raw), func(_, version string) (string, error) { return version, nil })
	if err != nil {
		return nil, err
	}
	if manifest.Module == nil {
		return nil, fmt.Errorf("module directive missing in %q", name)
	}
	return manifest, nil
}

func changes(g gitReader, snapshot gitSnapshot) ([]change, []string, error) {
	result := []change{}
	reasons := []string{}
	workspace := false
	for _, inventory := range []map[string]entry{snapshot.before, snapshot.after} {
		for name := range inventory {
			workspace = workspace || path.Base(name) == "go.work"
		}
	}
	removed, added := false, false
	for _, name := range strings.Split(snapshot.changed, "\x00") {
		if path.Base(name) == "go.work" {
			reasons = append(reasons, "unsupported_workspace_change: "+name)
		}
		if path.Base(name) != "go.mod" {
			continue
		}
		before, after := snapshot.before[name], snapshot.after[name]
		removed = removed || after.mode == ""
		added = added || before.mode == ""
		versions := [2]map[string]string{}
		owners := [2]string{}
		var projectGo string
		unsupported, unsupportedGo := false, false
		for side, value := range []entry{before, after} {
			versions[side] = make(map[string]string)
			if value.mode == "" {
				inventory := snapshot.before
				if side == 1 {
					inventory = snapshot.after
				}
				for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
					if inventory[parent].mode != "" {
						unsupported = true
					}
				}
				continue
			}
			if value.mode != "100644" && value.mode != "100755" {
				unsupportedGo = true
				reasons = append(reasons, "unsupported_manifest: "+name)
				continue
			}
			raw, err := g.manifest(value, name)
			if err != nil {
				return nil, nil, err
			}
			manifest, err := declarations(raw, name)
			if err != nil {
				return nil, nil, err
			}
			owners[side] = manifest.Module.Mod.Path
			if side == 1 && manifest.Go != nil {
				projectGo = manifest.Go.Version
			}
			unsupported = unsupported || len(manifest.Replace) != 0 || len(manifest.Exclude) != 0
			for _, req := range manifest.Require {
				if _, duplicate := versions[side][req.Mod.Path]; duplicate {
					return nil, nil, fmt.Errorf("duplicate requirement in %q: %s", name, req.Mod.Path)
				}
				versions[side][req.Mod.Path] = req.Mod.Version
			}
		}
		if before.mode != "" && after.mode != "" && owners[0] != owners[1] {
			reasons = append(reasons, "unsupported_module_identity_change: "+name)
			unsupported = true
		}
		if unsupported {
			reasons = append(reasons, "unsupported_manifest_context: "+name)
		}
		keys := maps.Clone(versions[0])
		maps.Copy(keys, versions[1])
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			old, next := versions[0][key], versions[1][key]
			if old == next {
				continue
			}
			item := change{
				Path: name, Module: key, Before: old, After: next, Scanner: "vuln",
				GoRequirements: &goRequirementReview{Project: projectGo},
			}
			if workspace || unsupported || (old != "" && !supported(key, old)) || (next != "" && !supported(key, next)) {
				item.Result, item.Reason = "UNKNOWN", "unsupported_target"
			}
			if unsupportedGo || item.Reason == "unsupported_target" {
				item.GoRequirements.Reason = "unsupported_target"
			}
			result = append(result, item)
		}
	}
	if removed && added {
		reasons = append(reasons, "unsupported_manifest_correspondence")
		for i := range result {
			item := &result[i]
			if snapshot.before[item.Path].mode == "" || snapshot.after[item.Path].mode == "" {
				item.GoRequirements.Reason = "unsupported_target"
			}
		}
	}
	return result, reasons, nil
}

// A shared ID or alias links records transitively across both observations.
func advisoryRoots(before, after []finding) func(string) string {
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
	for _, records := range [][]finding{before, after} {
		for _, record := range records {
			for _, alias := range record.Aliases {
				groups[root(alias)] = root(record.ID)
			}
		}
	}
	return root
}

func advisoryIdentityConflict(root func(string) string, observations ...[]finding) bool {
	type namespaceInGroup struct{ root, namespace string }
	seen := make(map[namespaceInGroup]string)
	for _, records := range observations {
		for _, record := range records {
			for _, id := range slices.Concat([]string{record.ID}, record.Aliases) {
				namespace, _, _ := strings.Cut(id, "-")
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

func introduced(root func(string) string, before, after []finding) []finding {
	known := make(map[string]bool)
	for _, record := range before {
		known[root(record.ID)] = true
	}
	var result []finding
	for _, record := range after {
		id := root(record.ID)
		if !known[id] {
			result = append(result, record)
			known[id] = true
		}
	}
	return result
}

func evaluate(item *change, targets map[coordinate]observation, candidates []observation, unavailable string) {
	if item.Result != "" {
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
	before, hasBefore := targets[coordinate{item.Module, item.Before}]
	after, hasAfter := targets[coordinate{item.Module, item.After}]
	item.BeforeFindings, item.AfterFindings = before.Findings, after.Findings
	if !hasAfter || (item.Before != "" && !hasBefore) {
		item.Result, item.Reason = "UNKNOWN", "observation_missing"
		return
	}
	root := advisoryRoots(before.Findings, after.Findings)
	if advisoryIdentityConflict(root, before.Findings, after.Findings) {
		item.Result, item.Reason = "UNKNOWN", "advisory_identity_conflict"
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

func suggestAlternative(item *change, candidates []observation) {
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

func review(ctx context.Context, file, goFile string, now time.Time) (report, int, error) {
	result := report{Schema: 1, EvaluatedAt: now, Decision: "BLOCK"}
	g, err := newGitReader(ctx)
	if err != nil {
		return result, 1, err
	}
	snapshot, err := g.capture()
	if err != nil {
		return result, 1, err
	}
	result.Head = snapshot.head
	result.Index = snapshot.indexID()
	result.Changes, result.Reasons, err = changes(g, snapshot)
	if err != nil {
		return result, 1, err
	}
	var unavailable string
	targets := make(map[coordinate]observation)
	candidates := make(map[string][]observation)
	for _, item := range result.Changes {
		if item.Result != "" || item.After == "" {
			continue
		}
		data, loaded, readErr := readEvidence(file)
		if readErr != nil {
			unavailable = "evidence_unavailable"
			result.Reasons = append(result.Reasons, fmt.Sprintf("%s: %s", unavailable, readErr))
			break
		}
		result.Evidence, result.EvidenceID = &loaded.provenance, evidenceID(data)
		unavailable = loaded.freshnessIssue(now)
		if unavailable == "" {
			for _, target := range loaded.Targets {
				targets[coordinate{target.Module, target.Version}] = target
				candidates[target.Module] = append(candidates[target.Module], target)
			}
			for name := range candidates {
				slices.SortFunc(candidates[name], func(a, b observation) int {
					if order := semver.Compare(a.Version, b.Version); order != 0 {
						return order
					}
					return strings.Compare(a.Version, b.Version)
				})
			}
		}
		break
	}
	var requirements map[coordinate]goRequirement
	if goFile != "" && len(result.Changes) != 0 {
		requirements, err = readGoRequirements(goFile, now)
		if err != nil {
			result.GoEvidenceError = err.Error()
		}
	}
	status := 0
	if len(result.Reasons) != 0 {
		status = 3
	}
	for i := range result.Changes {
		item := &result.Changes[i]
		evaluateGoRequirements(item, requirements, result.GoEvidenceError != "")
		evaluate(item, targets, candidates[item.Module], unavailable)
		switch item.Result {
		case "UNKNOWN":
			status = 3
		case "FAIL":
			if status == 0 {
				status = 4
			}
		}
	}
	current, err := g.capture()
	switch {
	case err != nil:
		result.Reasons = append(result.Reasons, "snapshot_revalidation_failed: "+err.Error())
		status = 1
	case !reflect.DeepEqual(snapshot, current):
		result.Reasons = append(result.Reasons, "snapshot_changed_during_review")
		status = 1
	}
	if status == 0 {
		result.Decision = "ALLOW"
	}
	return result, status, nil
}
