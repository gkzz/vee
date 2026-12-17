package review

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/evidence"
)

func TestCompareOSVUsesAliasesForChangedIDs(t *testing.T) {
	before := []evidence.Finding{{ID: "GO-2026-0001"}, {ID: "GO-2026-0002"}, {ID: "GO-2026-0003"}}
	after := []evidence.Finding{{ID: "GO-2026-0002"}, {ID: "GHSA-new"}, {ID: "GO-2026-0004"}}
	records := map[string]osv.Advisory{
		"GO-2026-0001": {ID: "GO-2026-0001", Aliases: []string{"CVE-2026-1001"}},
		"GO-2026-0002": {ID: "GO-2026-0002"},
		"GHSA-new":     {ID: "GHSA-new", Aliases: []string{"CVE-2026-1001"}},
		"GO-2026-0003": {ID: "GO-2026-0003"},
		"GO-2026-0004": {ID: "GO-2026-0004", Aliases: []string{"CVE-2026-1004"}},
	}
	calls := make(map[string]int)
	introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
		calls[id]++
		record, ok := records[id]
		if !ok {
			t.Fatalf("unexpected detail lookup for %q", id)
		}
		return record, nil
	})
	if reason != "" {
		t.Fatalf("reason = %q", reason)
	}
	if !reflect.DeepEqual(idsOf(introduced), []string{"GO-2026-0004"}) ||
		!reflect.DeepEqual(idsOf(resolved), []string{"GO-2026-0003"}) ||
		!reflect.DeepEqual(idsOf(still), []string{"GO-2026-0002", "GHSA-new"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v", idsOf(introduced), idsOf(resolved), idsOf(still))
	}
	if len(calls) != 5 || calls["GO-2026-0002"] != 1 {
		t.Fatalf("detail calls = %v", calls)
	}
}

func TestCompareOSVDoesNotFetchDetailsWhenIdentitySetsMatch(t *testing.T) {
	before := []evidence.Finding{{ID: "OSV-A"}, {ID: "OSV-A"}, {ID: "OSV-B"}}
	after := []evidence.Finding{{ID: "OSV-B"}, {ID: "OSV-A"}, {ID: "OSV-A"}}
	introduced, resolved, still, reason := compareOSV(before, after, func(string) (osv.Advisory, error) {
		t.Fatal("matching identity sets must not fetch details")
		return osv.Advisory{}, nil
	})
	if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), []string{"OSV-B", "OSV-A"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
	}
}

func TestCompareOSVDoesNotFetchDetailsForEmptySide(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		before, after                []evidence.Finding
		wantIntroduced, wantResolved []string
	}{
		{name: "addition", after: []evidence.Finding{{ID: "OSV-A"}, {ID: "OSV-A"}}, wantIntroduced: []string{"OSV-A"}},
		{name: "removal", before: []evidence.Finding{{ID: "OSV-A"}}, wantResolved: []string{"OSV-A"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			introduced, resolved, still, reason := compareOSV(tc.before, tc.after, func(string) (osv.Advisory, error) {
				t.Fatal("an empty side makes alias lookup unnecessary")
				return osv.Advisory{}, nil
			})
			if reason != "" || !slices.Equal(idsOf(introduced), tc.wantIntroduced) ||
				!slices.Equal(idsOf(resolved), tc.wantResolved) || len(still) != 0 {
				t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
			}
		})
	}
}

func TestCompareOSVReturnsUnknownWithoutPartialComparison(t *testing.T) {
	tests := []struct {
		name       string
		record     osv.Advisory
		err        error
		wantReason string
	}{
		{name: "lookup failure", err: errors.New("offline"), wantReason: "advisory_identity_unavailable"},
		{name: "mismatched ID", record: osv.Advisory{ID: "OSV-other"}, wantReason: "advisory_identity_conflict"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := []evidence.Finding{{ID: "GO-2026-0001"}, {ID: "OSV-shared"}}
			after := []evidence.Finding{{ID: "GO-2026-0002"}, {ID: "OSV-shared"}}
			introduced, resolved, still, reason := compareOSV(before, after, func(string) (osv.Advisory, error) {
				return tc.record, tc.err
			})
			if reason != tc.wantReason || len(introduced) != 0 || len(resolved) != 0 || len(still) != 0 {
				t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
			}
		})
	}
	t.Run("conflicting namespace", func(t *testing.T) {
		before := []evidence.Finding{{ID: "GO-2026-0001"}, {ID: "OSV-shared"}}
		after := []evidence.Finding{{ID: "GO-2026-0002"}, {ID: "OSV-shared"}}
		introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
			return osv.Advisory{ID: id, Aliases: []string{"CVE-2026-1001", "GO-2026-0003"}}, nil
		})
		if reason != "advisory_identity_conflict" || len(introduced) != 0 || len(resolved) != 0 || len(still) != 0 {
			t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
		}
	})
}

func TestCompareOSVPreservesOriginalIDsForAliases(t *testing.T) {
	before := []evidence.Finding{{ID: "GO-2026-0001"}}
	after := []evidence.Finding{{ID: "GHSA-1111-2222-3333"}}
	introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
		switch id {
		case "GO-2026-0001":
			return osv.Advisory{ID: id, Aliases: []string{"CVE-2026-1001"}}, nil
		case "GHSA-1111-2222-3333":
			return osv.Advisory{ID: id, Aliases: []string{"CVE-2026-1001"}}, nil
		default:
			t.Fatalf("unexpected detail ID %q", id)
			return osv.Advisory{}, nil
		}
	})
	if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), []string{"GHSA-1111-2222-3333"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
	}
}

func TestCompareOSVFindsOneSidedAliasFromSharedIDDetail(t *testing.T) {
	before := []evidence.Finding{{ID: "OSV-A"}}
	after := []evidence.Finding{{ID: "OSV-A"}, {ID: "OSV-B"}}
	var calls []string
	introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
		calls = append(calls, id)
		switch id {
		case "OSV-A":
			return osv.Advisory{ID: id, Aliases: []string{"OSV-B"}}, nil
		case "OSV-B":
			return osv.Advisory{ID: id}, nil
		default:
			t.Fatalf("unexpected detail ID %q", id)
			return osv.Advisory{}, nil
		}
	})
	if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), []string{"OSV-A"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
	}
	if !reflect.DeepEqual(calls, []string{"OSV-B", "OSV-A"}) {
		t.Fatalf("detail lookup order = %v", calls)
	}
}

func TestCompareOSVUsesDifferentialAliasesBeforeSharedDetails(t *testing.T) {
	before := []evidence.Finding{{ID: "GO-A"}, {ID: "GO-B"}}
	after := []evidence.Finding{{ID: "GO-A"}, {ID: "GHSA-C"}}
	var calls []string
	introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
		calls = append(calls, id)
		switch id {
		case "GO-B":
			return osv.Advisory{ID: id, Aliases: []string{"CVE-2026-1001"}}, nil
		case "GHSA-C":
			return osv.Advisory{ID: id, Aliases: []string{"CVE-2026-1001"}}, nil
		case "GO-A":
			return osv.Advisory{}, errors.New("HTTP 404")
		default:
			t.Fatalf("unexpected detail ID %q", id)
			return osv.Advisory{}, nil
		}
	})
	if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), []string{"GO-A", "GHSA-C"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
	}
	if !reflect.DeepEqual(calls, []string{"GHSA-C", "GO-B"}) {
		t.Fatalf("detail lookup order = %v", calls)
	}
}

func TestCompareOSVCanResolveRemainingDifferenceAfterSharedDetailFailure(t *testing.T) {
	before := []evidence.Finding{{ID: "GO-A"}, {ID: "OSV-X"}, {ID: "GO-B"}}
	after := []evidence.Finding{{ID: "GO-A"}, {ID: "OSV-X"}, {ID: "GHSA-C"}}
	var calls []string
	introduced, resolved, still, reason := compareOSV(before, after, func(id string) (osv.Advisory, error) {
		calls = append(calls, id)
		switch id {
		case "GO-B":
			return osv.Advisory{ID: id}, nil
		case "GHSA-C":
			return osv.Advisory{ID: id}, nil
		case "GO-A":
			return osv.Advisory{}, errors.New("HTTP 404")
		case "OSV-X":
			return osv.Advisory{ID: id, Aliases: []string{"GO-B", "GHSA-C"}}, nil
		default:
			t.Fatalf("unexpected detail ID %q", id)
			return osv.Advisory{}, nil
		}
	})
	if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), []string{"GO-A", "OSV-X"}) {
		t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
	}
	if !reflect.DeepEqual(calls, []string{"GHSA-C", "GO-B", "GO-A", "OSV-X"}) {
		t.Fatalf("detail lookup order = %v", calls)
	}
}

func TestCompareOSVIgnoresUnrelatedSharedIdentityConflictRegardlessOfOrder(t *testing.T) {
	tests := []struct {
		name          string
		before, after []evidence.Finding
		wantStill     []string
	}{
		{
			name:      "A before X",
			before:    []evidence.Finding{{ID: "GO-A"}, {ID: "OSV-X"}, {ID: "OSV-B"}},
			after:     []evidence.Finding{{ID: "GO-A"}, {ID: "OSV-X"}, {ID: "OSV-C"}},
			wantStill: []string{"GO-A", "OSV-X"},
		},
		{
			name:      "X before A",
			before:    []evidence.Finding{{ID: "OSV-B"}, {ID: "OSV-X"}, {ID: "GO-A"}},
			after:     []evidence.Finding{{ID: "OSV-C"}, {ID: "OSV-X"}, {ID: "GO-A"}},
			wantStill: []string{"OSV-C", "GO-A"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			introduced, resolved, still, reason := compareOSV(tc.before, tc.after, func(id string) (osv.Advisory, error) {
				calls = append(calls, id)
				switch id {
				case "GO-A":
					return osv.Advisory{ID: id, Aliases: []string{"GO-Z"}}, nil
				case "OSV-X":
					return osv.Advisory{ID: id, Aliases: []string{"OSV-B", "OSV-C"}}, nil
				case "OSV-B", "OSV-C":
					return osv.Advisory{ID: id}, nil
				default:
					t.Fatalf("unexpected detail ID %q", id)
					return osv.Advisory{}, nil
				}
			})
			if reason != "" || len(introduced) != 0 || len(resolved) != 0 || !reflect.DeepEqual(idsOf(still), tc.wantStill) {
				t.Fatalf("introduced=%v resolved=%v still=%v reason=%q", idsOf(introduced), idsOf(resolved), idsOf(still), reason)
			}
			if !reflect.DeepEqual(calls, []string{"OSV-B", "OSV-C", "GO-A", "OSV-X"}) {
				t.Fatalf("detail lookup order = %v", calls)
			}
		})
	}
}

func idsOf(findings []evidence.Finding) []string {
	ids := make([]string, len(findings))
	for i, finding := range findings {
		ids[i] = finding.ID
	}
	return ids
}
