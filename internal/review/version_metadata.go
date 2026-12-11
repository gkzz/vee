package review

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type VersionReview struct {
	Change     string `json:"change"`
	Direction  string `json:"direction,omitempty"`
	TargetKind string `json:"target_kind,omitempty"`
	TargetV0   bool   `json:"target_v0,omitempty"`
	Transition string `json:"transition,omitempty"`
	*evidence.VersionObservation
	VersionAge *int64 `json:"version_age,omitempty"`
	Reason     string `json:"reason"`
}

func loadVersionMetadata(result *Report, file string, now time.Time) map[evidence.Coordinate]evidence.VersionObservation {
	if file == "" || len(result.Changes) == 0 {
		return nil
	}
	observations, err := evidence.ReadVersionMetadata(file, now)
	if err != nil {
		result.VersionEvidenceError = err.Error()
	}
	return observations
}

func evaluateVersionMetadata(item *Change, observations map[evidence.Coordinate]evidence.VersionObservation, now time.Time, invalidEvidence bool) {
	check := &item.VersionMetadata
	if check.Reason == "unsupported_target" {
		return
	}
	classifyVersionChange(check, item.Before, item.After)
	observation, found := observations[evidence.Coordinate{Module: item.Module, Version: item.After}]
	switch {
	case item.After == "":
		check.Reason = "requirement_removed"
	case invalidEvidence:
		check.Reason = "version_evidence_unavailable"
	case !found:
		check.Reason = "target_version_evidence_missing"
	default:
		check.VersionObservation = &observation
		check.Reason = observation.CreationIssue()
		if check.Reason == "" {
			check.Reason = "version_created_at_observed"
			age := wholeDays(*observation.VersionCreatedAt, now)
			check.VersionAge = &age
		}
	}
}

func classifyVersionChange(check *VersionReview, before, after string) {
	if after == "" {
		check.Change = "removed"
		return
	}
	check.TargetKind = versionKind(after)
	check.TargetV0 = semver.Major(after) == "v0"
	if before == "" {
		check.Change = "added"
		return
	}

	switch semver.Compare(before, after) {
	case -1:
		check.Direction = "upgrade"
	case 1:
		check.Direction = "downgrade"
	default:
		check.Change, check.Direction = "unchanged", "equal"
		return
	}
	switch {
	case semver.Major(before) != semver.Major(after):
		check.Change = "major"
	case semver.MajorMinor(before) != semver.MajorMinor(after):
		check.Change = "minor"
	case versionCore(before) != versionCore(after):
		check.Change = "patch"
	default:
		check.Change = "pre-release"
		beforeKind := versionKind(before)
		switch {
		case beforeKind == "pseudo-version" || check.TargetKind == "pseudo-version":
			check.Change = "pseudo-version"
		case beforeKind == "pre-release" && check.TargetKind == "release":
			check.Transition = "pre-release_to_release"
		case beforeKind == "release" && check.TargetKind == "pre-release":
			check.Transition = "release_to_pre-release"
		}
	}
}

func versionCore(version string) string {
	return strings.TrimSuffix(semver.Canonical(version), semver.Prerelease(version))
}

func versionKind(version string) string {
	switch {
	case module.IsPseudoVersion(version):
		return "pseudo-version"
	case semver.Prerelease(version) != "":
		return "pre-release"
	default:
		return "release"
	}
}

func wholeDays(created, evaluated time.Time) int64 {
	// Unix seconds cover the entire RFC 3339 range without duration saturation.
	seconds := evaluated.Unix() - created.Unix()
	if evaluated.Nanosecond() < created.Nanosecond() {
		seconds--
	}
	return seconds / 86400
}

func printVersionMetadata(text io.Writer, check VersionReview) {
	fmt.Fprintf(text, "  Version metadata (advisory): %s", check.Change)
	if check.Direction == "upgrade" || check.Direction == "downgrade" {
		fmt.Fprintf(text, " %s", check.Direction)
	}
	if check.Transition != "" {
		fmt.Fprintf(text, " (%s)", strings.ReplaceAll(check.Transition, "_", " "))
	}
	fmt.Fprintln(text)
	if check.TargetKind != "" {
		fmt.Fprintf(text, "  Target version kind: %s", check.TargetKind)
		if check.TargetV0 {
			fmt.Fprint(text, " (v0)")
		}
		fmt.Fprintln(text)
	}
	if observation := check.VersionObservation; observation != nil {
		fmt.Fprintf(text, "  Version evidence from %q, acquired %s\n", observation.Source, observation.AcquiredAt.Format(time.RFC3339Nano))
		if observation.VersionCreatedAt != nil {
			fmt.Fprintf(text, "  Version created at: %s\n", observation.VersionCreatedAt.Format(time.RFC3339Nano))
		}
	}
	switch {
	case check.VersionAge != nil:
		unit := "days"
		if *check.VersionAge == 1 {
			unit = "day"
		}
		fmt.Fprintf(text, "  Version age: %d %s\n", *check.VersionAge, unit)
	case check.Reason != "requirement_removed":
		fmt.Fprintf(text, "  Version age unavailable (%s)\n", check.Reason)
	}
}
