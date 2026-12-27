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
