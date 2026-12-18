package xiaohongshu

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const (
	urlCreatorAccount  = "https://creator.xiaohongshu.com/statistics/account"
	urlCreatorAnalysis = "https://creator.xiaohongshu.com/statistics/data-analysis"
	urlCreatorFans     = "https://creator.xiaohongshu.com/statistics/fans-data"
	urlCreatorNote     = "https://creator.xiaohongshu.com/statistics/note-detail?noteId="

	apiAccountBase     = "/api/galaxy/v2/creator/datacenter/account/base"
	apiAccountSource   = "/api/galaxy/v2/creator/datacenter/audience/source/account"
	apiNoteList        = "/api/galaxy/creator/datacenter/note/analyze/list"
	apiFansOverall     = "/api/galaxy/creator/data/fans/overall_new"
	apiActiveFans      = "/api/galaxy/creator/data/active_fans_new"
	apiNoteBase        = "/api/galaxy/creator/datacenter/note/base"
	apiNoteSource      = "/api/galaxy/creator/datacenter/note/audience/source"
	apiNoteAudience    = "/api/galaxy/creator/datacenter/note/audience/source/detail"
	apiStatsPermission = "/api/galaxy/creator/datacenter/permission/query"
)

var cstZone = time.FixedZone("CST", 8*3600)

type creatorStats struct {
	Period     string                     `json:"period"`
	Overview   map[string]json.RawMessage `json:"overview"`
	Change     map[string]json.RawMessage `json:"change_percent"`
	Daily      []map[string]any           `json:"daily"`
	Sources    map[string]float64         `json:"sources_percent"`
	NotesTotal int                        `json:"notes_total"`
	Notes      []creatorNoteRow           `json:"notes"`
	Fans       map[string]json.RawMessage `json:"fans"`
	FansDaily  []map[string]any           `json:"fans_daily"`
	ActiveFans []activeFan                `json:"active_fans"`
}

type creatorNoteRow struct {
	NoteID         string  `json:"note_id"`
	Title          string  `json:"title"`
	PostTime       string  `json:"post_time"`
	Impressions    int     `json:"曝光"`
	Views          int     `json:"观看"`
	CoverClickRate float64 `json:"封面点击率(%)"`
	Likes          int     `json:"点赞"`
	Comments       int     `json:"评论"`
	Collects       int     `json:"收藏"`
	NewFans        int     `json:"涨粉"`
	Shares         int     `json:"分享"`
	ViewTimeAvg    float64 `json:"人均观看时长(秒)"`
	Danmaku        int     `json:"弹幕"`
}

type activeFan struct {
	UserID       string `json:"user_id"`
	Nickname     string `json:"nickname"`
	Interactions int    `json:"互动次数"`
}

type noteStats struct {
	NoteID    string                     `json:"note_id"`
	Title     string                     `json:"title"`
	Type      string                     `json:"type"`
	PostTime  string                     `json:"post_time"`
	Topics    []string                   `json:"topics"`
	UpdatedAt string                     `json:"data_updated_at"`
	Core      map[string]json.RawMessage `json:"core"`
	FansShare map[string]json.RawMessage `json:"fans_share_percent"`
	FansOnly  map[string]json.RawMessage `json:"fans_only"`
	Compare   []noteCompare              `json:"compare_with_similar"`
	Daily     []map[string]any           `json:"daily"`
	Hourly    []map[string]any           `json:"hourly"`
	Sources   noteAudience               `json:"sources"`
	Audience  noteAudience               `json:"audience"`
}

type noteCompare struct {
	Metric  string  `json:"metric"`
	Value   float64 `json:"value"`
	Median  float64 `json:"median"`
	Summary string  `json:"summary"`
	Level   string  `json:"level"`
}

type noteAudience struct {
	NoData   bool            `json:"no_data"`
	Tip      string          `json:"no_data_tip_msg,omitempty"`
	Source   json.RawMessage `json:"source,omitempty"`
	Gender   json.RawMessage `json:"gender,omitempty"`
	Age      json.RawMessage `json:"age,omitempty"`
	City     json.RawMessage `json:"city,omitempty"`
	Interest json.RawMessage `json:"interest,omitempty"`
}

type statsMetric struct {
	key, label, change string
}

var (
	accountMetrics = []statsMetric{
		{"impl_count", "曝光", "impl_count_rate"},
		{"view_count", "观看", "view_count_rate"},
		{"cover_click_rate", "封面点击率(%)", "cover_click_cycle_rate"},
		{"avg_view_time", "平均观看时长(秒)", "avg_view_time_rate"},
		{"video_full_view_rate", "视频完播率(%)", "video_full_view_cycle_rate"},
		{"like_count", "点赞", "like_count_rate"},
		{"collect_count", "收藏", "collect_count_rate"},
		{"comment_count", "评论", "comment_count_rate"},
		{"share_count", "分享", "share_count_rate"},
		{"danmaku_count", "弹幕", "danmaku_count_rate"},
		{"home_view_count", "主页访客", "home_view_count_rate"},
		{"net_rise_fans_count", "净涨粉", "net_rise_fans_count_rate"},
		{"rise_fans_count", "新增关注", "rise_fans_count_rate"},
		{"loss_fans_count", "取消关注", "loss_fans_count_rate"},
		{"publish_note_num", "发布笔记", "publish_note_num_rate"},
	}
	accountDailyMetrics = []statsMetric{
		{key: "impl_count_list", label: "曝光"},
		{key: "view_list", label: "观看"},
		{key: "cover_click_rate_list", label: "封面点击率(%)"},
		{key: "like_list", label: "点赞"},
		{key: "collect_list", label: "收藏"},
		{key: "comment_list", label: "评论"},
		{key: "share_list", label: "分享"},
		{key: "home_view_list", label: "主页访客"},
		{key: "net_rise_fans_count_list", label: "净涨粉"},
	}
	fansMetrics = []statsMetric{
		{key: "fans_count", label: "总粉丝数"},
		{key: "rise_fans_count", label: "新增粉丝数"},
		{key: "leave_fans_count", label: "流失粉丝数"},
	}
	fansDailyMetrics = []statsMetric{
		{key: "fans_list", label: "总粉丝数"},
		{key: "rise_fans_list", label: "新增粉丝数"},
		{key: "leave_fans_list", label: "流失粉丝数"},
	}
	noteCoreMetrics = []statsMetric{
		{key: "impl_count", label: "曝光"},
		{key: "view_count", label: "观看"},
		{key: "cover_click_rate", label: "封面点击率(%)"},
		{key: "view_time_avg", label: "平均观看时长(秒)"},
		{key: "full_view_rate", label: "完播率(%)"},
		{key: "finish5s_rate", label: "5秒完播率(%)"},
		{key: "exit_view2s_rate", label: "2秒退出率(%)"},
		{key: "interaction_rate", label: "互动率(%)"},
		{key: "rise_fans_count", label: "涨粉"},
		{key: "like_count", label: "点赞"},
		{key: "comment_count", label: "评论"},
		{key: "collect_count", label: "收藏"},
		{key: "share_count", label: "分享"},
		{key: "danmaku_count", label: "弹幕"},
	}
	noteFansShareMetrics = []statsMetric{
		{key: "impl_count_rate_with_fans", label: "曝光"},
		{key: "view_rate_with_fans", label: "观看"},
		{key: "like_rate_with_fans", label: "点赞"},
		{key: "comment_rate_with_fans", label: "评论"},
		{key: "collect_rate_with_fans", label: "收藏"},
		{key: "share_rate_with_fans", label: "分享"},
	}
	noteFansOnlyMetrics = []statsMetric{
		{key: "cover_click_rate_with_fans", label: "封面点击率(%)"},
		{key: "view_time_avg_with_fans", label: "平均观看时长(秒)"},
	}
	noteSeriesMetrics = []statsMetric{
		{key: "imp_list", label: "曝光"},
		{key: "view_list", label: "观看"},
		{key: "like_list", label: "点赞"},
		{key: "comment_list", label: "评论"},
		{key: "collect_list", label: "收藏"},
		{key: "share_list", label: "分享"},
		{key: "rise_fans_list", label: "涨粉"},
	}
	compareLabels = map[string]string{
		"clickRate":      "封面点击率",
		"fullViewRate":   "完播率",
		"fullView5sRate": "5秒完播率",
		"viewTimeAvg":    "平均观看时长(秒)",
		"interactRate":   "互动率",
		"noteEngage":     "互动数",
	}
)

func getCreatorStats(ctx context.Context, page *rod.Page, days int) (*creatorStats, error) {
	period := "seven"
	if days == 30 {
		period = "thirty"
	} else if days != 0 && days != 7 {
		return nil, fmt.Errorf("unsupported days %d", days)
	}
	bodies := map[string][]byte{}
	for _, step := range []struct {
		url   string
		paths []string
	}{
		{urlCreatorAccount, []string{apiAccountBase, apiAccountSource}},
		{urlCreatorAnalysis, []string{apiNoteList}},
		{urlCreatorFans, []string{apiFansOverall, apiActiveFans}},
	} {
		got, err := captureCreatorAPIs(ctx, page, step.url, step.paths...)
		if err != nil {
			return nil, err
		}
		maps.Copy(bodies, got)
	}
	return buildCreatorStats(period, bodies)
}

func getNoteStats(ctx context.Context, page *rod.Page, noteID string) (*noteStats, error) {
	noteID = strings.TrimSpace(noteID)
	if noteID == "" {
		return nil, fmt.Errorf("empty note_id")
	}
	bodies, err := captureCreatorAPIs(ctx, page, urlCreatorNote+url.QueryEscape(noteID),
		apiNoteBase, apiNoteSource, apiNoteAudience)
	if err != nil {
		return nil, err
	}
	return buildNoteStats(bodies)
}

type statsResponse struct {
	path string
	body []byte
	err  error
}

func captureCreatorAPIs(ctx context.Context, page *rod.Page, pageURL string, paths ...string) (map[string][]byte, error) {
	page = page.Context(ctx)
	pg := page.Timeout(60 * time.Second)
	defer pg.CancelTimeout()

	if err := (proto.NetworkEnable{}).Call(pg); err != nil {
		return nil, err
	}
	got, stop := watchCreatorAPIs(pg, append([]string{apiStatsPermission}, paths...))
	defer stop()

	if err := pg.Navigate(pageURL); err != nil {
		return nil, err
	}

	bodies := make(map[string][]byte, len(paths))
	type reqFail struct {
		err        error
		retryUntil time.Time
	}
	failures := map[string]reqFail{}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for len(bodies) < len(paths) {
		select {
		case r := <-got:
			if r.path == apiStatsPermission {
				if r.err == nil {
					if err := parseStatsPermission(r.body); err != nil {
						return nil, err
					}
				}
				continue
			}
			if r.err != nil {
				if _, ok := bodies[r.path]; !ok && failures[r.path].err == nil {
					failures[r.path] = reqFail{err: r.err, retryUntil: time.Now().Add(time.Second)}
				}
				continue
			}
			delete(failures, r.path)
			bodies[r.path] = r.body
		case now := <-ticker.C:
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if blocked := checkPageBlocked(pg); blocked != nil {
				return nil, blocked
			}
			if err := checkStatsPermissionPage(pg); err != nil {
				return nil, err
			}
			for _, path := range paths {
				if f, failed := failures[path]; failed && !now.Before(f.retryUntil) {
					if onCreatorLogin(pg) {
						return nil, errLoginRequired
					}
					return nil, f.err
				}
			}
		case <-pg.GetContext().Done():
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if onCreatorLogin(page) {
				return nil, errLoginRequired
			}
			return nil, fmt.Errorf("timed out waiting for stats on %s", pageURL)
		}
	}
	return bodies, ctx.Err()
}

func watchCreatorAPIs(page *rod.Page, paths []string) (<-chan statsResponse, func()) {
	p, cancel := page.WithCancel()
	ch := make(chan statsResponse, 32)
	reqs := map[proto.NetworkRequestID]string{}
	send := func(r statsResponse) {
		select {
		case ch <- r:
		case <-p.GetContext().Done():
		}
	}
	wait := p.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		path := matchCreatorAPI(e.Request.URL, paths)
		if path == "" || e.Request.Method == "OPTIONS" {
			delete(reqs, e.RequestID)
			return
		}
		reqs[e.RequestID] = path
	}, func(e *proto.NetworkResponseReceived) {
		if path := reqs[e.RequestID]; path != "" && e.Response.Status != 200 {
			delete(reqs, e.RequestID)
			send(statsResponse{path: path, err: fmt.Errorf("HTTP %d", e.Response.Status)})
		}
	}, func(e *proto.NetworkLoadingFinished) {
		if path := reqs[e.RequestID]; path != "" {
			delete(reqs, e.RequestID)
			resp, err := (proto.NetworkGetResponseBody{RequestID: e.RequestID}).Call(p)
			if err != nil {
				send(statsResponse{path: path, err: err})
				return
			}
			body := []byte(resp.Body)
			if resp.Base64Encoded {
				body, err = base64.StdEncoding.DecodeString(resp.Body)
			}
			send(statsResponse{path: path, body: body, err: err})
		}
	}, func(e *proto.NetworkLoadingFailed) {
		if path := reqs[e.RequestID]; path != "" {
			delete(reqs, e.RequestID)
			send(statsResponse{path: path, err: fmt.Errorf("failed: %s", e.ErrorText)})
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait()
	}()
	return ch, func() { cancel(); <-done }
}

func matchCreatorAPI(raw string, paths []string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != creatorHost || !slices.Contains(paths, u.Path) {
		return ""
	}
	return u.Path
}

func onCreatorLogin(page *rod.Page) bool {
	return browser.CheckRoute(page) == browser.RouteLogin
}

func parseStatsPermission(body []byte) error {
	var perm struct {
		Status int    `json:"status"`
		Tip    string `json:"tip_msg"`
	}
	if apiData(body, apiStatsPermission, &perm) != nil {
		return nil
	}
	switch perm.Status {
	case 1:
		return errStatsPermPending
	case 2:
		return nil
	default:
		return statsPermError(perm.Tip)
	}
}

func checkStatsPermissionPage(page *rod.Page) error {
	ok, body, err := page.Has("body")
	if err != nil || !ok {
		return nil
	}
	text, err := body.Text()
	if err != nil || !strings.Contains(text, "暂无访问权限") {
		return nil
	}
	return statsPermError(text)
}

func statsPermError(msg string) error {
	switch {
	case strings.Contains(msg, "数据权限申请中"), strings.Contains(msg, "已为您申请数据权限"):
		return errStatsPermPending
	case strings.Contains(msg, "未开通数据权限"):
		return errStatsPermRequired
	}
	return nil
}

func apiData(body []byte, path string, v any) error {
	var env struct {
		Success bool            `json:"success"`
		Msg     string          `json:"msg"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	if !env.Success {
		return fmt.Errorf("%s failed: %s", path, env.Msg)
	}
	return json.Unmarshal(env.Data, v)
}

func apiPeriodData(body []byte, path, period string, v any) error {
	var periods map[string]json.RawMessage
	if err := apiData(body, path, &periods); err != nil {
		return err
	}
	data := periods[period]
	if len(data) == 0 || string(data) == "null" {
		return fmt.Errorf("%s missing period %s", path, period)
	}
	return json.Unmarshal(data, v)
}

func buildCreatorStats(period string, bodies map[string][]byte) (*creatorStats, error) {
	var acc map[string]json.RawMessage
	if err := apiPeriodData(bodies[apiAccountBase], apiAccountBase, period, &acc); err != nil {
		return nil, err
	}
	var begin, end int64
	if json.Unmarshal(acc["begin_time"], &begin) != nil || json.Unmarshal(acc["end_time"], &end) != nil || begin <= 0 || end < begin {
		return nil, fmt.Errorf("%s invalid period range", apiAccountBase)
	}
	var sourceItems []struct {
		Title string  `json:"title"`
		Value float64 `json:"value"`
	}
	if err := apiPeriodData(bodies[apiAccountSource], apiAccountSource, period, &sourceItems); err != nil {
		return nil, err
	}
	var noteList struct {
		Total int `json:"total"`
		Notes []struct {
			ID             string  `json:"id"`
			Title          string  `json:"title"`
			PostTime       int64   `json:"post_time"`
			Impressions    int     `json:"imp_count"`
			Views          int     `json:"read_count"`
			CoverClickRate float64 `json:"coverClickRate"`
			Likes          int     `json:"like_count"`
			Comments       int     `json:"comment_count"`
			Collects       int     `json:"fav_count"`
			NewFans        int     `json:"increase_fans_count"`
			Shares         int     `json:"share_count"`
			ViewTimeAvg    float64 `json:"view_time_avg"`
			Danmaku        int     `json:"danmaku_count"`
		} `json:"note_infos"`
	}
	if err := apiData(bodies[apiNoteList], apiNoteList, &noteList); err != nil {
		return nil, err
	}
	var fansPeriod map[string]json.RawMessage
	if err := apiPeriodData(bodies[apiFansOverall], apiFansOverall, period, &fansPeriod); err != nil {
		return nil, err
	}
	var activeItems []struct {
		UserID string `json:"user_id"`
		Name   string `json:"name"`
		Count  int    `json:"count"`
	}
	if err := apiPeriodData(bodies[apiActiveFans], apiActiveFans, period, &activeItems); err != nil {
		return nil, err
	}

	stats := &creatorStats{
		Period:     formatMs(begin, time.DateOnly) + " 至 " + formatMs(end, time.DateOnly),
		Overview:   pickMetrics(acc, accountMetrics),
		Change:     map[string]json.RawMessage{},
		Daily:      buildSeries(acc, accountDailyMetrics, time.DateOnly),
		Sources:    map[string]float64{},
		NotesTotal: noteList.Total,
		Notes:      []creatorNoteRow{},
		Fans:       pickMetrics(fansPeriod, fansMetrics),
		FansDaily:  buildSeries(fansPeriod, fansDailyMetrics, time.DateOnly),
		ActiveFans: []activeFan{},
	}
	for _, m := range accountMetrics {
		if string(acc[m.change+"_display"]) == "true" {
			stats.Change[m.label] = acc[m.change]
		}
	}
	for _, s := range sourceItems {
		stats.Sources[s.Title] = s.Value
	}
	for _, n := range noteList.Notes {
		stats.Notes = append(stats.Notes, creatorNoteRow{
			NoteID:         n.ID,
			Title:          n.Title,
			PostTime:       formatMs(n.PostTime, "2006-01-02 15:04"),
			Impressions:    n.Impressions,
			Views:          n.Views,
			CoverClickRate: math.Round(n.CoverClickRate*1000) / 10,
			Likes:          n.Likes,
			Comments:       n.Comments,
			Collects:       n.Collects,
			NewFans:        n.NewFans,
			Shares:         n.Shares,
			ViewTimeAvg:    n.ViewTimeAvg,
			Danmaku:        n.Danmaku,
		})
	}
	for _, f := range activeItems {
		stats.ActiveFans = append(stats.ActiveFans, activeFan{UserID: f.UserID, Nickname: f.Name, Interactions: f.Count})
	}
	return stats, nil
}

func buildNoteStats(bodies map[string][]byte) (*noteStats, error) {
	var base map[string]json.RawMessage
	if err := apiData(bodies[apiNoteBase], apiNoteBase, &base); err != nil {
		return nil, err
	}
	var info struct {
		ID       string `json:"id"`
		Desc     string `json:"desc"`
		Type     string `json:"type"`
		PostTime int64  `json:"post_time"`
		Tags     []struct {
			Name string `json:"name"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(base["note_info"], &info); err != nil || info.ID == "" {
		return nil, fmt.Errorf("invalid note_info")
	}
	var compare []struct {
		Quota   string  `json:"quota"`
		Count   float64 `json:"count"`
		Median  float64 `json:"median"`
		Summary string  `json:"summary"`
		Level   string  `json:"special_display_v2"`
	}
	_ = json.Unmarshal(base["analyse_infos"], &compare)
	var day, hour map[string]json.RawMessage
	_ = json.Unmarshal(base["day"], &day)
	_ = json.Unmarshal(base["hour"], &hour)
	var updated int64
	_ = json.Unmarshal(base["data_last_update_time"], &updated)

	stats := &noteStats{
		NoteID:    info.ID,
		Title:     info.Desc,
		Type:      info.Type,
		PostTime:  formatMs(info.PostTime, "2006-01-02 15:04"),
		Topics:    []string{},
		UpdatedAt: formatMs(updated, "2006-01-02 15:04"),
		Core:      pickMetrics(base, noteCoreMetrics),
		FansShare: pickMetrics(base, noteFansShareMetrics),
		FansOnly:  pickMetrics(base, noteFansOnlyMetrics),
		Compare:   []noteCompare{},
		Daily:     buildSeries(day, noteSeriesMetrics, time.DateOnly),
		Hourly:    buildSeries(hour, noteSeriesMetrics, "2006-01-02 15:04"),
	}
	for _, t := range info.Tags {
		stats.Topics = append(stats.Topics, t.Name)
	}
	for _, c := range compare {
		label := compareLabels[c.Quota]
		if label == "" {
			label = c.Quota
		}
		stats.Compare = append(stats.Compare, noteCompare{Metric: label, Value: c.Count, Median: c.Median, Summary: c.Summary, Level: c.Level})
	}
	if err := apiData(bodies[apiNoteSource], apiNoteSource, &stats.Sources); err != nil {
		return nil, err
	}
	if err := apiData(bodies[apiNoteAudience], apiNoteAudience, &stats.Audience); err != nil {
		return nil, err
	}
	return stats, nil
}

func pickMetrics(src map[string]json.RawMessage, ms []statsMetric) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(ms))
	for _, m := range ms {
		if v, ok := src[m.key]; ok {
			out[m.label] = v
		}
	}
	return out
}

func buildSeries(src map[string]json.RawMessage, ms []statsMetric, layout string) []map[string]any {
	rows := map[int64]map[string]any{}
	for _, m := range ms {
		var points []struct {
			Date       int64   `json:"date"`
			Count      float64 `json:"count"`
			CountFloat float64 `json:"count_with_double"`
		}
		if json.Unmarshal(src[m.key], &points) != nil {
			continue
		}
		for _, pt := range points {
			row := rows[pt.Date]
			if row == nil {
				row = map[string]any{"time": formatMs(pt.Date, layout)}
				rows[pt.Date] = row
			}
			row[m.label] = pt.Count
			if pt.CountFloat != 0 {
				row[m.label] = pt.CountFloat
			}
		}
	}
	out := []map[string]any{}
	for _, d := range slices.Sorted(maps.Keys(rows)) {
		out = append(out, rows[d])
	}
	return out
}

func formatMs(ms int64, layout string) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).In(cstZone).Format(layout)
}
