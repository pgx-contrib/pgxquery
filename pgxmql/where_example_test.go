package pgxmql_test

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgx-contrib/pgxquery/pgxmql"
)

func ExampleNewQueryRewriter() {
	type User struct {
		ID    int    `db:"id"`
		Perm  int    `db:"perm"`
		Name  string `db:"name"`
		Role  string `db:"role"`
		Group string `db:"-"`
	}

	config, err := pgxpool.ParseConfig(os.Getenv("PGX_DATABASE_URL"))
	if err != nil {
		panic(err)
	}

	ctx := context.TODO()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		panic(err)
	}
	defer pool.Close()

	rw, err := pgxmql.NewQueryRewriter(
		"role = 'admin'",
		pgxmql.WithModel(User{}),
	)
	if err != nil {
		panic(err)
	}

	rows, err := pool.Query(ctx,
		`SELECT id, perm, name, role
		   FROM users
		  WHERE 1 = 1
		    /* AND query.where */`,
		rw,
	)
	if err != nil {
		panic(err)
	}
	defer rows.Close()

	for rows.Next() {
		entity, err := pgx.RowToStructByName[User](rows)
		if err != nil {
			panic(err)
		}

		fmt.Println(entity.Name)
	}
}
