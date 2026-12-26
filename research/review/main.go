package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/gkzz/vee/internal/report"
)

type evidence struct {
	Report       json.RawMessage `json:"report"`
	Scope        string          `json:"scope"`
	ChangedFiles []string        `json:"changedFiles"`
	Checks       []string        `json:"checks"`
}

// Only flag files we know the selected comparison cannot explain.
func gaps(e evidence, r report.Report) []string {
	var notes []string
	if strings.TrimSpace(e.Scope) == "" {
		notes = append(notes, "scope unknown")
	}
	if e.ChangedFiles == nil {
		notes = append(notes, "changed files unknown")
	}
	for _, d := range r.Diagnostics {
		notes = append(notes, report.QuoteText(d.PackageFile)+" ("+report.QuoteText(d.Code)+")")
	}
	locks := map[string]bool{}
	addLock := func(file, status string) {
		locks[file] = true
		if status == "unavailable" {
			notes = append(notes, report.QuoteText(file)+" unavailable")
		}
	}
	if r.MiseLock != nil {
		addLock(r.MiseLock.Path, r.MiseLock.Status)
	}
	for _, pair := range r.MisePairs {
		addLock(pair.LockPath, pair.Status)
	}
	for _, file := range e.ChangedFiles {
		switch path.Base(file) {
		case "mise.lock":
			if locks[file] {
				continue
			}
		case "pnpm-lock.yaml", "pnpm-workspace.yaml", "package-lock.json", "yarn.lock", "go.sum":
		default:
			continue
		}
		notes = append(notes, "outside comparison: "+report.QuoteText(file))
	}
	for _, check := range e.Checks {
		notes = append(notes, report.QuoteText(check))
	}
	return notes
}

func render(e evidence, view string) (string, error) {
	r, err := report.ReadJSON(e.Report)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	scope := report.QuoteText(strings.TrimSpace(e.Scope))
	if scope == "" {
		scope = "scope unknown"
	}
	switch view {
	case "A", "B":
		out.WriteString(r.Text())
		for _, d := range r.Diagnostics {
			fmt.Fprintf(&out, "%s: %s\n", report.QuoteText(d.PackageFile), report.QuoteText(d.Message))
		}
		if view == "B" {
			fmt.Fprintln(&out, "Scope:", scope)
			if notes := gaps(e, r); len(notes) > 0 {
				fmt.Fprintln(&out, "Open:", strings.Join(notes, "; "))
			}
		}
	case "C":
		notes := gaps(e, r)
		count := len(r.Changes)
		if r.MiseLock != nil {
			count += len(r.MiseLock.Updates)
		}
		for _, pair := range r.MisePairs {
			count += len(pair.Updates)
		}
		if len(notes) == 0 && count == 0 {
			return "Confirmation — No changes within " + scope + ".\n", nil
		}
		level := "Summary"
		if len(notes) > 0 {
			level = "Attention"
		}
		fmt.Fprintf(&out, "%s — %s\n", level, scope)
		if count > 3 {
			fmt.Fprintf(&out, "Confirmed changes: %d. See view A for details.\n", count)
		} else if count > 0 {
			out.WriteString(r.Text())
		} else if r.Complete {
			out.WriteString("No changes within the comparison.\n")
		} else {
			out.WriteString("Comparison incomplete.\n")
		}
		for _, note := range notes {
			fmt.Fprintln(&out, "Check:", note)
		}
	default:
		return "", fmt.Errorf("choose VIEW=A, B or C")
	}
	return out.String(), nil
}

func run() error {
	var e evidence
	in := json.NewDecoder(os.Stdin)
	in.DisallowUnknownFields()
	if err := in.Decode(&e); err != nil {
		return err
	}
	if err := in.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected one review input")
	}
	text, err := render(e, os.Getenv("VIEW"))
	if err != nil {
		return err
	}
	_, err = fmt.Print(text)
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, report.QuoteText(err.Error()))
		os.Exit(1)
	}
}
