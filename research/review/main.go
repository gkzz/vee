package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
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

func (e *evidence) decode(in *json.Decoder) error {
	first, err := in.Token()
	if err != nil || first != json.Delim('{') {
		return fmt.Errorf("expected a review object")
	}
	// Consume each exact key once. Struct decoding would silently replace evidence.
	fields := map[string]any{
		"report": &e.Report, "scope": &e.Scope,
		"changedFiles": &e.ChangedFiles, "checks": &e.Checks,
	}
	for in.More() {
		key, err := in.Token()
		if err != nil {
			return err
		}
		name := key.(string)
		dst, ok := fields[name]
		if !ok {
			return fmt.Errorf("unknown or duplicate review field %q", name)
		}
		delete(fields, name)
		if err := in.Decode(dst); err != nil {
			return err
		}
	}
	if _, err := in.Token(); err != nil {
		return err
	}
	if _, err := in.Token(); err != io.EOF {
		return fmt.Errorf("expected one review input")
	}
	for _, file := range e.ChangedFiles {
		if !fs.ValidPath(file) || file == "." || strings.TrimSpace(file) == "" ||
			strings.ContainsAny(file, "\x00\\") || len(file) >= 3 && file[1:3] == ":/" {
			return fmt.Errorf("invalid changed file %q", file)
		}
	}
	for _, check := range e.Checks {
		if strings.TrimSpace(check) == "" {
			return fmt.Errorf("expected a nonblank check")
		}
	}
	return nil
}

func (e evidence) scope() string {
	scope := strings.TrimSpace(e.Scope)
	if scope == "" || strings.EqualFold(scope, "unknown") {
		return "scope unknown"
	}
	return report.QuoteText(scope)
}

func gaps(e evidence, r report.Report) []string {
	var notes []string
	if e.scope() == "scope unknown" {
		notes = append(notes, "scope unknown")
	}
	if e.ChangedFiles == nil {
		notes = append(notes, "changed files unknown")
	}
	listed := make(map[string]bool)
	for _, file := range e.ChangedFiles {
		listed[file] = true
	}
	requirePath := func(file string) {
		if e.ChangedFiles != nil && !listed[file] {
			notes = append(notes, "missing from changedFiles: "+report.QuoteText(file))
			listed[file] = true // Report a missing path only once.
		}
	}
	for _, change := range r.Changes {
		requirePath(change.PackageFile)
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
		for _, u := range r.MiseLock.Updates {
			if u.RequestedBefore != u.RequestedAfter {
				requirePath(".config/mise/config.toml")
			}
			if u.LockedBefore != u.LockedAfter {
				requirePath(r.MiseLock.Path)
			}
		}
	}
	for _, pair := range r.MisePairs {
		addLock(pair.LockPath, pair.Status)
		for _, u := range pair.Updates {
			if u.Requested.Changed {
				requirePath(pair.ConfigPaths[0])
			}
			if u.Locked.Changed {
				requirePath(pair.LockPath)
			}
		}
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
	scope := e.scope()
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
			if !r.Complete {
				out.WriteString("Comparison incomplete.\n")
			}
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
	if err := e.decode(json.NewDecoder(os.Stdin)); err != nil {
		return err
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
