//go:build !private

package main

import (
	"context"
	"fmt"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if len(os.Args) != 2 || os.Args[1] != "--root-only" {
		report := selectedRoots(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"), false)
		cancel()
		fmt.Println(report.summary(os.Getenv("SHOW_COUNTS") == "true"))
		// The Action treats a completed report with gaps as a successful run.
		action := len(os.Args) == 2 && os.Args[1] == "--action"
		if report.Coverage == "unavailable" && !action {
			os.Exit(2)
		}
		return
	}
	r, ok := review(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"))
	cancel()
	if !ok {
		fmt.Println("Comparison unavailable. Check local history and both root lockfiles.")
		os.Exit(2)
	}
	fmt.Println(summary(r, os.Getenv("SHOW_COUNTS") == "true"))
	if r.status == "unsupported" {
		os.Exit(2)
	}
}
