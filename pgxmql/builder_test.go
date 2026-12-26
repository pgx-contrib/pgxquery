package pgxmql_test

import (
	"github.com/pgx-contrib/pgxquery/pgxmql"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Builder", func() {
	type User struct {
		ID      string `db:"id_db"`
		Role    string `db:"role_db"`
		Company string `db:"company_db" json:"company_json"`
	}

	Describe("NewWhereClause", func() {
		It("creates a WhereClause with condition and model option", func(ctx SpecContext) {
			clause := pgxmql.NewWhereClause("role = 'root'", pgxmql.WithModel(User{}))
			Expect(clause.Condition).To(Equal("role = 'root'"))

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(queryArgs).To(HaveLen(5))
		})

		It("drops the sentinel when condition is empty", func(ctx SpecContext) {
			clause := pgxmql.NewWhereClause("", pgxmql.WithModel(User{}))
			Expect(clause.Condition).To(BeEmpty())

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).NotTo(ContainSubstring("query.where"))
			Expect(queryArgs).To(HaveLen(4))
		})
	})

	Describe("And", func() {
		It("combines conditions with AND and skips nil/empty clauses", func(ctx SpecContext) {
			clause := pgxmql.NewWhereClause("role = 'root'", pgxmql.WithModel(User{})).
				And(
					nil,
					pgxmql.NewWhereClause("", pgxmql.WithModel(User{})),
					pgxmql.NewWhereClause("company_json = 'TSLA'", pgxmql.WithModel(User{})),
				)

			Expect(clause.Condition).To(Equal("(role = 'root') and (company_json = 'TSLA')"))

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("company_db=$6"))
			Expect(queryArgs).To(HaveLen(6))
		})
	})

	Describe("Or", func() {
		It("combines conditions with OR", func(ctx SpecContext) {
			clause := pgxmql.NewWhereClause("role = 'root'", pgxmql.WithModel(User{})).
				Or(pgxmql.NewWhereClause("role = 'admin'", pgxmql.WithModel(User{})))

			Expect(clause.Condition).To(Equal("(role = 'root') or (role = 'admin')"))

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("role_db=$6"))
			Expect(queryArgs).To(HaveLen(6))
		})
	})

	Describe("In", func() {
		It("creates OR condition for multiple values and escapes quotes/backslashes", func(ctx SpecContext) {
			Expect(pgxmql.In[User]("role").Condition).To(BeEmpty())
			Expect(pgxmql.In[User]("role", `say "hello"`).Condition).To(Equal(`role = "say \"hello\""`))
			Expect(pgxmql.In[User]("role", `back\slash`).Condition).To(Equal(`role = "back\\slash"`))

			clause := pgxmql.In[User]("role", "root", "admin")
			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("role_db=$6"))
			Expect(queryArgs).To(HaveLen(6))
		})

		It("rejects unsafe column names via RewriteQuery", func(ctx SpecContext) {
			clause := pgxmql.In[User]("role = 'x' or role", "admin")
			_, _, err := clause.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).To(MatchError(ContainSubstring("invalid column name")))

			chained := pgxmql.NewWhereClause("role = 'root'", pgxmql.WithModel(User{})).
				And(pgxmql.In[User]("bad col", "x"))
			_, _, err = chained.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).To(MatchError(ContainSubstring("invalid column name")))
		})
	})

	Describe("Chaining", func() {
		It("does not mutate the receiver and handles nil receiver safely", func(ctx SpecContext) {
			original := pgxmql.NewWhereClause("role = 'admin'", pgxmql.WithModel(User{}))
			_ = original.And(pgxmql.NewWhereClause("company_json = 'ACME'", pgxmql.WithModel(User{})))
			Expect(original.Condition).To(Equal("role = 'admin'"))

			var nilClause *pgxmql.WhereClause
			combined := nilClause.And(pgxmql.NewWhereClause("role = 'admin'", pgxmql.WithModel(User{})))
			Expect(combined.Condition).To(Equal("role = 'admin'"))

			querySQL, queryArgs, err := combined.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$1"))
			Expect(queryArgs).To(Equal([]any{"admin"}))
		})
	})
})
