package social

import "encoding/json"

// Only the frozen v2 tool surface needs a Command translation. New capabilities
// bind their own input directly. Never forward a write through this adapter.
func legacyReadOp(op string) bool {
	switch op {
	case "get_my_profile", "list_feeds", "search_feeds", "get_feed_detail", "get_note_stats", "get_creator_stats", "get_unread_count":
		return true
	}
	return false
}

func legacyArgs(c Command, action string) map[string]any {
	args := map[string]any{}
	switch c.Op {
	case "get_my_profile":
		if c.Tab != "" {
			args["tab"] = c.Tab
		}
	case "list_feeds":
		// v2 capped recommendations, but own-post lists allow larger pages.
		if action == "post.list" {
			c.Limit = min(c.Limit, 5)
		}
		args["limit"] = c.Limit
	case "get_feed_detail":
		args["feed_id"] = c.Feed
		if c.Brief {
			args["brief"] = true
		}
		if c.Limit != 0 {
			args["limit"] = c.Limit
		}
	case "search_feeds":
		args["keyword"] = c.Keyword
		if c.Filters != (Filters{}) {
			raw, _ := json.Marshal(c.Filters)
			var filters map[string]any
			_ = json.Unmarshal(raw, &filters)
			args["filters"] = filters
		}
	case "get_note_stats":
		args["note_id"] = c.Feed
		if c.Days != 0 {
			args["days"] = c.Days
		}
	case "get_creator_stats":
		if c.Feed != "" {
			args["note_id"] = c.Feed
		}
		args["days"] = c.Days
	}
	return args
}

func (s *Service) legacyCapabilities(d Session, slot string, r Result) []string {
	actions := append(BrowserOps(), "release_session")
	if s.cdpEnabled {
		actions = append(actions, "browser_cdp")
	}
	for op := range LegacyOperations(d) {
		actions = append(actions, op)
	}
	for _, def := range s.platform(slot).Capabilities {
		if def.legacyOp != "" {
			actions = append(actions, def.legacyOp)
		}
		for _, op := range []string{"publish_content", "publish_with_video"} {
			if def.handles(op) {
				actions = append(actions, op)
			}
		}
	}
	writes, _ := r.Data["writes_enabled"].(bool)
	return FilterCapabilities(actions, r.Account != "", writes)
}
