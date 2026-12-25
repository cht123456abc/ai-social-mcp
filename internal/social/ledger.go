package social

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	_ "modernc.org/sqlite"
)

type ledger struct{ *sql.DB }

func openLedger(path string) (*ledger, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA busy_timeout=5000;
 PRAGMA foreign_keys=ON;
 CREATE TABLE IF NOT EXISTS connected_platforms(
 platform TEXT PRIMARY KEY, home TEXT NOT NULL, ready INTEGER NOT NULL DEFAULT 0, busy_until INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS tasks(
 id TEXT PRIMARY KEY, result BLOB NOT NULL, review BLOB);
 CREATE TABLE IF NOT EXISTS browser_usage(
 platform TEXT NOT NULL, business TEXT NOT NULL, completed INTEGER NOT NULL,
 prompted INTEGER, declined INTEGER, task_key TEXT, UNIQUE(platform,business,task_key));
 CREATE INDEX IF NOT EXISTS browser_usage_time ON browser_usage(completed);
 CREATE TABLE IF NOT EXISTS risk_states(
 platform TEXT PRIMARY KEY,
 cooldown_until INTEGER NOT NULL DEFAULT 0,
 last_write INTEGER NOT NULL DEFAULT 0,
 last_read INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS diagnostics (
 seq INTEGER PRIMARY KEY,ts INTEGER DEFAULT(unixepoch()),platform TEXT,action TEXT,source TEXT,
 version TEXT,stage TEXT,code TEXT,submission TEXT,elapsed_ms INTEGER,connect_timing TEXT);
 CREATE TRIGGER IF NOT EXISTS cap_diagnostics AFTER INSERT ON diagnostics
 BEGIN DELETE FROM diagnostics WHERE seq<=NEW.seq-256; END;`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &ledger{db}, nil
}
func dbFailure() Result {
	return Fail("storage_failure", "ledger", "检查本地数据库，恢复后先查任务记录。")
}

const taskQuery = "SELECT COALESCE(review,result) FROM tasks WHERE id=?"

func (l *ledger) createTask(r Result) bool {
	raw, err := json.Marshal(r)
	if err != nil {
		return false
	}
	_, err = l.Exec("INSERT INTO tasks(id,result) VALUES(?,?)", r.ID, raw)
	return err == nil
}

func (l *ledger) complete(r Result) bool {
	raw, _ := json.Marshal(r)
	res, err := l.Exec("UPDATE tasks SET result=? WHERE id=? AND review IS NULL", raw, r.ID)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1
}

func (l *ledger) discardTask(id string) bool {
	res, err := l.Exec("DELETE FROM tasks WHERE id=? AND review IS NULL", id)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1
}

func (l *ledger) status(id string) Result {
	if id != "" {
		var raw []byte
		err := l.QueryRow(taskQuery, id).Scan(&raw)
		if !errors.Is(err, sql.ErrNoRows) {
			var r Result
			if err != nil || json.Unmarshal(raw, &r) != nil || r.ID != id {
				return dbFailure()
			}
			return r
		}
	}
	return Fail("not_found", "ledger", "核对任务号和本地数据库。")
}

// Best effort: telemetry failure must not change a confirmed outcome. Never log
// arguments, identities, reference tokens, QR data, page text or raw errors.
func (l *ledger) record(platform, op, source string, r Result, ms int64) {
	var timing any
	if op == "connect" {
		// Do not persist the result, page content, origin, or account metadata.
		fields := map[string]any{}
		for _, key := range []string{"started_at_ms", "open_ms", "wait_ms", "active_ms"} {
			if n, ok := r.Data[key].(int64); ok {
				fields[key] = n
			}
		}
		if r.Data["reused"] == true {
			fields["reused"] = true
		}
		b, _ := json.Marshal(fields)
		timing = string(b)
	}
	_, _ = l.Exec("INSERT INTO diagnostics(platform,action,source,version,stage,code,submission,elapsed_ms,connect_timing) VALUES(?,?,?,?,?,?,?,?,?)", platform, op, source, Version, r.Stage, r.Code, r.Submission, ms, timing)
}

func unixMilliToTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func timeToUnixMilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func (l *ledger) loadRiskStates() map[string]platformState {
	out := map[string]platformState{}
	rows, err := l.Query("SELECT platform,cooldown_until,last_write,last_read FROM risk_states")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var cd, lw, ls int64
		if rows.Scan(&p, &cd, &lw, &ls) != nil || p == "" {
			continue
		}
		out[p] = platformState{
			cooldownUntil: unixMilliToTime(cd),
			lastWrite:     unixMilliToTime(lw),
			lastRead:      unixMilliToTime(ls),
		}
	}
	return out
}

func (l *ledger) saveRiskState(platform string, st platformState) {
	if platform == "" {
		return
	}
	_, _ = l.Exec(
		`INSERT INTO risk_states(platform,cooldown_until,last_write,last_read)
		 VALUES(?,?,?,?)
		 ON CONFLICT(platform) DO UPDATE SET
		   cooldown_until=excluded.cooldown_until,
		   last_write=excluded.last_write,
		   last_read=excluded.last_read`,
		platform,
		timeToUnixMilli(st.cooldownUntil),
		timeToUnixMilli(st.lastWrite),
		timeToUnixMilli(st.lastRead),
	)
}

// Claim a single continuation by comparing the exact original journal entry.
// Stale grants and competing processes cannot replace a newer review.
func (l *ledger) advanceReview(old, next Result, first bool) bool {
	from, err := json.Marshal(old)
	if err != nil {
		return false
	}
	to, err := json.Marshal(next)
	if err != nil {
		return false
	}
	query := "UPDATE tasks SET review=? WHERE id=? AND review=?"
	if first {
		query = "UPDATE tasks SET review=? WHERE id=? AND result=? AND review IS NULL"
	}
	res, err := l.Exec(query, to, old.ID, from)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1
}
