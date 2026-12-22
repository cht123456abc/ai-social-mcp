package app

import (
	"context"
	"database/sql"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"testing"
)

type fixtureDriver struct{ response *social.Result }

func (*fixtureDriver) Source() string { return "fixture" }
func (*fixtureDriver) Close()         {}
func (*fixtureDriver) Release()       {}
func (d *fixtureDriver) RunBrowser(_ context.Context, c social.BrowserArgs) social.Result {
	if d.response != nil {
		return *d.response
	}
	return social.DataResult("", map[string]any{"closed": c.Action == "close"})
}
func testDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
