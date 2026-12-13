package review

import (
	"fmt"
	"strings"
)

// ChecklistItem links a suggested verification to fields on one reported change.
type ChecklistItem struct {
	ChangeIndex int      `json:"change_index"`
	Kind        string   `json:"kind"`
	Message     string   `json:"message"`
	Fields      []string `json:"fields"`
}

func reviewChecklist(changes []Change) []ChecklistItem {
	var items []ChecklistItem
	for i := range changes {
		c := &changes[i]
		if c.After == "" {
			continue
		}
		add := func(kind, message string, fields ...string) {
			items = append(items, ChecklistItem{ChangeIndex: i, Kind: kind, Message: message, Fields: fields})
		}
		if len(c.Introduced) > 0 {
			add("introduced", "Check whether the newly reported advisories apply to your use of this module.", "introduced")
		}
		if len(c.StillReported) > 0 {
			add("still_reported", "Verify that mitigations cover the advisories still reported for this version.", "still_reported")
		}
		var gaps []string
		projectGap := false
		if g := c.GoRequirements; g != nil {
			if g.Change == "go_requirement_increased" || g.Reason == "project_go_too_low" {
				add("go_requirement", "Check that the project and CI toolchains support the target Go requirement.", "go_requirements")
			}
			if g.Compatibility == "UNKNOWN" && g.Reason != "unsupported_target" {
				projectGap = g.Reason == "project_go_directive_missing" || g.Reason == "project_go_directive_invalid"
				gaps = append(gaps, "go_requirements")
			}
		}
		switch r := c.Retraction; {
		case r.Result == "RETRACTED":
			add("retraction", "Review the retraction rationale and consider another version.", "retraction")
		case r.PriorResult == "RETRACTED":
			add("retraction", "Confirm whether the earlier retraction still applies.", "retraction")
		case r.Result == "UNKNOWN" && r.Reason != "unsupported_target":
			gaps = append(gaps, "retraction")
		}
		if v := c.VersionMetadata; v.VersionAge == nil && v.Reason != "unsupported_target" {
			gaps = append(gaps, "version_metadata")
		}
		if releaseGap(c.ReleaseNotes) {
			gaps = append(gaps, "release_notes")
		}
		if len(gaps) > 0 {
			message := "Verify the missing or incomplete information against upstream sources."
			if projectGap {
				message = "Check the go directive in the project's staged go.mod."
				if len(gaps) > 1 {
					message += " Verify the other missing information against upstream sources."
				}
			}
			add("supporting_gaps", message, gaps...)
		}
	}
	return items
}

func releaseGap(notes ReleaseNotesReview) bool {
	switch notes.Coverage {
	case "unsupported_upgrade":
		return false
	case "listing_complete_target_found":
		for _, r := range notes.Releases {
			if r.BodyStatus == "release_body_missing" {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func printChecklist(text *strings.Builder, report Report) {
	if len(report.Checklist) == 0 {
		return
	}
	fmt.Fprintln(text, "Suggested checks")
	for _, item := range report.Checklist {
		c := report.Changes[item.ChangeIndex]
		fmt.Fprintf(text, "  [ ] %q %s@%s (%s) %s\n", c.Path, c.Module, c.After, strings.Join(item.Fields, ", "), item.Message)
	}
}
