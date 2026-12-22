package app

import (
	"context"
	"database/sql"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"sync"
	"testing"
)

const sampleVideo = "fixture://sample.mp4"
const fixtureAccount = "test-xhs"

type fixtureDriver struct{ sync.Mutex }

func newFixture() *fixtureDriver      { return &fixtureDriver{} }
func (*fixtureDriver) Source() string { return "fixture" }
func (*fixtureDriver) Close()         {}
func (f *fixtureDriver) Release()     { f.Unlock() }
func (f *fixtureDriver) Prepare(_ context.Context, c social.Command) social.Result {
	f.Lock()
	return social.DataResult(fixtureAccount, nil)
}
func (*fixtureDriver) RunBrowser(_ context.Context, c social.Command) social.Result {
	return social.DataResult("", map[string]any{"closed": c.Op == "browser_close"})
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
