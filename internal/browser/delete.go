package browser

import (
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	_ "embed"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed delete.js
var deleteStep string

type target struct{ ID, Title, Published, Status string }

// IsPendingStatus reports whether a post status indicates transcoding or in-flight publishing.
func IsPendingStatus(status string) bool {
	switch status {
	case "处理中", "正在处理", "转码中", "发表中", "发布中":
		return true
	}
	return false
}

// Why a delete entry could not be confirmed. The delete path keeps its single
// code and returns an actionable advice for preflight failure.
var stopAdvice = map[string]string{
	"list_unreadable":          "管理页未读到唯一作品行，检查登录状态和页面结构。",
	"not_found":                "当前管理页没有这个作品 ID，重新核对列表或引用。",
	"ambiguous":                "管理页出现多条同 ID 作品，无法确认唯一目标。",
	"title_mismatch":           "标题与当前作品不符，先用 list 或 detail 核对。",
	"hover_failed":             "无法把指针移到已核对的作品行，删除入口未显示。",
	"dialog_blocking":          "管理页已有弹窗遮挡，先关闭或完成当前弹窗。",
	"hidden_in_more_menu":      "删除入口在「更多」菜单内，驱动暂不识别，先核对页面结构。",
	"delete_control_missing":   "作品行内没有可识别的删除控件，检查页面改版或悬停状态。",
	"delete_control_ambiguous": "作品行内有多个删除控件，无法确认唯一入口。",
	"delete_control_linked":    "删除控件位于链接内，点击可能跳转，停止。",
}

func stop(reason string) social.Result {
	advice := stopAdvice[reason]
	if advice == "" {
		advice = "未确认唯一作品或删除入口，请核对本人作品 ID、完整标题与管理页面。"
	}
	return social.Fail("delete_unavailable", "delete_preflight", advice)
}

// Read the same creator list used by the client. Never select by list position alone.
func readTargets(p *rod.Page, c social.Command, origin, path, read string) ([]target, bool) {
	if p.Navigate(origin+path) != nil {
		return nil, false
	}
	for p.GetContext().Err() == nil {
		v, err := p.Eval(read, origin, path)
		var rows []target
		if err != nil || v.Value.Unmarshal(&rows) != nil || rows == nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		seen := map[string]bool{}
		for _, r := range rows {
			id := r.ref(c.Account)
			if r.Title == "" || (id == "" && !IsPendingStatus(r.Status)) || (id != "" && seen[id]) {
				return nil, false
			}
			if id != "" {
				seen[id] = true
			}
		}
		return rows, true
	}
	return nil, false
}
func (r target) ref(account string) string {
	if r.ID == "" && r.Published != "" {
		return "local_" + social.Digest([]string{account, r.Title, r.Published})[:24]
	}
	return r.ID
}

// locate matches the caller's reference and title against the visible rows.
func locate(rows []target, c social.Command) (target, string) {
	var found []target
	for _, r := range rows {
		if r.ref(c.Account) == c.Feed {
			found = append(found, r)
		}
	}
	switch {
	case len(found) == 0:
		return target{}, "not_found"
	case len(found) > 1:
		return target{}, "ambiguous"
	}
	if found[0].Title != c.Patch.Title {
		return target{}, "title_mismatch"
	}
	return found[0], ""
}

// probe is the read-only state of the matched row. It never clicks.
type probe struct {
	Dialogs int  `json:"dialogs"`
	Delete  int  `json:"delete"`
	Linked  bool `json:"linked"`
	More    bool `json:"more"`
}

func (p probe) reason() string {
	switch {
	case p.Dialogs > 0:
		return "dialog_blocking"
	case p.Delete == 0 && p.More:
		return "hidden_in_more_menu"
	case p.Delete == 0:
		return "delete_control_missing"
	case p.Delete > 1:
		return "delete_control_ambiguous"
	case p.Linked:
		return "delete_control_linked"
	}
	return ""
}

type steps struct {
	p                *rod.Page
	js, origin, path string
	item             target
}

func (s steps) eval(phase string) (*proto.RuntimeRemoteObject, error) {
	return s.p.Eval(s.js, s.origin, s.path, s.item, phase)
}
func (s steps) state(phase string) string {
	v, err := s.eval(phase)
	if err != nil {
		return ""
	}
	return v.Value.Str()
}
type clickAction struct {
	State  string `json:"state"`
	Box    *Box   `json:"box,omitempty"`
	Bounds *Rect  `json:"bounds,omitempty"`
}

func (s steps) action(phase string) clickAction {
	v, err := s.eval(phase)
	if err != nil {
		return clickAction{}
	}
	var act clickAction
	if v.Value.Unmarshal(&act) == nil && act.State != "" {
		return act
	}
	return clickAction{State: v.Value.Str()}
}
func (s steps) probe() (probe, bool) {
	v, err := s.eval("probe")
	var pr probe
	if err != nil || v.Value.Unmarshal(&pr) != nil {
		return pr, false
	}
	return pr, true
}

// hover only moves the pointer onto the verified row so hidden actions render.
func (s steps) hover() bool {
	pos, err := s.eval("hover")
	var point *proto.Point
	if err != nil || pos.Value.Unmarshal(&point) != nil || point == nil || MoveTo(s.p, *point) != nil {
		return false
	}
	Delay(s.p.GetContext(), PointerSettle)
	return true
}

func newSteps(p *rod.Page, read, origin, path string, item target) steps {
	return steps{p: p, js: strings.Replace(deleteStep, "READ_ROWS", read, 1), origin: origin, path: path, item: item}
}

func DeletePost(page *rod.Page, c social.Command, origin, path, read string) social.Result {
	p := page.Timeout(30 * time.Second)
	defer p.CancelTimeout()
	rows, ok := readTargets(p, c, origin, path, read)
	if !ok {
		return stop("list_unreadable")
	}
	item, why := locate(rows, c)
	if why != "" {
		return stop(why)
	}
	s := newSteps(p, read, origin, path, item)
	// Creator cards may only render row actions on hover. Poll the read-only
	// check, never the click. Revalidate the row again in the click itself.
	if s.state("ready") != "ready" {
		if !s.hover() {
			return stop("hover_failed")
		}
		deadline := time.Now().Add(3 * time.Second)
		rehovered := false
		for s.state("ready") != "ready" {
			if p.GetContext().Err() != nil || time.Now().After(deadline) {
				if pr, ok := s.probe(); ok {
					return stop(pr.reason())
				}
				return stop("list_unreadable")
			}
			if !rehovered && time.Until(deadline) < 2*time.Second {
				rehovered = true
				s.hover()
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	// An interrupted click can have side effects. Never retry a click.
	unknown := social.Uncertain("")
	Delay(p.GetContext(), BeforeClick)
	open := s.action("open")
	switch open.State {
	case "stop":
		if pr, ok := s.probe(); ok {
			return stop(pr.reason())
		}
		return stop("list_unreadable")
	case "click":
		if open.Box == nil || ClickBox(p, *open.Box, open.Bounds) != nil {
			return unknown
		}
		Delay(p.GetContext(), AfterClick)
	case "opened":
		Delay(p.GetContext(), AfterClick)
	default:
		return unknown
	}
	for {
		act := s.action("confirm")
		if act.State == "click" {
			Delay(p.GetContext(), BeforeClick)
			if act.Box == nil || ClickBox(p, *act.Box, nil) != nil {
				return unknown
			}
			break
		}
		if act.State != "wait" || p.GetContext().Err() != nil {
			return unknown
		}
		time.Sleep(150 * time.Millisecond)
	}
	for {
		state := s.state("success")
		if state == "done" {
			break
		}
		if state != "wait" || p.GetContext().Err() != nil {
			return unknown
		}
		time.Sleep(150 * time.Millisecond)
	}
	after, ok := readTargets(p, c, origin, path, read)
	if !ok {
		return unknown
	}
	for _, r := range after {
		if r.ref(c.Account) == c.Feed || (r.Title == item.Title && r.Published == item.Published) {
			return unknown
		}
	}
	return social.Receipt(c, c.Feed, "verified")
}
