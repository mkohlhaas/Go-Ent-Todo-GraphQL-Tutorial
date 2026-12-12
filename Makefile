GO ?= go

.PHONY: generate test example run tidy vet fmt

## generate: regenerate ent code (and GraphQL schema via entgql)
generate:
	$(GO) generate .

## test: run all tests
test:
	$(GO) test ./...

## example: run the step 1 example with output
example:
	$(GO) test -run ExampleTodo -v ./...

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
