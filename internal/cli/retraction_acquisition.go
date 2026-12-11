package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func runRetractionAcquisition(ctx context.Context, args []string, stderr io.Writer, started time.Time, transport http.RoundTripper, clock func() time.Time) int {
	acq := acquisition[evidence.RetractionRecord]{
		command: "retraction", label: "Retraction evidence", byModule: true,
		collect: func(proxy *proxyAcquisition, key evidence.Coordinate, started time.Time) (evidence.RetractionRecord, string, error) {
			record, err := collectRetractions(proxy, key.Module, started, clock)
			return record, "", err
		},
		write: evidence.WriteRetractions,
	}
	return acq.run(ctx, args, stderr, started, transport)
}

func collectRetractions(proxy *proxyAcquisition, name string, started time.Time, clock func() time.Time) (evidence.RetractionRecord, error) {
	listSource, list, err := proxy.get(name, "list")
	if err != nil {
		return evidence.RetractionRecord{}, fmt.Errorf("version list: %w", err)
	}
	observed := clock().UTC()
	var versions []string
	for line := range strings.SplitSeq(string(list), "\n") {
		if version := strings.TrimSpace(line); version != "" {
			versions = append(versions, version)
		}
	}
	sourceVersion, err := evidence.SelectRetractionSource(name, versions)
	if err != nil {
		return evidence.RetractionRecord{}, err
	}
	source, body, err := proxy.metadata(evidence.Coordinate{Module: name, Version: sourceVersion}, ".mod")
	if err != nil {
		return evidence.RetractionRecord{}, fmt.Errorf("source manifest: %w", err)
	}
	acquired := clock().UTC()
	record := evidence.RetractionRecord{
		Module: name, VersionList: versions, GoMod: string(body),
		RetractionProvenance: evidence.RetractionProvenance{
			SourceVersion: sourceVersion, ListSource: listSource, Source: source,
			StartedAt: started, ObservedAt: observed, AcquiredAt: acquired,
		},
	}
	if _, err := record.Validate(acquired); err != nil {
		return evidence.RetractionRecord{}, err
	}
	return record, nil
}
