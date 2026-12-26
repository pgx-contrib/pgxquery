package mql_test

import (
	"github.com/pgx-contrib/pgxquery/mql"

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
			clause := mql.NewWhereClause("role = 'root'", mql.WithModel(User{}))
			Expect(clause.Condition).To(Equal("role = 'root'"))

			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(queryArgs).To(HaveLen(5))
		})

		It("drops the sentinel when condition is empty", func(ctx SpecContext) {
			clause := mql.NewWhereClause("", mql.WithModel(User{}))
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
			clause := mql.NewWhereClause("role = 'root'", mql.WithModel(User{})).
				And(
					nil,
					mql.NewWhereClause("", mql.WithModel(User{})),
					mql.NewWhereClause("company_json = 'TSLA'", mql.WithModel(User{})),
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
			clause := mql.NewWhereClause("role = 'root'", mql.WithModel(User{})).
				Or(mql.NewWhereClause("role = 'admin'", mql.WithModel(User{})))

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
			Expect(mql.In[User]("role").Condition).To(BeEmpty())
			Expect(mql.In[User]("role", `say "hello"`).Condition).To(Equal(`role = "say \"hello\""`))
			Expect(mql.In[User]("role", `back\slash`).Condition).To(Equal(`role = "back\\slash"`))

			clause := mql.In[User]("role", "root", "admin")
			query := newFixtureQuery("001.sql", "007", "Google", 0, 10)
			querySQL, queryArgs, err := clause.RewriteQuery(ctx, nil, query.SQL, query.Arguments)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$5"))
			Expect(querySQL).To(ContainSubstring("role_db=$6"))
			Expect(queryArgs).To(HaveLen(6))
		})

		It("rejects unsafe column names via RewriteQuery", func(ctx SpecContext) {
			clause := mql.In[User]("role = 'x' or role", "admin")
			_, _, err := clause.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).To(MatchError(ContainSubstring("invalid column name")))

			chained := mql.NewWhereClause("role = 'root'", mql.WithModel(User{})).
				And(mql.In[User]("bad col", "x"))
			_, _, err = chained.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).To(MatchError(ContainSubstring("invalid column name")))
		})
	})

	Describe("Chaining", func() {
		It("does not mutate the receiver and handles nil receiver safely", func(ctx SpecContext) {
			original := mql.NewWhereClause("role = 'admin'", mql.WithModel(User{}))
			_ = original.And(mql.NewWhereClause("company_json = 'ACME'", mql.WithModel(User{})))
			Expect(original.Condition).To(Equal("role = 'admin'"))

			var nilClause *mql.WhereClause
			combined := nilClause.And(mql.NewWhereClause("role = 'admin'", mql.WithModel(User{})))
			Expect(combined.Condition).To(Equal("role = 'admin'"))

			querySQL, queryArgs, err := combined.RewriteQuery(ctx, nil, "SELECT * FROM users WHERE 1=1 /* AND query.where */", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(querySQL).To(ContainSubstring("role_db=$1"))
			Expect(queryArgs).To(Equal([]any{"admin"}))
		})
	})
})
