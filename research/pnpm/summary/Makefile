.PHONY: deps test unit-test action-test fmt run
export GOTOOLCHAIN := local
export GOWORK := off

deps:
	go mod download go.yaml.in/yaml/v3 golang.org/x/mod

test: unit-test action-test

action-test:
	GOPROXY=off go test -mod=readonly -count=1 -run '^TestAction' ./...

unit-test:
	GOPROXY=off go test -mod=readonly -count=1 -skip '^TestAction' ./...
	GOPROXY=off go vet -mod=readonly ./...
	@files=$$(gofmt -l *.go) && test -z "$$files"

fmt:
	gofmt -w *.go

run:
	GOPROXY=off go run -mod=readonly .
