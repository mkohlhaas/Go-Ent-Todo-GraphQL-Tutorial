GO ?= go

# Needed for `set -o pipefail` in the test target.
SHELL := /bin/bash

.PHONY: generate cli-generate cli test example run tidy vet fmt

## generate: regenerate ent code, ent.graphql, gqlgen resolvers, and the CLI client
generate:
	$(GO) generate .
	$(GO) generate ./cmd/todocli

## cli-generate: regenerate the genqlient CLI client only
cli-generate:
	$(GO) generate ./cmd/todocli

## cli: run the genqlient CLI (e.g. make cli ARGS="list -first 5")
cli:
	$(GO) run ./cmd/todocli $(ARGS)

## test: run all tests (forces a fresh run, hides "no test files" lines)
test:
	@set -o pipefail; $(GO) test -count=1 ./... 2>&1 | grep -v '\[no test files\]'

## example: run the step 1 example with output
example:
	$(GO) test -count=1 -run ExampleTodo -v .

## run: run the GraphQL server (available from tutorial step 2 onward)
run:
	@if [ -d ./cmd/todo ]; then \
		$(GO) run ./cmd/todo; \
	else \
		echo "cmd/todo not found: the GraphQL server arrives in tutorial step 2"; \
		exit 1; \
	fi

## tidy: tidy module dependencies
tidy:
	$(GO) mod tidy

## vet: vet the module
vet:
	$(GO) vet ./...

## fmt: format Go code
fmt:
	$(GO) fmt ./...
