package pgxquery

import "slices"

// Option configures a [QueryRewriter] created via [New].
type Option func(*config)

type config struct {
	where           string
	whereArgs       []any
	orderBy         string
	orderByArgs     []any
	args            []any
	limit           *int
	offset          *int
	strictSentinels bool
}

func newConfig(opts ...Option) *config {
	cfg := &config{}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}
	return cfg
}

// WithWhere sets the dynamic WHERE-clause fragment and any local positional
// arguments referenced by $1, $2, ... inside fragment.
func WithWhere(fragment string, args ...any) Option {
	cloned := slices.Clone(args)
	return func(c *config) {
		c.where = fragment
		c.whereArgs = slices.Clone(cloned)
	}
}

// WithOrderBy sets the dynamic ORDER BY fragment and any local positional
// arguments referenced by $1, $2, ... inside fragment. When combined with
// [WithWhere], placeholders in fragment are automatically shifted past the
// WHERE arguments.
func WithOrderBy(fragment string, args ...any) Option {
	cloned := slices.Clone(args)
	return func(c *config) {
		c.orderBy = fragment
		c.orderByArgs = slices.Clone(cloned)
	}
}

// WithArgs appends extra positional arguments to the rewriter.
func WithArgs(args ...any) Option {
	cloned := slices.Clone(args)
	return func(c *config) {
		c.args = append(c.args, cloned...)
	}
}

// WithLimit sets the value substituted for /* ... query.limit ... */
// sentinels as a bound positional parameter.
func WithLimit(n int) Option {
	return func(c *config) {
		v := n
		c.limit = &v
	}
}

// WithOffset sets the value substituted for /* ... query.offset ... */
// sentinels as a bound positional parameter.
func WithOffset(n int) Option {
	return func(c *config) {
		v := n
		c.offset = &v
	}
}

// WithStrictSentinels controls whether unknown query.<name> sentinels return
// an error from [QueryRewriter.RewriteQuery] instead of being silently
// dropped. Defaults to false.
func WithStrictSentinels(strict bool) Option {
	return func(c *config) {
		c.strictSentinels = strict
	}
}
