//go:build private

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/gkzz/vee/research/pnpm/summary/internal/graph"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--selected-roots" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		report := selectedRoots(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"), os.Getenv("SHOW_COUNTS") == "true")
		cancel()
		if json.NewEncoder(os.Stdout).Encode(report) != nil {
			os.Exit(1)
		}
		return
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(1)
	}
	g, err := parsePrivate(data)
	enc := json.NewEncoder(os.Stdout)
	if err != nil {
		if enc.Encode(map[string]string{"Error": err.Error()}) != nil {
			os.Exit(1)
		}
		return
	}
	var h any
	if len(os.Args) == 3 {
		h = history(context.Background(), os.Args[1], os.Args[2], g)
	}
	if enc.Encode(struct {
		*graph.Result
		History any
	}{g, h}) != nil {
		os.Exit(1)
	}
}
