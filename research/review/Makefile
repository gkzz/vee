.PHONY: test review examples
export GOPROXY := off
export GOTOOLCHAIN := local
export VIEW

test:
	go test -count=1 ./...
	go vet ./...
	@files=$$(gofmt -l *.go) && test -z "$$files"

review:
	@go run .

examples:
	@set -e; for file in cases/*.json; do \
	  for view in A B C; do \
	    printf '\n%s — %s\n' "$$file" "$$view"; \
	    VIEW="$$view" go run . < "$$file"; \
	  done; \
	done

.PHONY: sample
export REPO
sample:
	@bash sample.sh

.PHONY: test-sample
test-sample:
	@bash test-sample.sh
