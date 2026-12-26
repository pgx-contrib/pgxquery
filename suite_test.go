package pgxquery_test

import (
	"embed"
	"testing"

	"github.com/jackc/pgx/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

//go:embed testdata/*.sql
var testdataFS embed.FS

func newFixtureQuery(name string, args ...any) *pgx.QueuedQuery {
	data, err := testdataFS.ReadFile("testdata/" + name)
	if err != nil {
		panic(err)
	}

	return &pgx.QueuedQuery{
		SQL:       string(data),
		Arguments: args,
	}
}

func TestPgxQuery(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "PgxQuery Suite")
}
