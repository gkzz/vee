package cli

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func runVersionAcquisition(ctx context.Context, args []string, stderr io.Writer, now time.Time, transport http.RoundTripper) int {
	acq := acquisition[evidence.VersionRecord]{
		command: "version", label: "Version evidence", extension: ".info",
		decode: evidence.DecodeVersionInfo, write: evidence.WriteVersionMetadata,
	}
	return acq.run(ctx, args, stderr, now, transport)
}
