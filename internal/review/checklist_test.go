package review

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/evidence"
)

func TestChecklistLinks(t *testing.T) {
	findings := []evidence.Finding{{ID: "A"}, {ID: "B"}}
	age := int64(0)
	base := Change{
		Path: "go.mod", Module: "example.org/lib", After: "v1.1.0",
		VersionMetadata: VersionReview{VersionAge: &age},
		ReleaseNotes:    ReleaseNotesReview{Coverage: "listing_complete_target_found"},
		Retraction:      RetractionReview{Result: "NOT_RETRACTED"},
		AfterFindings:   findings,
	}
	root, service := base, base
	root.Introduced = findings
	root.GoRequirements = &GoRequirementReview{Change: "go_requirement_increased", Reason: "project_go_too_low", After: &evidence.GoRequirement{GoVersion: "1.27"}}
	root.Retraction.Result = "RETRACTED"
	service.Path = "service/go.mod"
	service.StillReported = findings
	service.Retraction = RetractionReview{Result: "UNKNOWN", PriorResult: "RETRACTED"}
	service.ReleaseNotes.Releases = []ReleaseNote{{BodyStatus: "release_body_missing"}}
	changes := []Change{root, service, base}
	items := reviewChecklist(changes)
	if len(items) != 6 || !reflect.DeepEqual(items, reviewChecklist(changes)) {
		t.Fatalf("unexpected checklist %+v", items)
	}
	var out bytes.Buffer
	if err := Print(&out, "text", Report{Changes: changes, Checklist: items, Decision: "BLOCK"}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		index       int
		kind, field string
	}{
		{0, "introduced", "introduced"}, {0, "go_requirement", "go_requirements"}, {0, "retraction", "retraction"},
		{1, "still_reported", "still_reported"}, {1, "retraction", "retraction"}, {1, "supporting_gaps", "release_notes"},
	} {
		item := items[i]
		if item.ChangeIndex != want.index || item.Kind != want.kind || !slices.Equal(item.Fields, []string{want.field}) ||
			!strings.Contains(out.String(), `"`+changes[want.index].Path+`" example.org/lib@v1.1.0 (`+want.field+") "+item.Message) {
			t.Fatalf("item %d = %+v", i, item)
		}
	}
	if !strings.Contains(items[4].Message, "earlier") {
		t.Fatal(items[4])
	}
}

func TestChecklistOmitted(t *testing.T) {
	changes := []Change{
		{Before: "v1.0.0"},
		{
			After:           "v1.1.0",
			GoRequirements:  &GoRequirementReview{Compatibility: "UNKNOWN", Reason: "unsupported_target"},
			VersionMetadata: VersionReview{Reason: "unsupported_target"},
			Retraction:      RetractionReview{Result: "UNKNOWN", Reason: "unsupported_target"},
			ReleaseNotes:    ReleaseNotesReview{Coverage: "unsupported_upgrade"},
		},
	}
	report := Report{Changes: changes, Checklist: reviewChecklist(changes)}
	for _, format := range []string{"json", "text"} {
		var out bytes.Buffer
		if err := Print(&out, format, report); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "checklist") || strings.Contains(out.String(), "Suggested checks") {
			t.Fatal(out.String())
		}
	}
}

func TestChecklistGoGuidance(t *testing.T) {
	age := int64(1)
	for _, tc := range []struct {
		reason                      string
		missingAge, local, upstream bool
	}{
		{"project_go_directive_missing", false, true, false},
		{"project_go_directive_invalid", false, true, false},
		{"project_go_directive_missing", true, true, true},
		{"target_go_directive_missing", false, false, true},
	} {
		c := Change{After: "v1.0.0", GoRequirements: &GoRequirementReview{Compatibility: "UNKNOWN", Reason: tc.reason},
			Retraction: RetractionReview{Result: "NOT_RETRACTED"}, ReleaseNotes: ReleaseNotesReview{Coverage: "unsupported_upgrade"}}
		fields := []string{"go_requirements"}
		if tc.missingAge {
			fields = append(fields, "version_metadata")
		} else {
			c.VersionMetadata.VersionAge = &age
		}
		items := reviewChecklist([]Change{c})
		if len(items) != 1 || items[0].Kind != "supporting_gaps" || !slices.Equal(items[0].Fields, fields) ||
			strings.Contains(items[0].Message, "staged go.mod") != tc.local || strings.Contains(items[0].Message, "upstream") != tc.upstream {
			t.Errorf("%+v: %+v", tc, items)
		}
	}
}
