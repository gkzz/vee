package review

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/gkzz/vee/internal/evidence"
	"golang.org/x/mod/semver"
)

const maxRetractionAge = 24 * time.Hour

type RetractionReview struct {
	Result      string `json:"result"`
	Reason      string `json:"reason"`
	PriorResult string `json:"prior_result,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
	*evidence.RetractionProvenance
}

func loadRetractions(result *Report, file string, now time.Time) map[string]evidence.RetractionObservation {
	if file == "" || len(result.Changes) == 0 {
		return nil
	}
	observations, err := evidence.ReadRetractions(file, now)
	if err != nil {
		result.RetractionEvidenceError = err.Error()
	}
	return observations
}

func evaluateRetraction(item *Change, observations map[string]evidence.RetractionObservation, now time.Time, invalidEvidence bool) {
	check := &item.Retraction
	check.Result = "UNKNOWN"
	observation, found := observations[item.Module]
	switch {
	case item.After == "":
		check.Result, check.Reason = "NOT APPLICABLE", "requirement_removed"
	case check.Reason == "unsupported_target" || strings.HasSuffix(item.After, "+incompatible"):
		check.Reason = "unsupported_target"
	case invalidEvidence:
		check.Reason = "retraction_evidence_unavailable"
	case !found:
		check.Reason = "retraction_evidence_missing"
	default:
		check.RetractionProvenance = &observation.RetractionProvenance
		check.Result = "NOT_RETRACTED"
		check.Reason = "retraction_evidence_observed"
		for _, directive := range observation.Directives {
			if semver.Compare(item.After, directive.Low) >= 0 && semver.Compare(item.After, directive.High) <= 0 {
				check.Result = "RETRACTED"
				check.Rationale = safeRetractionRationale(directive.Rationale)
				if check.Rationale != "" {
					break
				}
			}
		}
		if now.Sub(observation.ObservedAt) > maxRetractionAge {
			if check.Result == "RETRACTED" {
				check.PriorResult = check.Result
			}
			check.Result, check.Reason = "UNKNOWN", "retraction_evidence_stale"
		}
	}
}

// Keep comments on one line and remove non-printing characters before reporting.
func safeRetractionRationale(raw string) string {
	const limit = 256
	var rationale strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case unicode.IsSpace(r):
			r = ' '
		case !unicode.IsPrint(r):
			continue
		}
		if count == limit {
			rationale.WriteRune('…')
			break
		}
		rationale.WriteRune(r)
		count++
	}
	return strings.TrimSpace(rationale.String())
}

func printRetraction(text io.Writer, check RetractionReview) {
	fmt.Fprintf(text, "  [%s] Retraction (advisory) (%s)\n", check.Result, check.Reason)
	if observation := check.RetractionProvenance; observation != nil {
		fmt.Fprintf(text, "  Retraction source version %s, observed %s, acquired %s\n",
			observation.SourceVersion, observation.ObservedAt.Format(time.RFC3339Nano), observation.AcquiredAt.Format(time.RFC3339Nano))
		fmt.Fprintf(text, "  Retraction evidence from %q and %q\n", observation.ListSource, observation.Source)
	}
	if check.PriorResult != "" {
		fmt.Fprintf(text, "  Prior retraction observation: %s\n", check.PriorResult)
	}
	if check.Rationale != "" {
		fmt.Fprintf(text, "  Retraction rationale: %s\n", check.Rationale)
	}
	if check.Result == "RETRACTED" {
		fmt.Fprintln(text, "  REVIEW REQUIRED: The target version was retracted by its maintainer as of the observation.")
	}
}
