# pgxquery

[![CI](https://github.com/pgx-contrib/pgxquery/actions/workflows/ci.yml/badge.svg)](https://github.com/pgx-contrib/pgxquery/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/pgx-contrib/pgxquery?include_prereleases)](https://github.com/pgx-contrib/pgxquery/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/pgx-contrib/pgxquery.svg)](https://pkg.go.dev/github.com/pgx-contrib/pgxquery)
[![License](https://img.shields.io/github/license/pgx-contrib/pgxquery)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![pgx](https://img.shields.io/badge/pgx-v5-blue)](https://github.com/jackc/pgx)

A [pgx](https://github.com/jackc/pgx) `QueryRewriter` adapter that substitutes
sentinel comments in your SQL with dynamic `WHERE`, `ORDER BY`, `LIMIT`, and
`OFFSET` fragments at query time. Write your SQL with `/* AND query.where */`,
`/* , query.order_by */`, `/* LIMIT query.limit */`, and
`/* OFFSET query.offset */` markers, construct a `QueryRewriter` with `New`
(or set the `Where` / `OrderBy` / `Args` fields directly), and let it splice
them in — preserving your chosen connective or separator verbatim.

## Installation

```bash
go get github.com/pgx-contrib/pgxquery

# Optional filter submodules
go get github.com/pgx-contrib/pgxquery/pgxmql
go get github.com/pgx-contrib/pgxquery/pgxcel
```

## Submodules

- [`github.com/pgx-contrib/pgxquery/pgxmql`](pgxmql/) — converts [HashiCorp MQL](https://github.com/hashicorp/mql) filter expressions into parameterized PostgreSQL `WHERE` fragments and `pgxquery.QueryRewriter` adapters.
- [`github.com/pgx-contrib/pgxquery/pgxcel`](pgxcel/) — converts checked [CEL](https://github.com/google/cel-go) ASTs (including AIP-160 filters) into parameterized PostgreSQL `WHERE` fragments and `pgxquery.QueryRewriter` adapters.

### MQL filter example (`pgxquery/pgxmql`)

```go
import "github.com/pgx-contrib/pgxquery/pgxmql"

rw, err := pgxmql.NewQueryRewriter(
    "role = 'admin'",
    pgxmql.WithModel(User{}),
)
```

### CEL filter example (`pgxquery/pgxcel`)

```go
import "github.com/pgx-contrib/pgxquery/pgxcel"

rw, err := pgxcel.NewQueryRewriter(
    ast,
    pgxcel.WithColumns(map[string]string{
        "name": "users.name",
        "age":  "users.age",
    }),
)
```

## Usage

Place sentinel comments in your SQL at the positions where dynamic fragments
should appear. Each sentinel has the form `/* <prefix> query.<name> <suffix> */`.
The prefix and suffix (whitespace, connectives like `AND`/`OR`, separators like
`,`) are preserved around the substituted value; when the value is empty the
whole sentinel is dropped.

```go
rows, err := pool.Query(ctx,
    `SELECT id, name, role
       FROM users
      WHERE tenant_id = $1
        /* AND query.where */
      ORDER BY id
        /* , query.order_by */
      /* LIMIT query.limit */
      /* OFFSET query.offset */`,
    pgxquery.New(
        pgxquery.WithWhere("role = $1", "admin"),
        pgxquery.WithOrderBy("name asc"),
        pgxquery.WithLimit(25),
        pgxquery.WithOffset(0),
    ),
    42,
)
```

Recognised sentinel names are `where`, `order_by`, `limit`, and `offset`.
When a value is empty or unset, its sentinel is stripped entirely, leaving
the surrounding SQL valid. Pass `pgxquery.WithArgs(args...)` to append extra
positional arguments to `QueryRewriter.Args`, and
`pgxquery.WithStrictSentinels(true)` to return an error instead of dropping
unknown `query.<name>` sentinels.

`$N` placeholders inside `Where` and `OrderBy` use **local numbering**: `$1`
refers to the first fragment arg, `$2` to the second, and so on. `New`
automatically shifts `OrderBy` placeholders past `Where` args, and
`RewriteQuery` shifts them past the base query's positional args (`42` above).
Placeholders and sentinel-like text inside string literals, quoted identifiers,
dollar-quoted bodies, and SQL comments are left untouched.

## Development

### DevContainer

Open in VS Code with the Dev Containers extension. The environment provides Go,
PostgreSQL 18, and Nix automatically.

```
PGX_DATABASE_URL=postgres://vscode@postgres:5432/pgxquery?sslmode=disable
```

### Nix

```bash
nix develop          # enter shell with Go
go tool ginkgo run -r
```

### Run tests

```bash
# Run tests across root module and submodules (go tool ginkgo -r does not cross module boundaries)
go tool ginkgo run --race .
(cd pgxmql && go tool ginkgo run -r --race ./...)
(cd pgxcel && go tool ginkgo run -r --race ./...)

# To enable Postgres integration tests in the pgxcel submodule:
export PGX_DATABASE_URL="postgres://localhost/pgxquery?sslmode=disable"
(cd pgxcel && go tool ginkgo run -r --race ./...)
```

Root `pgxquery` has no integration tests gated on `PGX_DATABASE_URL` (only
`rewriter_example_test.go` reads it, and it has no `// Output:` comment so it
is compiled but not executed).

## License

[MIT](LICENSE)
