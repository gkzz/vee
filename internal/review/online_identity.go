package review

import (
	"strings"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/osv"
)

// compareOSV reconciles IDs from complete OSV lookups. The caller must establish
// target correspondence and lookup completion before using these comparison results.
func compareOSV(before, after []evidence.Finding, details func(string) (osv.Advisory, error)) (
	introducedFindings, resolvedFindings, stillFindings []evidence.Finding, reason string,
) {
	beforeIDs := findingIDs(before)
	afterIDs := findingIDs(after)
	if len(before) == 0 {
		return uniqueFindings(after), nil, nil, ""
	}
	if len(after) == 0 {
		return nil, uniqueFindings(before), nil, ""
	}
	if equalIDSets(beforeIDs, afterIDs) {
		return nil, nil, uniqueFindings(after), ""
	}
	if details == nil {
		return nil, nil, nil, "advisory_identity_unavailable"
	}

	records := make(map[string]osv.Advisory, len(beforeIDs)+len(afterIDs))
	differentialIDs := orderedIDs(before, after, differenceIDs(beforeIDs, afterIDs))
	if reason := loadDetails(differentialIDs, details, records); reason != "" {
		return nil, nil, nil, reason
	}
	introducedFindings, resolvedFindings, stillFindings, reason = compareWithDetails(before, after, records)
	if reason != "" {
		return nil, nil, nil, reason
	}
	if len(introducedFindings) == 0 && len(resolvedFindings) == 0 {
		return introducedFindings, resolvedFindings, stillFindings, ""
	}

	shared := orderedIDs(before, after, commonIDs(beforeIDs, afterIDs))
	lookupFailed := false
	for _, id := range shared {
		if reason := loadDetails([]string{id}, details, records); reason != "" {
			if reason == "advisory_identity_conflict" {
				return nil, nil, nil, reason
			}
			lookupFailed = true
			continue
		}
		introducedFindings, resolvedFindings, stillFindings, reason = compareWithDetails(before, after, records)
		if reason != "" {
			return nil, nil, nil, reason
		}
		if len(introducedFindings) == 0 && len(resolvedFindings) == 0 {
			return introducedFindings, resolvedFindings, stillFindings, ""
		}
	}
	if lookupFailed {
		return nil, nil, nil, "advisory_identity_unavailable"
	}
	return introducedFindings, resolvedFindings, stillFindings, ""
}

func loadDetails(ids []string, details func(string) (osv.Advisory, error), records map[string]osv.Advisory) string {
	for _, id := range ids {
		record, err := details(id)
		if err != nil {
			return "advisory_identity_unavailable"
		}
		if record.ID != id {
			return "advisory_identity_conflict"
		}
		for _, alias := range record.Aliases {
			if strings.TrimSpace(alias) == "" {
				return "advisory_identity_conflict"
			}
		}
		records[id] = record
	}
	return ""
}

func compareWithDetails(before, after []evidence.Finding, records map[string]osv.Advisory) (
	introducedFindings, resolvedFindings, stillFindings []evidence.Finding, reason string,
) {
	beforeRecords := findingsWithDetails(before, records)
	afterRecords := findingsWithDetails(after, records)
	root := advisoryRoots(beforeRecords, afterRecords)
	if advisoryIdentityConflict(root, beforeRecords, afterRecords) {
		return nil, nil, nil, "advisory_identity_conflict"
	}
	return introduced(root, beforeRecords, afterRecords),
		introduced(root, afterRecords, beforeRecords),
		sharedFindings(root, beforeRecords, afterRecords), ""
}

func differenceIDs(before, after map[string]struct{}) map[string]struct{} {
	result := make(map[string]struct{})
	for id := range before {
		if _, shared := after[id]; !shared {
			result[id] = struct{}{}
		}
	}
	for id := range after {
		if _, shared := before[id]; !shared {
			result[id] = struct{}{}
		}
	}
	return result
}

func commonIDs(before, after map[string]struct{}) map[string]struct{} {
	result := make(map[string]struct{})
	for id := range before {
		if _, shared := after[id]; shared {
			result[id] = struct{}{}
		}
	}
	return result
}

func orderedIDs(before, after []evidence.Finding, selected map[string]struct{}) []string {
	ordered := make([]string, 0, len(selected))
	add := func(findings []evidence.Finding) {
		for _, finding := range findings {
			if _, found := selected[finding.ID]; !found {
				continue
			}
			ordered = append(ordered, finding.ID)
			delete(selected, finding.ID)
		}
	}
	add(before)
	add(after)
	return ordered
}

func findingIDs(findings []evidence.Finding) map[string]struct{} {
	ids := make(map[string]struct{}, len(findings))
	for _, finding := range findings {
		ids[finding.ID] = struct{}{}
	}
	return ids
}

func equalIDSets(before, after map[string]struct{}) bool {
	if len(before) != len(after) {
		return false
	}
	for id := range before {
		if _, found := after[id]; !found {
			return false
		}
	}
	return true
}

func findingsWithDetails(findings []evidence.Finding, records map[string]osv.Advisory) []evidence.Finding {
	result := make([]evidence.Finding, len(findings))
	for i, finding := range findings {
		result[i] = finding
		if record, found := records[finding.ID]; found {
			result[i].Aliases = append([]string(nil), record.Aliases...)
		}
	}
	return result
}

func uniqueFindings(findings []evidence.Finding) []evidence.Finding {
	seen := make(map[string]struct{}, len(findings))
	result := make([]evidence.Finding, 0, len(findings))
	for _, finding := range findings {
		if _, found := seen[finding.ID]; found {
			continue
		}
		seen[finding.ID] = struct{}{}
		result = append(result, finding)
	}
	return result
}

func sharedFindings(root func(string) string, before, after []evidence.Finding) []evidence.Finding {
	beforeIDs := make(map[string]struct{}, len(before))
	for _, finding := range before {
		beforeIDs[root(finding.ID)] = struct{}{}
	}
	seen := make(map[string]struct{}, len(after))
	result := make([]evidence.Finding, 0)
	for _, finding := range after {
		identity := root(finding.ID)
		if _, shared := beforeIDs[identity]; !shared {
			continue
		}
		if _, found := seen[identity]; found {
			continue
		}
		seen[identity] = struct{}{}
		result = append(result, finding)
	}
	return result
}
