package pgxmql_test

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pgx-contrib/pgxquery/pgxmql"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Where and WhereClause", func() {
	type User struct {
		ID       string `db:"id_db"`
		Role     string `db:"role_db"`
		Password string `db:"-"`
		Company  string `db:"company_db" json:"company_json"`
	}

	Describe("Where", func() {
		It("transpiles an MQL expression with WithModel", func() {
			sql, args, err := pgxmql.Where(
				"role = 'root' and company_json % 'TSLA'",
				nil,
				pgxmql.WithModel(User{}),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(ContainSubstring("role_db=$1"))
			Expect(sql).To(ContainSubstring("company_db like $2"))
			Expect(args).To(Equal([]any{"root", "%TSLA%"}))
		})

		It("returns empty for empty or whitespace condition", func() {
			sql, args, err := pgxmql.Where("   ", pgxmql.WithModel(User{}))
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(BeEmpty())
			Expect(args).To(BeNil())
		})

		It("supports WithParamOffset", func() {
			sql, args, err := pgxmql.Where(
				"role = 'root' and company_json = 'ACME'",
				pgxmql.WithModel(User{}),
				pgxmql.WithParamOffset(5),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(ContainSubstring("role_db=$5"))
			Expect(sql).To(ContainSubstring("company_db=$6"))
			Expect(args).To(Equal([]any{"root", "ACME"}))
		})

		It("rejects WithParamOffset below 1", func() {
			_, _, err := pgxmql.Where("role = 'root'", pgxmql.WithModel(User{}), pgxmql.WithParamOffset(0))
			Expect(err).To(MatchError(ContainSubstring("param offset must be at least 1")))
		})

		It("supports WithColumns without a model", func() {
			sql, args, err := pgxmql.Where(
				"role = 'admin' and company = 'ACME'",
				pgxmql.WithColumns(map[string]string{
					"role":    "u.role_col",
					"company": "u.company_col",
				}),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(ContainSubstring("u.role_col=$1"))
			Expect(sql).To(ContainSubstring("u.company_col=$2"))
			Expect(args).To(Equal([]any{"admin", "ACME"}))
		})

		It("overrides struct db tags when WithColumns is combined with WithModel", func() {
			sql, args, err := pgxmql.Where(
				"role = 'admin'",
				pgxmql.WithModel(User{}),
				pgxmql.WithColumns(map[string]string{"role": "users.role_override"}),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(ContainSubstring("users.role_override=$1"))
			Expect(args).To(Equal([]any{"admin"}))
		})

		It("returns an error when neither model nor columns is provided", func() {
			_, _, err := pgxmql.Where("role = 'admin'")
			Expect(err).To(MatchError(ContainSubstring("model or columns must be provided")))
		})

		It("wraps mql.Parse errors with %w rather than faking PgError", func() {
			_, _, err := pgxmql.Where("unknown_col = 'x'", pgxmql.WithModel(User{}))
			Expect(err).To(HaveOccurred())
			Expect(errors.Unwrap(err)).NotTo(BeNil())
			var pgErr *pgconn.PgError
			Expect(errors.As(err, &pgErr)).To(BeFalse())
		})

		It("strips tag options, ignores unexported fields, and excludes db:\"-\" fields", func() {
			type TaggedUser struct {
				ID       string `db:"id_db,omitempty"`
				Company  string `db:"company_db,omitempty" json:"company_json,omitempty"`
				Password string `db:"-" json:"secret_pw"`
				internal string
			}

			sql, args, err := pgxmql.Where("company_json = 'ACME'", pgxmql.WithModel(&TaggedUser{}))
			Expect(err).NotTo(HaveOccurred())
			Expect(sql).To(ContainSubstring("company_db=$1"))
			Expect(args).To(Equal([]any{"ACME"}))

			_, _, err = pgxmql.Where("password = 'secret'", pgxmql.WithModel(&TaggedUser{}))
			Expect(err).To(HaveOccurred())
		})
	})

	Describe("NewQueryRewriter", func() {
		It("returns a pgxquery.QueryRewriter that substitutes query.where sentinels", func(ctx SpecContext) {
			rw, err := pgxmql.NewQueryRewriter(
				"role = 'root' and company_json % 'TSLA'",
				pgxmql.WithModel(User{}),
			)
			Expect(err).NotTo(HaveOccurred())

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := rw.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("company_db like $6"))
			Expect(querySQL).NotTo(ContainSubstring("query.where"))
			Expect(queryArgs).To(HaveLen(6))
		})
	})

	Describe("WhereClause.RewriteQuery", func() {
		var clause *pgxmql.WhereClause

		BeforeEach(func() {
			clause = pgxmql.NewWhereClause(
				"role = 'root' and company_json % 'TSLA'",
				pgxmql.WithModel(&User{}),
			)
		})

		It("rewrites the query successfully", func(ctx SpecContext) {
			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)

			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("company_db like $6"))
			Expect(queryArgs).To(HaveLen(6))
		})

		When("the expression is empty", func() {
			BeforeEach(func() {
				clause.Condition = ""
			})

			It("drops the query.where sentinel cleanly", func(ctx SpecContext) {
				query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
				querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
				Expect(err).NotTo(HaveOccurred())
				Expect(querySQL).NotTo(ContainSubstring("query.where"))
				Expect(queryArgs).To(HaveLen(4))
			})
		})

		When("the receiver is nil", func() {
			It("returns the original query and args without panicking", func(ctx SpecContext) {
				var nilClause *pgxmql.WhereClause
				baseArgs := []any{"a"}
				rawQuery := "SELECT * FROM users WHERE tenant_id = $1 /* AND query.where */"

				querySQL, queryArgs, err := nilClause.RewriteQuery(ctx, nil, rawQuery, baseArgs)
				Expect(err).NotTo(HaveOccurred())
				Expect(querySQL).To(Equal(rawQuery))
				Expect(queryArgs).To(Equal(baseArgs))
			})
		})

		When("the caller's args slice has spare capacity", func() {
			It("does not mutate the caller's backing array", func(ctx SpecContext) {
				backing := []any{"007", "sentinel", "untouched"}
				baseArgs := backing[:1]

				_, queryArgs, err := clause.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE id = $1 /* AND query.where */", baseArgs)
				Expect(err).NotTo(HaveOccurred())
				Expect(queryArgs).To(HaveLen(3))
				Expect(backing).To(Equal([]any{"007", "sentinel", "untouched"}))
			})
		})
	})
})
