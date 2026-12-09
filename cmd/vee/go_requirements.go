package main

import (
	"fmt"
	"go/version"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

type goRequirement struct {
	GoVersion  string    `json:"go_version,omitempty"`
	Source     string    `json:"source"`
	AcquiredAt time.Time `json:"acquired_at"`
	ModID      string    `json:"mod_id"`
}

type goRequirementReview struct {
	Before        *goRequirement `json:"before,omitempty"`
	After         *goRequirement `json:"after,omitempty"`
	Project       string         `json:"project,omitempty"`
	Change        string         `json:"change"`
	Compatibility string         `json:"compatibility"`
	Reason        string         `json:"reason"`
}

func readGoRequirements(file string, now time.Time) (map[coordinate]goRequirement, error) {
	var input struct {
		Schema  int `json:"schema"`
		Modules []struct {
			Module     string    `json:"module"`
			Version    string    `json:"version"`
			GoMod      string    `json:"go_mod"`
			Source     string    `json:"source"`
			AcquiredAt time.Time `json:"acquired_at"`
		} `json:"modules"`
	}
	data, err := readLocalEvidence(file)
	if err != nil {
		return nil, err
	}
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Schema != 1 || input.Modules == nil {
		return nil, fmt.Errorf("invalid Go evidence header")
	}
	requirements := make(map[coordinate]goRequirement, len(input.Modules))
	for _, record := range input.Modules {
		key := coordinate{record.Module, record.Version}
		_, duplicate := requirements[key]
		switch {
		case duplicate:
			return nil, fmt.Errorf("duplicate Go evidence for %q@%q", key.module, key.version)
		case !supported(key.module, key.version):
			return nil, fmt.Errorf("invalid module coordinate in Go evidence for %q@%q", key.module, key.version)
		case strings.TrimSpace(record.Source) == "":
			return nil, fmt.Errorf("missing source in Go evidence for %q@%q", key.module, key.version)
		case record.AcquiredAt.IsZero():
			return nil, fmt.Errorf("acquired_at is required in Go evidence for %q@%q", key.module, key.version)
		case record.AcquiredAt.After(now):
			return nil, fmt.Errorf("acquired_at is in the future for Go evidence at %q@%q", key.module, key.version)
		}
		manifest, err := modfile.ParseLax(key.module+"@"+key.version, []byte(record.GoMod), nil)
		if err != nil {
			return nil, err
		}
		if manifest.Module == nil || manifest.Module.Mod.Path != key.module {
			return nil, fmt.Errorf("Go evidence module directive does not match %q@%q", key.module, key.version)
		}
		observation := goRequirement{
			Source: record.Source, AcquiredAt: record.AcquiredAt, ModID: evidenceID([]byte(record.GoMod)),
		}
		if manifest.Go != nil {
			// ParseLax can rewrite legacy Go versions. Check the original directive.
			line := manifest.Go.Syntax
			rawVersion := strings.TrimSpace(strings.TrimPrefix(record.GoMod[line.Start.Byte:line.End.Byte], "go"))
			if rawVersion != manifest.Go.Version || !version.IsValid("go"+rawVersion) {
				return nil, fmt.Errorf("invalid Go version in evidence for %q@%q", key.module, key.version)
			}
			observation.GoVersion = manifest.Go.Version
		}
		requirements[key] = observation
	}
	return requirements, nil
}

func evaluateGoRequirements(item *change, requirements map[coordinate]goRequirement, invalidEvidence bool) {
	check := item.GoRequirements
	check.Change = "go_requirement_change_unknown"
	check.Compatibility = "UNKNOWN"
	if check.Reason == "unsupported_target" {
		return
	}
	before, hasBefore := requirements[coordinate{item.Module, item.Before}]
	after, hasAfter := requirements[coordinate{item.Module, item.After}]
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

func endpointGoVersion(requirement *goRequirement, dependencyVersion string) string {
	switch {
	case dependencyVersion == "":
		return "Not applicable"
	case requirement == nil || requirement.GoVersion == "":
		return "Unknown"
	default:
		return requirement.GoVersion
	}
}
