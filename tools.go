//go:build tools
// +build tools

package tools

// This file declares tool/library dependencies to keep them in go.mod.
// These imports ensure `go mod tidy` does not remove required dependencies.
import (
	_ "github.com/getkin/kin-openapi/openapi3"
	_ "github.com/graphql-go/graphql"
	_ "github.com/jackc/pgx/v5"
	_ "github.com/redis/go-redis/v9"
	_ "pgregory.net/rapid"
)
