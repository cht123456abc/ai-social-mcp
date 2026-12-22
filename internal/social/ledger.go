package social

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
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
 CREATE TABLE IF NOT EXISTS connected_platforms(
 platform TEXT PRIMARY KEY, home TEXT NOT NULL, ready INTEGER NOT NULL DEFAULT 0, busy_until INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY, intent TEXT UNIQUE NOT NULL, result BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS browser_usage(
 platform TEXT NOT NULL, business TEXT NOT NULL, completed INTEGER NOT NULL,
 prompted INTEGER, declined INTEGER, task_key TEXT, UNIQUE(platform,business,task_key));
 CREATE INDEX IF NOT EXISTS browser_usage_time ON browser_usage(completed);
 CREATE TABLE IF NOT EXISTS task_reviews(task_id TEXT PRIMARY KEY, result BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS pending_guards(fingerprint TEXT PRIMARY KEY,task_id TEXT NOT NULL UNIQUE);
 CREATE TABLE IF NOT EXISTS risk_states(
 platform TEXT PRIMARY KEY,
 cooldown_until INTEGER NOT NULL DEFAULT 0,
 last_write INTEGER NOT NULL DEFAULT 0,
 last_interact INTEGER NOT NULL DEFAULT 0,
 last_search INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS diagnostics (
 seq INTEGER PRIMARY KEY,ts INTEGER DEFAULT(unixepoch()),platform TEXT,action TEXT,source TEXT,
 version TEXT,stage TEXT,code TEXT,submission TEXT,elapsed_ms INTEGER,connect_timing TEXT);
 CREATE TRIGGER IF NOT EXISTS cap_diagnostics AFTER INSERT ON diagnostics
 BEGIN DELETE FROM diagnostics WHERE seq<=NEW.seq-256; END;`)
	if err != nil {
		db.Close()
		return nil, err
	}
	// A nullable column keeps pre-2.5.1 observations intact. Another process
	// may finish upgrading this same ledger between the check and ALTER.
	const check = "SELECT count(*) FROM pragma_table_info('diagnostics') WHERE name='connect_timing'"
	var present int
	if err = db.QueryRow(check).Scan(&present); err == nil && present == 0 {
		_, err = db.Exec("ALTER TABLE diagnostics ADD COLUMN connect_timing TEXT")
		if err != nil && db.QueryRow(check).Scan(&present) == nil && present == 1 {
			err = nil
		}
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &ledger{db}, nil
}
func dbFailure() Result {
	return Fail("storage_failure", "ledger", "检查本地数据库，恢复后先查任务记录。")
}

const taskQuery = "SELECT COALESCE((SELECT result FROM task_reviews WHERE task_id=tasks.id),result) FROM tasks WHERE "

// Historical IDs included the browser slot. Compare the same verified
// account across configured, connected and retired slots, including v2.
func (s *Service) siblingSlots(slot string) (map[string]bool, error) {
	name, _, _ := strings.Cut(slot, ":")
	slots := map[string]bool{name: true}
	add := func(other string) {
		if strings.HasPrefix(other, name+":") {
			slots[other] = true
		}
	}
	s.sessions.Range(func(k, _ any) bool { add(k.(string)); return true })
	rows, err := s.store.Query("SELECT platform FROM connected_platforms UNION SELECT json_extract(result,'$.platform') FROM tasks WHERE length(id)=64 AND intent NOT LIKE 'alias:%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v sql.NullString
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		add(v.String)
	}
	delete(slots, slot)
	return slots, rows.Err()
}

// Alias rows use v2's tasks table so rollback sees the same keys and IDs.
func (l *ledger) reserveIntent(f Fingerprint, r Result) (Result, bool) {
	tx, err := l.Begin()
	if err != nil {
		return dbFailure(), false
	}
	defer tx.Rollback()
	ids := append([]string{f.ID}, f.Equivalent...)
	keys := append([]string{f.Key}, f.OtherKeys...)
	candidates, _ := json.Marshal(ids)
	bindings, _ := json.Marshal(keys)
	var owner string
	err = tx.QueryRow(`SELECT json_extract(result,'$.task_id') FROM tasks WHERE
 id IN (SELECT value FROM json_each(?1)) OR id IN
 (SELECT task_id FROM pending_guards WHERE fingerprint IN (SELECT value FROM json_each(?1))) LIMIT 1`, string(candidates)).Scan(&owner)
	fresh := errors.Is(err, sql.ErrNoRows)
	if err != nil && !fresh {
		return dbFailure(), false
	}
	var conflict bool
	if tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks WHERE intent IN
 (SELECT value FROM json_each(?)) AND json_extract(result,'$.task_id') IS NOT ?)`, string(bindings), owner).Scan(&conflict) != nil {
		return dbFailure(), false
	}
	if conflict {
		return Fail("key_conflict", "ledger", "幂等键已用于其他内容。"), false
	}
	var raw []byte
	if fresh {
		owner = f.ID
		raw, _ = json.Marshal(r)
		if _, err = tx.Exec("INSERT INTO tasks VALUES(?,?,?)", owner, f.Key, raw); err != nil {
			return dbFailure(), false
		}
		if _, err = tx.Exec("INSERT INTO pending_guards VALUES(?,?)", owner, owner); err != nil {
			return dbFailure(), false
		}
	} else {
		r = Result{}
		if tx.QueryRow(taskQuery+"id=?", owner).Scan(&raw) != nil || json.Unmarshal(raw, &r) != nil || r.ID != owner {
			return dbFailure(), false
		}
		r.Reused = true
	}
	// Bind newly observed keys and spelling variants even on a replay.
	for _, k := range keys {
		if fresh && k == f.Key {
			continue
		}
		if _, err = tx.Exec("INSERT INTO tasks VALUES(?,?,?) ON CONFLICT(intent) DO NOTHING", "key:"+owner+":"+k, k, raw); err != nil {
			return dbFailure(), false
		}
	}
	for _, id := range ids {
		if id == owner {
			continue
		}
		if _, err = tx.Exec("INSERT INTO tasks VALUES(?,?,?) ON CONFLICT(id) DO NOTHING", id, aliasKey(owner, id), raw); err != nil {
			return dbFailure(), false
		}
	}
	if tx.Commit() != nil {
		return dbFailure(), false
	}
	return r, fresh
}
func aliasKey(id, alt string) string { return "alias:" + id + ":" + alt }

func (l *ledger) complete(r Result) bool {
	tx, err := l.Begin()
	if err != nil {
		return false
	}
	defer tx.Rollback()
	raw, _ := json.Marshal(r)
	res, err := tx.Exec("UPDATE tasks SET result=? WHERE id=?", raw, r.ID)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return false
	}
	if _, err = tx.Exec("UPDATE tasks SET result=? WHERE id GLOB ? OR intent GLOB ?", raw, "key:"+r.ID+":*", aliasKey(r.ID, "*")); err != nil {
		return false
	}
	if _, err = tx.Exec("DELETE FROM pending_guards WHERE task_id=?", r.ID); err != nil {
		return false
	}
	return tx.Commit() == nil
}
func (l *ledger) releaseReservation(id string) bool {
	tx, err := l.Begin()
	if err != nil {
		return false
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM pending_guards WHERE task_id=?", id); err != nil {
		return false
	}
	if _, err = tx.Exec("DELETE FROM tasks WHERE id=? OR id GLOB ? OR intent GLOB ?", id, "key:"+id+":*", aliasKey(id, "*")); err != nil {
		return false
	}
	return tx.Commit() == nil
}
func (l *ledger) status(id string) Result {
	if len(id) == 64 {
		var raw []byte
		err := l.QueryRow(taskQuery+"id=?", id).Scan(&raw)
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
	rows, err := l.Query("SELECT platform,cooldown_until,last_write,last_search FROM risk_states")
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
		`INSERT INTO risk_states(platform,cooldown_until,last_write,last_search)
		 VALUES(?,?,?,?)
		 ON CONFLICT(platform) DO UPDATE SET
		   cooldown_until=excluded.cooldown_until,
		   last_write=excluded.last_write,
		   last_search=excluded.last_search`,
		platform,
		timeToUnixMilli(st.cooldownUntil),
		timeToUnixMilli(st.lastWrite),
		timeToUnixMilli(st.lastRead),
	)
}
