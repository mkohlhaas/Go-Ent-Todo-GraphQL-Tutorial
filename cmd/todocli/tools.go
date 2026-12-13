//go:build tools

// This file keeps the genqlient generator's dependencies in go.mod/go.sum so
// `go generate ./cmd/todocli` works after `go mod tidy`. It is excluded from
// normal builds by the "tools" build tag.
package main

import _ "github.com/Khan/genqlient/generate"
