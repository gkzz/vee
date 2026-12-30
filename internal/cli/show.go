package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gkzz/vee/internal/report"
)

const showUsage = "Usage: vee show <path|->\nUse - to read a JSON v1, v2, v3, v4 or v5 report from standard input."
const reportLimit = report.ReplayLimit

func runShow(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runShowWithReader(args, stdin, stdout, stderr, report.ReadJSON)
}

type reportReader func([]byte) (report.Report, error)

func runShowWithReader(args []string, stdin io.Reader, stdout, stderr io.Writer, read reportReader) int {
	if helpRequested(args) {
		return printHelp(stdout, showUsage)
	}
	if len(args) != 1 || args[0] == "" || (args[0] != "-" && strings.HasPrefix(args[0], "-")) {
		return usageError(stderr, showUsage, "expected one report path or - for standard input")
	}
	r, err := readSavedReport(args[0], stdin, read)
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

func readSavedReport(path string, stdin io.Reader, read reportReader) (report.Report, error) {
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
	return read(data)
}
