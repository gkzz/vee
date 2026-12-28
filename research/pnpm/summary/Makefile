.PHONY: deps test unit-test action-test fmt run
export GOTOOLCHAIN := local
export GOWORK := off

deps:
	go mod download go.yaml.in/yaml/v4 golang.org/x/mod

test: unit-test action-test

# Prefix Action input, output and workflow tests with TestAction for the
# Action integration step. The unit-test target runs all remaining tests.
action-test:
	GOPROXY=off go test -mod=readonly -count=1 -run '^TestAction' ./...

unit-test:
	GOPROXY=off go test -mod=readonly -count=1 -skip '^TestAction' ./...
	GOPROXY=off go vet -mod=readonly ./...
	@files=$$(gofmt -l *.go internal/graph/*.go) && test -z "$$files"

fmt:
	gofmt -w *.go internal/graph/*.go

run:
	GOPROXY=off go run -mod=readonly .
