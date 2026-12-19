package social

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type timedConnect struct{ Driver }

func (timedConnect) Connect(ctx context.Context, _ string, _ bool) Result {
	<-ctx.Done()
	return DataResult("", map[string]any{"login": "verified", "login_wait_ms": int64(3), "review_wait_ms": int64(2), "wait_ms": int64(5), "open_ms": int64(1), "verify_ms": int64(2), "sensitive": "do-not-store", "login_method": "manual", "verification": "do-not-store"})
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
	s.SetBrowserFactory(func(string) ConnectDriver { return timedConnect{} })
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	r := s.Connect(ctx, "example", "https://test.example/")
	if r.Code != "timeout" || r.Data["login"] != nil {
		t.Fatal(r)
	}
	var ms, active, wait, open, login, verify, review int64
	var raw string
	err = s.store.QueryRow(`SELECT elapsed_ms,connect_timing,json_extract(connect_timing,'$.active_ms'),json_extract(connect_timing,'$.wait_ms'),
 json_extract(connect_timing,'$.open_ms'),json_extract(connect_timing,'$.login_wait_ms'),json_extract(connect_timing,'$.verify_ms'),
 json_extract(connect_timing,'$.review_wait_ms') FROM diagnostics WHERE code='timeout'`).Scan(&ms, &raw, &active, &wait, &open, &login, &verify, &review)
	if err != nil || ms != active+wait || ms != r.Data["elapsed_ms"] || open != 1 || login != 3 || verify != 2 || review != 2 || wait != 5 || strings.Contains(raw, "do-not-store") || !strings.Contains(raw, `"login_method":"manual"`) {
		t.Fatal(err, ms, raw)
	}
}
