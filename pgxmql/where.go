// Package pgxmql converts HashiCorp MQL filter expressions into parameterized
// PostgreSQL WHERE fragments and [pgx.QueryRewriter] adapters backed by
// [github.com/pgx-contrib/pgxquery].
//
// Use [Where] to transpile an MQL expression into a SQL fragment and positional
// arguments, [NewQueryRewriter] to obtain a [pgxquery.QueryRewriter], or
// [NewWhereClause] / [In] to compose expressions with [WhereClause.And] and
// [WhereClause.Or].
package pgxmql

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/mql"
	"github.com/jackc/pgx/v5"
	"github.com/pgx-contrib/pgxquery"
)

var _ pgx.QueryRewriter = (*WhereClause)(nil)

// Where converts an MQL condition into a PostgreSQL boolean expression plus
// bound positional arguments. An empty or whitespace-only condition returns
// ("", nil, nil).
//
// Configure model reflection, explicit column mappings, and placeholder
// numbering via [WithModel], [WithColumns], and [WithParamOffset].
func Where(condition string, opts ...Option) (string, []any, error) {
	cfg := newConfig(opts...)
	if cfg.paramOffset < 1 {
		return "", nil, fmt.Errorf("pgxmql: param offset must be at least 1, got %d", cfg.paramOffset)
	}
	if strings.TrimSpace(condition) == "" {
		return "", nil, nil
	}

	model, mqlOpts, err := buildMQLModelAndOptions(cfg)
	if err != nil {
		return "", nil, err
	}

	clause, err := mql.Parse(condition, model, mqlOpts...)
	if err != nil {
		return "", nil, fmt.Errorf("pgxmql: %w", err)
	}

	sql := clause.Condition
	if cfg.paramOffset > 1 {
		sql = shiftPlaceholders(sql, cfg.paramOffset-1)
	}
	return sql, clause.Args, nil
}

// NewQueryRewriter transpiles condition via [Where] and wraps the resulting
// fragment and arguments in a [pgxquery.QueryRewriter] that substitutes
// `/* ... query.where ... */` sentinels in SQL.
func NewQueryRewriter(condition string, opts ...Option) (*pgxquery.QueryRewriter, error) {
	sql, args, err := Where(condition, opts...)
	if err != nil {
		return nil, err
	}
	return pgxquery.New(pgxquery.WithWhere(sql, args...)), nil
}

// WhereClause is a composable [pgx.QueryRewriter] backed by [pgxquery] that
// parses an MQL condition and substitutes `/* ... query.where ... */` sentinels
// at query time.
type WhereClause struct {
	// Condition is the MQL filter expression.
	Condition string
	// Model is the database model (optional when configured via [WithModel] or [WithColumns]).
	Model any

	opts []Option
	err  error
}

// NewWhereClause constructs a [WhereClause] with the given MQL condition and
// options.
func NewWhereClause(condition string, opts ...Option) *WhereClause {
	return &WhereClause{
		Condition: condition,
		opts:      slices.Clone(opts),
	}
}

// RewriteQuery implements [pgx.QueryRewriter] by transpiling the MQL condition
// with [Where] and delegating SQL sentinel substitution to [pgxquery].
func (x *WhereClause) RewriteQuery(ctx context.Context, conn *pgx.Conn, query string, args []any) (string, []any, error) {
	if x == nil {
		return query, args, nil
	}
	if x.err != nil {
		return "", nil, x.err
	}

	opts := make([]Option, 0, len(x.opts)+1)
	if x.Model != nil {
		opts = append(opts, WithModel(x.Model))
	}
	opts = append(opts, x.opts...)

	rw, err := NewQueryRewriter(x.Condition, opts...)
	if err != nil {
		return "", nil, err
	}
	return rw.RewriteQuery(ctx, conn, query, args)
}

func buildMQLModelAndOptions(cfg *config) (any, []mql.Option, error) {
	if cfg.model == nil && len(cfg.columns) == 0 {
		return nil, nil, fmt.Errorf("pgxmql: model or columns must be provided")
	}

	table := make(map[string]string)
	colMap := make(map[string]string)
	var exclude []string

	key := func(name string) string {
		return strings.ReplaceAll(strings.ToLower(name), "-", "")
	}

	model := cfg.model
	if model == nil {
		// Build a synthetic struct with string fields for each configured column.
		keys := make([]string, 0, len(cfg.columns))
		for k := range cfg.columns {
			keys = append(keys, k)
		}
		slices.Sort(keys)

		fields := make([]reflect.StructField, len(keys))
		for i, k := range keys {
			fieldName := "F" + strconv.Itoa(i)
			fields[i] = reflect.StructField{
				Name: fieldName,
				Type: reflect.TypeOf(""),
			}
			fname := strings.ToLower(fieldName)
			colMap[k] = fname
			table[fname] = cfg.columns[k]
		}
		model = reflect.New(reflect.StructOf(fields)).Elem().Interface()
	} else {
		t := reflect.TypeOf(model)
		if t.Kind() == reflect.Ptr {
			t = t.Elem()
		}
		if t.Kind() == reflect.Struct {
			for i := range t.NumField() {
				field := t.Field(i)
				if !field.IsExported() {
					continue
				}
				fname := key(field.Name)

				column, _, _ := strings.Cut(field.Tag.Get("db"), ",")
				prop, _, _ := strings.Cut(field.Tag.Get("json"), ",")

				if override, ok := cfg.columns[prop]; ok && prop != "" && prop != "-" {
					column = override
				} else if override, ok := cfg.columns[fname]; ok {
					column = override
				} else if override, ok := cfg.columns[field.Name]; ok {
					column = override
				}

				if column != "" && column != "-" {
					table[fname] = column
					if prop != "" && prop != "-" {
						colMap[prop] = fname
					}
				} else {
					exclude = append(exclude, field.Name)
				}
			}
		}
	}

	return model, []mql.Option{
		mql.WithPgPlaceholders(),
		mql.WithColumnMap(colMap),
		mql.WithTableColumnMap(table),
		mql.WithIgnoredFields(exclude...),
	}, nil
}

func shiftPlaceholders(s string, delta int) string {
	if delta == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))

	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\'':
			j := skipSingleQuoted(s, i)
			b.WriteString(s[i:j])
			i = j
		case c == '"':
			j := skipDoubleQuoted(s, i)
			b.WriteString(s[i:j])
			i = j
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			j := skipLineComment(s, i)
			b.WriteString(s[i:j])
			i = j
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			j := skipBlockComment(s, i)
			b.WriteString(s[i:j])
			i = j
		case c == '$':
			if i+1 < len(s) && isDigit(s[i+1]) {
				j := i + 1
				for j < len(s) && isDigit(s[j]) {
					j++
				}
				n, err := strconv.Atoi(s[i+1 : j])
				if err != nil || n <= 0 || (delta > 0 && n > math.MaxInt-delta) || n+delta <= 0 {
					b.WriteString(s[i:j])
				} else {
					b.WriteByte('$')
					b.WriteString(strconv.Itoa(n + delta))
				}
				i = j
				continue
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func skipSingleQuoted(s string, i int) int {
	j := i + 1
	for j < len(s) {
		if s[j] == '\'' {
			if j+1 < len(s) && s[j+1] == '\'' {
				j += 2
				continue
			}
			return j + 1
		}
		j++
	}
	return j
}

func skipDoubleQuoted(s string, i int) int {
	j := i + 1
	for j < len(s) {
		if s[j] == '"' {
			if j+1 < len(s) && s[j+1] == '"' {
				j += 2
				continue
			}
			return j + 1
		}
		j++
	}
	return j
}

func skipLineComment(s string, i int) int {
	j := i + 2
	for j < len(s) && s[j] != '\n' {
		j++
	}
	if j < len(s) {
		j++
	}
	return j
}

func skipBlockComment(s string, i int) int {
	j := i + 2
	depth := 1
	for j < len(s) && depth > 0 {
		switch {
		case j+1 < len(s) && s[j] == '/' && s[j+1] == '*':
			depth++
			j += 2
		case j+1 < len(s) && s[j] == '*' && s[j+1] == '/':
			depth--
			j += 2
		default:
			j++
		}
	}
	return j
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
