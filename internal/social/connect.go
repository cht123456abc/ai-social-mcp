package social

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Connector owns one entire interactive call. Never hold a DB transaction
// while the user is logging in, or block unrelated accounts.
type Connector interface {
	Session
	Connect(ctx context.Context, home string, allowReuse bool) Result
}

// SetBrowserFactory is installed once at startup. Built-ins and configured
// profiles always take precedence over the local registry.
func (s *Service) SetBrowserFactory(f func(string, string) Connector) { s.newBrowser = f }

// HasProfileOrigin reports an exact local binding, including an interrupted
// connection that has already initialized the browser directory.
func (s *Service) HasProfileOrigin(slot, home string) bool {
	var bound bool
	return s.store.QueryRow("SELECT EXISTS(SELECT 1 FROM connected_platforms WHERE platform=? AND home=?)", slot, home).Scan(&bound) == nil && bound
}

func (s *Service) session(name string) Session {
	if d := s.sessions[name]; d != nil || s.newBrowser == nil {
		return d
	}
	if d, ok := s.dynamic.Load(name); ok {
		return d.(Session)
	}
	var home string
	if s.store.QueryRow("SELECT home FROM connected_platforms WHERE platform=? AND ready=1", name).Scan(&home) != nil {
		return nil
	}
	d := s.newBrowser(name, home)
	if d == nil {
		return nil
	}
	entry, _ := s.dynamic.LoadOrStore(name, d)
	return entry.(Session)
}

// ConnectedPlatforms lists the confirmed slots for static discovery.
func (s *Service) ConnectedPlatforms(ctx context.Context) []string {
	rows, err := s.store.QueryContext(ctx, "SELECT platform FROM connected_platforms WHERE ready=1 ORDER BY platform")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			names = append(names, name)
		}
	}
	return names
}

// Connect receives a validated slug and canonical HTTPS origin from the MCP
// handler. A short lease serializes interactive setup across processes.
func (s *Service) Connect(ctx context.Context, name, home string, relogin bool) (out Result) {
	start := time.Now()
	defer func() {
		out = guidance(out)
		out.Platform, out.Action, out.AdapterVersion = name, "connect", Version
		out.Source = name + "-browser"
		if out.Data == nil {
			out.Data = map[string]any{}
		}
		ms := time.Since(start).Milliseconds()
		wait, _ := out.Data["wait_ms"].(int64)
		out.Data["elapsed_ms"], out.Data["wait_ms"], out.Data["active_ms"] = ms, wait, ms-wait
		out.Data["started_at_ms"] = start.UnixMilli()
		s.store.record(name, "connect", out.Source, out, ms)
		delete(out.Data, "started_at_ms")
	}()
	if s.newBrowser == nil && s.sessions[name] == nil {
		return Unsupported()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if r := s.guard.Before(ctx, name, "connect"); r.Code != "" {
		return r
	}
	if relogin && home != "" {
		return Fail("invalid_input", "connect", "重新登录只使用已登记的官网，请省略 url。")
	}
	p := s.platform(name)
	platform, _, _ := strings.Cut(name, ":")
	if home == "" {
		home = p.Home
	}
	if home == "" {
		err := s.store.QueryRowContext(ctx, `SELECT home FROM connected_platforms
 WHERE ready=1 AND (platform=? OR substr(platform,1,length(?))=?)
 ORDER BY platform=? DESC LIMIT 1`, platform, platform+":", platform+":", name).Scan(&home)
		if errors.Is(err, sql.ErrNoRows) {
			return Fail("invalid_input", "connect", "首次接入请补充 url（官方 HTTPS 首页，仅域名）。")
		}
		if err != nil {
			return dbFailure()
		}
	}
	if p.Home != "" && home != p.Home {
		return Fail("platform_conflict", "connect", "官网与编译来源不同，请核对登记。")
	}
	if p.Name != "" {
		if r := s.checkHome(ctx, p, name); r.Code != "" {
			return r
		}
	}
	d := s.session(name)
	if d == nil && s.newBrowser != nil {
		d = s.newBrowser(name, home)
	}
	driver, ok := d.(Connector)
	if !ok {
		return Unsupported()
	}
	now := time.Now().UnixMilli()
	lease := now + int64(6*time.Minute/time.Millisecond)
	var registered bool
	const differentHome = `SELECT 1 FROM connected_platforms WHERE
 (platform=? OR substr(platform,1,length(?))=?) AND home<>?`
	err := s.store.QueryRowContext(ctx, `INSERT INTO connected_platforms(platform,home,busy_until)
 SELECT ?,?,? WHERE NOT EXISTS (`+differentHome+`)
 ON CONFLICT(platform) DO UPDATE SET busy_until=excluded.busy_until,home=excluded.home
 WHERE busy_until<=? RETURNING ready`, name, home, lease, platform, platform+":", platform+":", home, now).Scan(&registered)
	if err != nil && ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Fail("timeout", "connect", "接入等待超时，请勿自动重试。")
		}
		return Fail("call_cancelled", "connect", "接入调用已中断，请勿自动重试。")
	}
	if errors.Is(err, sql.ErrNoRows) {
		var conflict bool
		if s.store.QueryRow("SELECT EXISTS("+differentHome+")", platform, platform+":", platform+":", home).Scan(&conflict) == nil && conflict {
			return Fail("platform_conflict", "connect", "平台已绑定其他官网，请停止并核对平台标识和域名。")
		}
		return Fail("busy", "connect", "该平台正在接入，请勿重复启动。")
	}
	if err != nil {
		return dbFailure()
	}
	defer func() {
		if recover() != nil {
			out = Fail("browser_unavailable", "connect", "浏览器意外关闭。")
		}
		metrics := out.Data
		if out.State == "ok" && metrics["connected"] != true {
			out = Fail("unconfirmed", "connect", "未确认接入完成。")
		}
		if ctx.Err() != nil {
			stage := out.Stage
			if stage == "" {
				stage = "connect"
			}
			out = Fail("call_cancelled", stage, "接入调用已中断，请勿自动重试。")
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				out = Fail("timeout", stage, "接入等待超时，请勿自动重试。")
			}
		}
		// A failed first attempt must never publish the platform. Preserve an
		// existing registration if setup is interrupted.
		res, err := s.store.Exec("UPDATE connected_platforms SET busy_until=0,ready=MAX(ready,?) WHERE platform=? AND busy_until=?", out.State == "ok", name, lease)
		if err != nil {
			out = dbFailure()
		} else if n, _ := res.RowsAffected(); n != 1 {
			out = dbFailure()
		}
		if out.Code != "" && metrics != nil {
			delete(metrics, "connected")
			delete(metrics, "reused")
			out.Data = metrics
		}
		s.guard.After(name, "connect", out)
	}()
	return driver.Connect(ctx, home, registered && !relogin)
}
