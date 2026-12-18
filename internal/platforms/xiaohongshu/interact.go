package xiaohongshu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"

	"github.com/go-rod/rod"
)

const (
	selectorLikeButton    = ".interact-container .left .like-lottie"
	selectorCollectButton = ".interact-container .left .reds-icon.collect-icon"
)

func toggleFeedInteract(ctx context.Context, page *rod.Page, feedID, token, selector string, want bool, pick func(liked, collected bool) bool) error {
	p, err := openFeedDetailPage(ctx, page, feedID, token)
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterNavigate)

	if liked, collected, err := readInteractState(p, feedID); err == nil && pick(liked, collected) == want {
		return nil
	}

	for range 2 {
		btn, err := p.Element(selector)
		if err != nil {
			return err
		}
		browser.Delay(ctx, browser.BeforeClick)
		if err := browser.Click(btn); err != nil {
			return err
		}
		ok, err := waitInteractState(ctx, p, feedID, want, pick, 4*time.Second)
		if err != nil {
			return err
		}
		if ok {
			browser.Delay(ctx, browser.AfterClick)
			return nil
		}
	}
	return fmt.Errorf("interact state did not reach %v for %s", want, feedID)
}

func readInteractState(page *rod.Page, feedID string) (liked, collected bool, err error) {
	res, err := page.Eval(`() => {
		const m = window.__INITIAL_STATE__?.note?.noteDetailMap
		return m ? JSON.stringify(m) : ""
	}`)
	if err != nil || res.Value.Str() == "" {
		return false, false, errNoFeedDetail
	}
	var detailMap map[string]struct {
		Note struct {
			InteractInfo struct {
				Liked     bool `json:"liked"`
				Collected bool `json:"collected"`
			} `json:"interactInfo"`
		} `json:"note"`
	}
	if err := json.Unmarshal([]byte(res.Value.Str()), &detailMap); err != nil {
		return false, false, err
	}
	d, ok := detailMap[feedID]
	if !ok {
		return false, false, fmt.Errorf("feed %s missing", feedID)
	}
	return d.Note.InteractInfo.Liked, d.Note.InteractInfo.Collected, nil
}

func waitInteractState(ctx context.Context, page *rod.Page, feedID string, want bool, pick func(bool, bool) bool, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		liked, collected, err := readInteractState(page, feedID)
		if err != nil {
			return false, err
		}
		if pick(liked, collected) == want {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		if err := browser.Sleep(ctx, 400*time.Millisecond); err != nil {
			return false, err
		}
	}
}

func waitCommentRendered(ctx context.Context, page *rod.Page, text string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		res, err := page.Eval(`txt => {
			const c = document.querySelector('.comments-container')
			return c ? c.innerText.includes(txt) : false
		}`, text)
		if err == nil && res.Value.Bool() {
			return true
		}
		if time.Now().After(deadline) || browser.Sleep(ctx, 250*time.Millisecond) != nil {
			return false
		}
	}
}

func postComment(ctx context.Context, page *rod.Page, feedID, token, text string) error {
	p, err := openFeedDetailPage(ctx, page, feedID, token)
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterNavigate)
	if err := checkFeedAccessible(p); err != nil {
		return err
	}

	trigger, err := p.Element("div.input-box div.content-edit span")
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.BeforeClick)
	if err := browser.Click(trigger); err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterClick)

	inputEl, err := p.Element("div.input-box div.content-edit p.content-input")
	if err != nil {
		return err
	}
	if err := browser.Type(ctx, inputEl, text); err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterType)

	submitBtn, err := p.Element("div.bottom button.submit")
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.BeforeSubmit)
	if err := browser.Click(submitBtn); err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterClick)

	if !waitCommentRendered(ctx, p, text, 4*time.Second) {
		return errors.New("comment not rendered after submit")
	}
	return nil
}

func replyComment(ctx context.Context, page *rod.Page, feedID, token, commentID, userID, text string) error {
	p, err := openFeedDetailPage(ctx, page, feedID, token)
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterNavigate)
	if err := checkFeedAccessible(p); err != nil {
		return err
	}
	detail, err := extractFeedDetail(ctx, p, feedID)
	if err != nil || detail.Note.NoteID != feedID {
		return errors.New("unverified note")
	}

	targetID := commentID
	if targetID == "" {
		for _, m := range detail.Comments.List {
			if m.UserInfo.UserID == userID {
				if targetID != "" {
					return errors.New("ambiguous parent comment")
				}
				targetID = m.ID
			}
		}
	}

	targetEl, err := findVisibleComment(ctx, p, targetID, userID)
	if err != nil {
		return err
	}

	formCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	form := p.Context(formCtx)

	btn, err := targetEl.Context(formCtx).Element(".right .interactions .reply")
	if err != nil {
		return err
	}
	browser.Delay(formCtx, browser.BeforeClick)
	if err := browser.Click(btn); err != nil {
		return err
	}
	browser.Delay(formCtx, browser.AfterClick)

	inputEl, err := form.Element("div.input-box div.content-edit p.content-input")
	if err != nil {
		return err
	}
	if err := inputEl.WaitVisible(); err != nil {
		return err
	}
	if err := browser.Type(formCtx, inputEl, text); err != nil {
		return err
	}
	browser.Delay(formCtx, browser.AfterType)

	submitBtn, err := form.Element("div.bottom button.submit")
	if err != nil {
		return err
	}
	browser.Delay(formCtx, browser.BeforeSubmit)
	if err := browser.Click(submitBtn); err != nil {
		return err
	}
	browser.Delay(formCtx, browser.AfterClick)

	if !waitCommentRendered(formCtx, form, text, 4*time.Second) {
		return errors.New("reply not rendered after submit")
	}
	return nil
}

func findVisibleComment(ctx context.Context, page *rod.Page, commentID, userID string) (*rod.Element, error) {
	lookup := func() *rod.Element {
		if commentID != "" {
			if el, err := page.Timeout(time.Second).Element("#comment-" + commentID); err == nil {
				return el
			}
			return nil
		}
		if userID == "" {
			return nil
		}
		nodes, err := page.Timeout(time.Second).Elements(".comment-item")
		if err != nil {
			return nil
		}
		for _, node := range nodes {
			if u, err := node.Timeout(300 * time.Millisecond).Element(fmt.Sprintf(`[data-user-id="%s"]`, userID)); err == nil && u != nil {
				return node
			}
		}
		return nil
	}

	if el := lookup(); el != nil {
		return el, nil
	}
	// Light bounded scroll for comments just below the fold; deep scrolling belongs in CDP.
	for range 5 {
		if err := page.Mouse.Scroll(0, 600, 5); err != nil {
			break
		}
		if err := browser.Sleep(ctx, 400*time.Millisecond); err != nil {
			return nil, err
		}
		if el := lookup(); el != nil {
			return el, nil
		}
	}
	return nil, errors.New("target comment not found")
}
