package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gkzz/vee/internal/report"
)

const showUsage = "Usage: vee show <path|->\nUse - to read a JSON v1 report from standard input."
const reportLimit = 32 << 20

func runShow(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if helpRequested(args) {
		if err := writeUsage(stdout, showUsage); err != nil {
			return 1
		}
		return 0
	}
	if len(args) != 1 || args[0] == "" || (args[0] != "-" && strings.HasPrefix(args[0], "-")) {
		if err := writeUsageError(stderr, showUsage, "expected one report path or - for standard input"); err != nil {
			return 1
		}
		return 2
	}
	r, err := readSavedReport(args[0], stdin)
	if err != nil {
		fmt.Fprintf(stderr, "Cannot read report: %s\n", report.QuoteText(err.Error()))
		return 1
	}
	if _, err := io.WriteString(stdout, r.Text()); err != nil {
		fmt.Fprintln(stderr, report.QuoteText(err.Error()))
		return 1
	}
	for _, issue := range r.Diagnostics {
		if _, err := fmt.Fprintf(stderr, "%s: %s\n", report.QuoteText(issue.PackageFile), report.QuoteText(issue.Message)); err != nil {
			return 1
		}
	}
	if !r.Complete {
		return 1
	}
	return 0
}

func readSavedReport(path string, stdin io.Reader) (report.Report, error) {
	input := stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return report.Report{}, err
		}
		defer f.Close()
		input = f
	}
	data, err := io.ReadAll(io.LimitReader(input, reportLimit+1))
	if err != nil {
		return report.Report{}, err
	}
	if len(data) > reportLimit {
		return report.Report{}, fmt.Errorf("input exceeds the %d MiB limit", reportLimit>>20)
	}
	if os.Getenv("VEE_SPIKE_LOCKFILES") == "1" || os.Getenv("VEE_SPIKE_RUNTIMES") == "1" {
		return report.ReadSpikeJSON(data)
	}
	return report.ReadJSON(data)
}
