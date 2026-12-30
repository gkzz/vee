//go:build !private

package main

import (
	"context"
	"fmt"
	"os"
	"time"
)

func main() {
	os.Exit(runPublic(os.Args[1:]))
}

func runPublic(args []string) int {
	if len(args) == 1 && args[0] == "--action" {
		return runAction()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if len(args) != 1 || args[0] != "--root-only" {
		report := selectedRoots(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"), false)
		cancel()
		fmt.Println(report.summary(os.Getenv("SHOW_COUNTS") == "true"))
		if report.Coverage == "unavailable" {
			return 2
		}
		return 0
	}
	r, ok := review(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"))
	cancel()
	if !ok {
		fmt.Println("Comparison unavailable. Check local history and both root lockfiles.")
		return 2
	}
	fmt.Println(summary(r, os.Getenv("SHOW_COUNTS") == "true"))
	if r.status == "unsupported" {
		return 2
	}
	return 0
}

func runAction() int {
	text, status := actionSummary(os.Getenv("GITHUB_WORKSPACE"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"), os.Getenv("SHOW_COUNTS"))
	if text != "" {
		fmt.Println(text)
	}
	return status
}

func actionSummary(repo, base, head, showCounts string) (string, int) {
	if !sha.MatchString(base) || !sha.MatchString(head) || repo == "" {
		return "", 1
	}
	if showCounts != "true" && showCounts != "false" {
		return "", 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report := selectedRoots(ctx, repo, base, head, showCounts == "true")
	// The Action logs only this first line and sends the rest to the summary writer.
	fmt.Printf("pnpm: inputs=%s coverage=%s\n", report.Inputs, report.Coverage)
	// An unavailable comparison is reported to reviewers but does not gate this trial.
	return report.summary(showCounts == "true"), 0
}
