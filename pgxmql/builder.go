package pgxmql

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var validColumnRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// In creates a [WhereClause] that matches any of the given values for the
// specified column, equivalent to column = "v1" or column = "v2" or ...
// Values are escaped to prevent MQL injection. If column is not a valid
// identifier, the returned [WhereClause] records an error that is surfaced
// by [WhereClause.RewriteQuery]. An empty values slice produces a WhereClause
// with an empty condition.
func In[T any](column string, values ...string) *WhereClause {
	var model T
	if !validColumnRe.MatchString(column) {
		return &WhereClause{
			Model: model,
			err:   fmt.Errorf("pgxmql: invalid column name %q", column),
		}
	}
	if len(values) == 0 {
		return NewWhereClause("", WithModel(model))
	}

	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts,
			fmt.Sprintf("%s = \"%s\"", column, escapeValue(v)),
		)
	}

	return NewWhereClause(strings.Join(parts, " or "), WithModel(model))
}

// And combines the receiver with one or more additional [WhereClause] values
// using the MQL "and" logical operator. Nil clauses and clauses with empty
// conditions are silently skipped. Returns a new [WhereClause]; the receiver
// is not mutated.
func (x *WhereClause) And(clauses ...*WhereClause) *WhereClause {
	return x.combine("and", clauses)
}

// Or combines the receiver with one or more additional [WhereClause] values
// using the MQL "or" logical operator. Nil clauses and clauses with empty
// conditions are silently skipped. Returns a new [WhereClause]; the receiver
// is not mutated.
func (x *WhereClause) Or(clauses ...*WhereClause) *WhereClause {
	return x.combine("or", clauses)
}

func (x *WhereClause) combine(op string, clauses []*WhereClause) *WhereClause {
	parts := make([]string, 0, 1+len(clauses))

	var model any
	var opts []Option
	var firstErr error
	if x != nil {
		model = x.Model
		opts = slices.Clone(x.opts)
		firstErr = x.err
		if cond := strings.TrimSpace(x.Condition); cond != "" {
			parts = append(parts, "("+cond+")")
		}
	}

	for _, c := range clauses {
		if c != nil {
			if model == nil {
				model = c.Model
			}
			if len(opts) == 0 && len(c.opts) > 0 {
				opts = slices.Clone(c.opts)
			}
			if firstErr == nil && c.err != nil {
				firstErr = c.err
			}
			if cond := strings.TrimSpace(c.Condition); cond != "" {
				parts = append(parts, "("+cond+")")
			}
		}
	}

	var condition string

	switch len(parts) {
	case 0:
		// all empty
	case 1:
		// unwrap the parentheses we just added
		condition = parts[0][1 : len(parts[0])-1]
	default:
		condition = strings.Join(parts, " "+op+" ")
	}

	return &WhereClause{
		Condition: condition,
		Model:     model,
		opts:      opts,
		err:       firstErr,
	}
}

func escapeValue(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
