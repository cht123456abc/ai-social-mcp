package social

import "time"

const (
	usageWindow         = 30 * 24 * time.Hour
	suggestionThreshold = 3
)

// Keep labels independent of user wording. Never persist free-form intent or page text.
func validBusiness(name string) bool {
	// Existing clients retain their original rows and identifiers. New
	// categories use the exact same constrained names as compiled capabilities.
	if len(name) <= 64 && actionID.MatchString(name) {
		return true
	}
	switch name {
	case "channel_analytics", "list_feeds", "get_feed_detail", "search_feeds", "get_note_stats",
		"list_comments", "list_notifications", "get_my_profile", "publish_content", "publish_with_video",
		"edit_post", "delete_post", "like_feed", "favorite_feed", "post_comment_to_feed", "reply_comment_in_feed":
		return true
	}
	return false
}

// Counting is advisory: a storage failure must not turn a successful close into a failure.
func (s *Service) recordBusiness(d Session, c Command, result *Result) {
	name := c.Browser.Business
	op := name
	if name == "channel_analytics" {
		op = "get_creator_stats"
	}
	if _, covered := s.platform(c.Platform).find(name); covered || s.covers(d, c.Platform, op) {
		return
	}
	count, err := s.store.completeBusiness(c.Platform, name, c.Key, time.Now())
	if err == nil && count >= suggestionThreshold {
		result.Data["evolution"] = map[string]any{"action": name, "count": count, "suggest": true}
	}
}

// Take the SQLite write lock before counting so concurrent sessions share one prompt.
func (l *ledger) completeBusiness(platform, name, key string, now time.Time) (int, error) {
	tx, err := l.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	cutoff := now.Add(-usageWindow).Unix()
	if _, err := tx.Exec("DELETE FROM browser_usage WHERE completed <= ? AND (declined IS NULL OR declined <= ?)", cutoff, cutoff); err != nil {
		return 0, err
	}
	var taskKey any
	if key != "" {
		taskKey = Digest(key)
	}
	insert, err := tx.Exec(`INSERT INTO browser_usage(platform,business,completed,task_key)
		VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, platform, name, now.Unix(), taskKey)
	if err != nil {
		return 0, err
	}
	if n, err := insert.RowsAffected(); err != nil || n == 0 {
		return 0, err
	}
	var count int
	var muted bool
	err = tx.QueryRow(`SELECT count(*) FILTER (WHERE completed > ?),
		max(coalesce(prompted,0)) > ? OR max(coalesce(declined,0)) > ?
		FROM browser_usage WHERE platform=? AND business=?`,
		cutoff, cutoff, cutoff, platform, name).Scan(&count, &muted)
	if err != nil {
		return 0, err
	}
	if muted {
		return 0, tx.Commit()
	}
	if count >= suggestionThreshold {
		id, err := insert.LastInsertId()
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec("UPDATE browser_usage SET prompted=? WHERE rowid=?", now.Unix(), id); err != nil {
			return 0, err
		}
	}
	return count, tx.Commit()
}

// Declining is local, even when the browser is already closed.
func (s *Service) DeclineSuggestion(platform, name string) Result {
	// The prompt may predate removal or disabling of its platform. Authorize
	// only the existing local prompt without allocating a browser session.
	if platform == "" || !validBusiness(name) {
		return Fail("invalid_input", "validate", "请传原提示的 platform 和 business。")
	}
	now := time.Now()
	result, err := s.store.Exec(`UPDATE browser_usage SET declined=coalesce(declined,?)
		WHERE platform=? AND business=? AND prompted>?`, now.Unix(), platform, name, now.Add(-usageWindow).Unix())
	if err != nil {
		return dbFailure()
	}
	if affected, err := result.RowsAffected(); err != nil {
		return dbFailure()
	} else if affected == 0 {
		return Fail("invalid_input", "validate", "未找到对应的近期提示。")
	}
	return Success()
}
