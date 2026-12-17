package review

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/module"
)

const osvCollectionTimeout = 30 * time.Second

type OSVClient interface {
	QueryBatch(context.Context, []osv.Target) osv.Batch
	GetAdvisory(context.Context, string) (osv.Advisory, error)
}

type OnlineOptions struct {
	Client          OSVClient
	Allowed         map[osv.Target]struct{}
	PrivatePatterns string
}

// OSVReview describes the initial batch and the identity records collected
// during comparison. Report.Head and Report.Index identify the staged snapshot.
type OSVReview struct {
	Endpoint         string                `json:"endpoint"`
	APIVersion       string                `json:"api_version"`
	ServerBuild      string                `json:"server_build"`
	DatabaseRevision string                `json:"database_revision"`
	StartedAt        time.Time             `json:"started_at,omitzero"`
	FinishedAt       time.Time             `json:"finished_at,omitzero"`
	Targets          []osv.Target          `json:"targets"`
	IdentityEvidence []OSVIdentityEvidence `json:"identity_evidence,omitempty"`
}

type OSVIdentityEvidence struct {
	ID         string    `json:"id"`
	Aliases    []string  `json:"aliases"`
	ObservedAt time.Time `json:"observed_at"`
}

// OSVDetailFailure identifies a failed lookup independently of the comparison outcome.
type OSVDetailFailure struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type OSVCoverage struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Query  *int   `json:"query,omitempty"`
	Pages  int    `json:"pages"`
}

type osvDestination struct {
	coverage *OSVCoverage
	findings *[]evidence.Finding
}

// RunOnline evaluates a single staged snapshot using invocation-approved OSV
// targets. Supporting evidence is still read locally.
func RunOnline(ctx context.Context, options OnlineOptions, goEvidenceFile, versionEvidenceFile, retractionEvidenceFile, releaseEvidenceFile string, now time.Time) (Report, int, error) {
	result, status, err := run(ctx, goEvidenceFile, versionEvidenceFile, retractionEvidenceFile, releaseEvidenceFile, now, func(result *Report) {
		evaluateOnlineOSV(ctx, result, options)
	})
	if err == nil && result.Decision == "BLOCK" {
		result.Recovery = onlineRecovery(result)
	}
	return result, status, err
}

func evaluateOnlineOSV(ctx context.Context, result *Report, options OnlineOptions) {
	result.OnlineOSV = &OSVReview{
		Endpoint: osv.BatchEndpoint, APIVersion: osv.APIVersion,
		ServerBuild: "unknown", DatabaseRevision: "unknown", Targets: []osv.Target{},
	}
	source := result.OnlineOSV
	positions := make(map[osv.Target]int)
	var destinations []osvDestination
	for i := range result.Changes {
		item := &result.Changes[i]
		item.Scanner = "osv"
		item.BeforeOSV = &OSVCoverage{}
		item.AfterOSV = &OSVCoverage{}
		for _, side := range []struct {
			version string
			osvDestination
		}{
			{item.Before, osvDestination{item.BeforeOSV, &item.BeforeFindings}},
			{item.After, osvDestination{item.AfterOSV, &item.AfterFindings}},
		} {
			target := osv.Target{Module: item.Module, Version: side.version}
			status, reason := authorizeOSVSide(item, target, options)
			side.coverage.Status, side.coverage.Reason = status, reason
			if status != "" {
				continue
			}
			position, found := positions[target]
			if !found {
				position = len(source.Targets)
				positions[target] = position
				source.Targets = append(source.Targets, target)
			}
			side.coverage.Query = &position
			destinations = append(destinations, side.osvDestination)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, osvCollectionTimeout)
	defer cancel()
	if len(source.Targets) > 0 {
		batch := options.Client.QueryBatch(ctx, source.Targets)
		source.StartedAt, source.FinishedAt = batch.StartedAt, batch.FinishedAt
		recordOSVLookups(source.Targets, destinations, batch.Lookups)
	}
	// Reuse each identity response within this review so the same ID has a
	// consistent observation even when it occurs in multiple declarations.
	type detailResult struct {
		advisory osv.Advisory
		err      error
	}
	details := make(map[string]detailResult)
	getAdvisory := func(id string) (osv.Advisory, error) {
		if observed, found := details[id]; found {
			return observed.advisory, observed.err
		}
		if err := ctx.Err(); err != nil {
			return osv.Advisory{}, err
		}
		advisory, err := options.Client.GetAdvisory(ctx, id)
		details[id] = detailResult{advisory, err}
		if err == nil && advisory.ID == id {
			source.IdentityEvidence = append(source.IdentityEvidence, OSVIdentityEvidence{
				ID: id, Aliases: append([]string{}, advisory.Aliases...), ObservedAt: time.Now().UTC(),
			})
		}
		return advisory, err
	}
	for i := range result.Changes {
		item := &result.Changes[i]
		evaluateOSVComparison(item, func(id string) (osv.Advisory, error) {
			advisory, err := getAdvisory(id)
			if err != nil {
				item.OSVDetailFailures = append(item.OSVDetailFailures, OSVDetailFailure{ID: id, Reason: osvFailureReason(err)})
			} else if advisory.ID == id {
				item.OSVIdentityIDs = append(item.OSVIdentityIDs, id)
			}
			return advisory, err
		})
	}
}

func authorizeOSVSide(item *Change, target osv.Target, options OnlineOptions) (status, reason string) {
	switch {
	case item.unsupportedContext:
		return "NotChecked", "unsupported_target"
	case target.Version == "" && item.observeAmbiguous:
		return "NotChecked", staged.AmbiguousCorrespondence
	case target.Version == "":
		return "Absent", ""
	case !evidence.Supported(target.Module, target.Version):
		return "NotChecked", "unsupported_target"
	case module.MatchPrefixPatterns(options.PrivatePatterns, target.Module):
		return "NotChecked", "private_module"
	}
	if _, allowed := options.Allowed[target]; !allowed {
		return "NotChecked", "target_not_authorized"
	}
	return "", ""
}

func recordOSVLookups(queries []osv.Target, destinations []osvDestination, lookups []osv.Lookup) {
	if len(lookups) != len(queries) {
		lookups = nil
	} else {
		for i, lookup := range lookups {
			if lookup.Target != queries[i] {
				lookups = nil
				break
			}
		}
	}
	for _, dst := range destinations {
		dst.coverage.Status = "Incomplete"
		if lookups == nil {
			dst.coverage.Reason = "osv_invalid_response"
			continue
		}
		lookup := lookups[*dst.coverage.Query]
		dst.coverage.Pages = lookup.Pages
		for _, id := range lookup.IDs {
			*dst.findings = append(*dst.findings, evidence.Finding{ID: id})
		}
		if lookup.Complete && lookup.Err == nil {
			dst.coverage.Status = "Complete"
		} else {
			dst.coverage.Reason = osvFailureReason(lookup.Err)
		}
	}
}

func evaluateOSVComparison(item *Change, details func(string) (osv.Advisory, error)) {
	if item.Result != "" {
		return
	}
	if item.observeAmbiguous {
		item.Result, item.Reason = "UNKNOWN", staged.AmbiguousCorrespondence
		return
	}
	for _, side := range []*OSVCoverage{item.BeforeOSV, item.AfterOSV} {
		if side.Status != "Complete" && side.Status != "Absent" {
			item.Result, item.Reason = "UNKNOWN", "osv_observation_incomplete"
			item.EvidenceReason = side.Reason
			return
		}
	}
	item.Introduced, item.Resolved, item.StillReported, item.Reason = compareOSV(item.BeforeFindings, item.AfterFindings, details)
	switch {
	case item.Reason != "":
		item.Result = "UNKNOWN"
	case len(item.Introduced) > 0:
		item.Result, item.Reason = "FAIL", "advisory_newly_reported"
	default:
		item.Result, item.Reason = "PASS", "no_new_advisory"
	}
}

func osvFailureReason(err error) string {
	var status osv.HTTPStatusError
	switch {
	case errors.Is(err, osv.ErrBatchLimit):
		return "osv_batch_limit"
	case errors.Is(err, osv.ErrPageLimit):
		return "osv_page_limit"
	case errors.Is(err, osv.ErrRepeatedToken):
		return "osv_repeated_token"
	case errors.Is(err, osv.ErrResponseTooLarge):
		return "osv_response_too_large"
	case errors.Is(err, osv.ErrInvalidResponse):
		return "osv_invalid_response"
	case errors.Is(err, osv.ErrInvalidID):
		return "osv_invalid_id"
	case errors.Is(err, osv.ErrInvalidTarget):
		return "unsupported_target"
	case errors.Is(err, context.DeadlineExceeded):
		return "osv_timeout"
	case errors.Is(err, context.Canceled):
		return "osv_canceled"
	case errors.As(err, &status):
		return fmt.Sprintf("osv_http_%d", status)
	default:
		return "osv_request_failed"
	}
}
