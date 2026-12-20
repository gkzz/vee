package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/report"
	"github.com/gkzz/vee/internal/staged"
)

const diffUsage = "Usage: vee diff --staged [--json]\n       vee diff A...B [--json]"

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, diffUsage); err != nil {
			return 1
		}
		return 0
	}
	asJSON := len(args) == 2 && args[1] == "--json"
	if asJSON {
		args = args[:1]
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, diffUsage)
		return 2
	}
	var changes staged.Changes
	var err error
	source := "staged"
	if args[0] == "--staged" {
		changes, err = staged.ReadChanges(ctx)
	} else {
		a, b, ok := strings.Cut(args[0], "...")
		if !ok || !validEndpoint(a) || !validEndpoint(b) {
			fmt.Fprintln(stderr, diffUsage)
			return 2
		}
		source = "committed"
		changes, err = staged.ReadRevisionChanges(ctx, a, b)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Cannot compare %s dependency declarations: %s\n", source, report.QuoteText(err.Error()))
		return 1
	}
	result := compare.Build(changes.Result)
	if err := result.ValidateEncoding(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var output string
	if asJSON {
		output, err = result.JSON()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		output = result.Text()
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", report.QuoteText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, output); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !result.Complete {
		if asJSON {
			return 1
		}
		for _, issue := range result.Diagnostics {
			fmt.Fprintf(stderr, "%s: %s\n", report.QuoteText(issue.PackageFile), issue.Message)
		}
		return 1
	}
	return 0
}

func validEndpoint(name string) bool {
	if name == "" || name == "@" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " ~^:?*[\\") || strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return !strings.HasSuffix(name, ".")
}
