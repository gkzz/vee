package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func runGoAcquisition(ctx context.Context, args []string, stderr io.Writer, now time.Time, transport http.RoundTripper) int {
	acq := acquisition[evidence.GoModRecord]{
		command: "go", label: "Go evidence", includeBefore: true,
		collect: collectMetadata(".mod", decodeGoMod), write: evidence.WriteGoRequirements,
	}
	return acq.run(ctx, args, stderr, now, transport)
}

func decodeGoMod(key evidence.Coordinate, source string, body []byte, now time.Time) (evidence.GoModRecord, string, error) {
	record := evidence.GoModRecord{
		Module: key.Module, Version: key.Version, Source: source, AcquiredAt: now, GoMod: string(body),
	}
	if _, err := record.Validate(now); err != nil {
		return evidence.GoModRecord{}, "", fmt.Errorf("invalid Go module metadata")
	}
	return record, "", nil
}
