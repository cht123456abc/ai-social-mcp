package xiaohongshu

import (
	"context"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

var profileID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// No action selectors or navigation plan. Bind one immutable video to two
// independently loaded inventories before allowing input on the manager.
func managerPolicy(business string, auth social.Authorization) social.PageCheck {
	if business != "video.delete" || len(auth.Files) != 0 || len(auth.Values) != 4 || !profileID.MatchString(auth.Values[3]) {
		return nil
	}
	id, title, published := auth.Values[0], auth.Values[1], auth.Values[2]
	if _, err := time.Parse("2006-01-02 15:04", published); err != nil || !profileID.MatchString(id) || !social.Valid(title, 300) {
		return nil
	}
	ownerID := auth.Values[3]
	var remaining map[string]string
	return func(ctx context.Context, page *rod.Page, action string) social.Result {
		verify := action == "verify"
		bad := social.Fail("unconfirmed", "inventory", "未核实完整列表、目标视频或其他笔记状态。")
		tab, err := page.Browser().Context(ctx).Page(proto.TargetCreateTarget{Background: true})
		if err != nil {
			return social.PageError()
		}
		defer tab.Close()
		profileTab := tab.Timeout(12 * time.Second)
		defer profileTab.CancelTimeout()
		if profileTab.Navigate(home+"user/profile/"+ownerID) != nil {
			return social.Fail("page_changed", "profile", "本人主页无法打开。")
		}
		profile, r := loadedProfile(profileTab, ownerID)
		if r.Code != "" {
			return r
		}
		// The public feed can omit displayTitle on direct navigation.
		// Bind the rendered title to the visible profile link instead.
		if !verify {
			err := profileTab.Wait(rod.Eval(`(path,title)=>[...document.querySelectorAll('a[href]')].filter(a=>
 a.origin===location.origin && a.pathname===path && a.getClientRects().length && a.checkVisibility({visibilityProperty:true,opacityProperty:true}) && a.innerText.trim()===title).length===1`, "/user/profile/"+ownerID+"/"+id, title))
			if err != nil {
				return social.Fail("unconfirmed", "profile_title", "无法核对本人主页的视频标题链接。")
			}
		}
		red := profile.ProfileRedID
		mismatch := social.Fail("account_mismatch", "manager", "本人主页与创作中心账号不符。")
		if red == "" || (auth.Account != ownerID && auth.Account != "小红书号："+red) {
			return mismatch
		}
		badge, err := creatorIdentity(tab, red)
		if err != nil {
			return mismatch
		}
		// The active document must still belong to this creator. Do not navigate
		// it during the check, as that would replace the Agent's current controls.
		if verify {
			if remaining == nil {
				return bad
			}
			// Re-read the management list in a fresh tab, independent of optimistic UI.
			page = tab
			if page.Navigate(managerURL) != nil {
				return bad
			}
		}
		rows, stage := managedRows(ctx, page, ownerID, badge)
		if stage != "" {
			return social.Fail("unconfirmed", stage, "无法核对笔记管理列表。")
		}
		inventory, issue := videoInventory(profile.Notes, rows, id, title, published, verify)
		if issue != "" {
			bad.Stage = issue
			return bad
		}
		if remaining != nil && !maps.Equal(remaining, inventory) {
			return bad
		}
		if verify {
			return social.Verified(auth.Account, "smart_"+social.Digest([]string{ownerID, id, "removed"})[:32])
		}
		if action == "submit" {
			prompt, err := page.Eval(`()=>document.body.innerText`)
			if err != nil || !matchesRemoval(prompt.Value.Str(), title) {
				return social.Fail("unconfirmed", "dialog", "删除确认框与授权标题不符。")
			}
		}
		remaining = inventory
		return social.Success()
	}
}

func matchesRemoval(body, title string) bool {
	const prefix = "删除后将无法恢复，确定要删除《"
	return strings.Count(body, prefix) == 1 && strings.Contains("\n"+body+"\n", "\n"+prefix+title+"》这篇笔记吗\n")
}

// Require both views to agree on every ID. A partial list, a title-only
// match or disappearance of any additional record is not a receipt.
func videoInventory(notes []feed, rows map[string]managedNote, id, title, published string, removed bool) (map[string]string, string) {
	if len(notes) != len(rows) {
		return nil, "count_mismatch"
	}
	rest := map[string]string{}
	found := false
	for _, n := range notes {
		row, ok := rows[n.ID]
		if !ok || row.ID != n.ID {
			return nil, "id_mismatch"
		}
		if n.ID == id {
			if row.Published != published {
				return nil, "published_mismatch"
			}
			if n.NoteCard.Type != "video" {
				return nil, "type_mismatch"
			}
			if row.Title != title {
				return nil, "title_mismatch"
			}
			if found || removed || (row.Status != "" && row.Status != "已发布" && row.Status != "审核通过") {
				return nil, "target_conflict"
			}
			found = true
		} else {
			if _, dup := rest[n.ID]; dup || strings.TrimSpace(row.Title) == title {
				return nil, "duplicate"
			}
			rest[n.ID] = social.Digest([]any{row, n.NoteCard.Type, n.NoteCard.DisplayTitle})
		}
	}
	if found == removed {
		return nil, "target_mismatch"
	}
	return rest, ""
}

var removalPath = regexp.MustCompile(`(?i)^/(web_api/sns/capa/postgw/|api/)[a-z0-9_/-]*(delete|remove|/del)[a-z0-9_/-]*$`)

// The creator console checks permission before it opens the dialog.
// Neither this API nor the final request is a navigation origin.
func managerRequest(u *url.URL, method string, final bool) bool {
	if u.Host != "edith.xiaohongshu.com" && u.Host != creatorHost {
		return false
	}
	if method == "POST" && u.Host == "edith.xiaohongshu.com" && u.EscapedPath() == "/web_api/sns/capa/postgw/permission/validate" {
		return true
	}
	if !final || (method != "POST" && method != "DELETE") {
		return false
	}
	return removalPath.MatchString(u.EscapedPath())
}
