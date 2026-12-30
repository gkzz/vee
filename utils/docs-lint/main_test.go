package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCollectComparisonIssueCodes(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		want    []string
		wantErr string
	}{
		{
			name: "keyed code after another field",
			source: `package sample
var _ = diff.ComparisonIssue{Message: "details", Code: "keyedCode"}`,
			want: []string{"keyedCode"},
		},
		{
			name: "manager diagnostic",
			source: `package manager
var _ = Issue{Code: "managerGap"}`,
			want: []string{"managerGap"},
		},
		{
			name: "unrelated issue",
			source: `package workflowrefs
var _ = Issue{Job: "build"}`,
		},
		{
			name: "positional code",
			source: `package sample
var _ = ComparisonIssue{"positionalCode", "details"}`,
			want: []string{"positionalCode"},
		},
		{
			name: "nonliteral code",
			source: `package sample
var code = "computedCode"
var _ = ComparisonIssue{Code: code}`,
			wantErr: "expected a literal ComparisonIssue code",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := collectComparisonIssueCodes("sample.go", tt.source)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("collectComparisonIssueCodes() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("collectComparisonIssueCodes() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
