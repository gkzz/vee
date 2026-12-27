//go:build private

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
)

func main() {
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
		*graph
		History any
	}{g, h}) != nil {
		os.Exit(1)
	}
}
