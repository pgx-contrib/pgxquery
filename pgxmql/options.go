package pgxmql

import "maps"

// Option configures [Where], [NewQueryRewriter], and [NewWhereClause].
type Option func(*config)

type config struct {
	model       any
	columns     map[string]string
	paramOffset int
}

func newConfig(opts ...Option) *config {
	cfg := &config{
		paramOffset: 1,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}
	return cfg
}

// WithModel sets the Go struct (or pointer to struct) whose exported fields
// and `db`/`json` struct tags define the allowed MQL fields and backing SQL
// columns.
func WithModel(model any) Option {
	return func(c *config) {
		c.model = model
	}
}

// WithColumns supplies an explicit MQL-field -> DB-column mapping. When used
// without [WithModel], only the keys in columns are accepted as string fields.
// When combined with [WithModel], entries override or supplement the struct's
// `db` tag mappings.
func WithColumns(columns map[string]string) Option {
	cloned := maps.Clone(columns)
	return func(c *config) {
		c.columns = maps.Clone(cloned)
	}
}

// WithParamOffset sets the number of the first emitted placeholder.
// Placeholders are numbered offset, offset+1, ... so callers can splice the
// fragment into a query that already has earlier bound values. Defaults to 1;
// values below 1 cause [Where] to return an error.
func WithParamOffset(n int) Option {
	return func(c *config) {
		c.paramOffset = n
	}
}
