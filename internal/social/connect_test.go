package social

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type timedConnect struct{ Session }

func (timedConnect) Connect(ctx context.Context, _ string, _ bool) Result {
	<-ctx.Done()
	return DataResult("", map[string]any{"connected": true, "wait_ms": int64(5), "open_ms": int64(1), "sensitive": "do-not-store"})
}

type boundConnect struct {
	Session
	calls *int
}

func (d boundConnect) Close() {}
func (d boundConnect) Connect(_ context.Context, _ string, _ bool) Result {
	*d.calls++
	return DataResult("", map[string]any{"connected": true})
}

func TestConnectProfileOrigin(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var calls int
	s.SetBrowserFactory(func(string, string) Connector { return boundConnect{calls: &calls} })
	ctx := t.Context()
	const home = "https://test.example/"
	const other = "https://different.example/"
	if r := s.Connect(ctx, "example_site:alpha", home, false); r.Code != "" {
		t.Fatal(r)
	}
	for _, slot := range []string{"example_site", "example_site:beta"} {
		if r := s.Connect(ctx, slot, other, false); r.Code != "platform_conflict" {
			t.Fatal(slot, r)
		}
		if r := s.Connect(ctx, slot, "", false); r.Code != "" {
			t.Fatal(slot, r)
		}
	}
	if r := s.Connect(ctx, "examplesite", other, false); r.Code != "" {
		t.Fatal(r)
	}
	if calls != 4 {
		t.Fatalf("unexpected login calls: %d", calls)
	}
}

func TestConnectTimingUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`CREATE TABLE diagnostics(seq INTEGER PRIMARY KEY,ts INTEGER DEFAULT(unixepoch()),platform TEXT,action TEXT,source TEXT,version TEXT,stage TEXT,code TEXT,submission TEXT,elapsed_ms INTEGER);
 INSERT INTO diagnostics(action,elapsed_ms) VALUES('connect',80216)`)
	old.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.store.QueryRow("SELECT count(*) FROM diagnostics WHERE elapsed_ms=80216 AND connect_timing IS NULL").Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	s.SetBrowserFactory(func(string, string) Connector { return timedConnect{} })
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	before := time.Now().UnixMilli()
	r := s.Connect(ctx, "example", "https://test.example/", false)
	if r.Code != "timeout" || r.Data["connected"] != nil {
		t.Fatal(r)
	}
	var ms, active, wait, open, started int64
	var raw string
	err = s.store.QueryRow(`SELECT elapsed_ms,connect_timing,json_extract(connect_timing,'$.active_ms'),json_extract(connect_timing,'$.wait_ms'),
 json_extract(connect_timing,'$.open_ms'),json_extract(connect_timing,'$.started_at_ms') FROM diagnostics WHERE code='timeout'`).Scan(&ms, &raw, &active, &wait, &open, &started)
	if err != nil || started < before || started > time.Now().UnixMilli() || r.Data["started_at_ms"] != nil || ms != active+wait || ms != r.Data["elapsed_ms"] || open != 1 || wait != 5 || strings.Contains(raw, "do-not-store") {
		t.Fatal(err, ms, raw)
	}
}
