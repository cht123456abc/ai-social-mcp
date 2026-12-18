package xiaohongshu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/rod/lib/utils"
)

const (
	creatorHost         = "creator.xiaohongshu.com"
	creatorPublishPath  = "/publish/publish"
	creatorPublishURL   = "https://" + creatorHost + creatorPublishPath + "?source=official"
	aiDeclarationOption = "笔记含AI合成内容"
)

func publishNote(ctx context.Context, page *rod.Page, c social.Command) error {
	isVideo := c.Op == "publish_with_video"
	tabName := "上传图文"
	if isVideo {
		tabName = "上传视频"
	}
	private := c.Visibility == "仅自己可见"
	if private {
		remove, err := page.EvalOnNewDocument(privateGuard)
		if err != nil {
			return err
		}
		defer remove()
	}

	if err := openCreatorPublishPage(ctx, page, tabName); err != nil {
		return err
	}
	if private {
		if err := requirePrivateGuard(page); err != nil {
			return err
		}
	}

	p := page.Context(ctx).Timeout(5 * time.Minute)
	if isVideo {
		if err := uploadVideo(ctx, p, c.Media.Video); err != nil {
			return err
		}
	} else {
		if err := uploadImages(ctx, p, c.Images); err != nil {
			return err
		}
	}

	return fillAndSubmitPublish(ctx, p, c)
}

func openCreatorPublishPage(ctx context.Context, page *rod.Page, tabName string) error {
	setup := page.Context(ctx).Timeout(20 * time.Second)
	defer setup.CancelTimeout()

	if err := setup.Navigate(creatorPublishURL); err != nil {
		return err
	}
	if err := waitCreatorPublishPage(setup); err != nil {
		return err
	}
	if err := clickPublishTab(setup, tabName); err != nil {
		return err
	}
	if err := browser.Sleep(setup.GetContext(), time.Second); err != nil {
		return err
	}
	return waitCreatorPublishPage(setup)
}

func waitCreatorPublishPage(page *rod.Page) error {
	ctx := page.GetContext()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	var onLogin bool
	for ctx.Err() == nil {
		if raw, err := browser.MainFrameURL(page); err == nil && raw != "" {
			canUpload, blocked := creatorPublishRoute(raw)
			if errors.Is(blocked, errVerificationRequired) {
				return blocked
			}
			onLogin = errors.Is(blocked, errLoginRequired)
			if canUpload && hasCreatorUploadPanel(page) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if onLogin && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errLoginRequired
	}
	return fmt.Errorf("creator publish page not ready: %w", ctx.Err())
}

func creatorPublishRoute(rawURL string) (bool, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false, nil
	}
	host, path := u.Hostname(), u.EscapedPath()
	if u.Scheme != "https" || (host != "xiaohongshu.com" && !strings.HasSuffix(host, ".xiaohongshu.com")) {
		return false, nil
	}
	if err := routeError(browser.ClassifyPath(path)); err != nil {
		return false, err
	}
	if host != creatorHost {
		return false, nil
	}
	return strings.TrimSuffix(path, "/") == creatorPublishPath, nil
}

func hasCreatorUploadPanel(page *rod.Page) bool {
	found, panel, err := page.Has("div.upload-content")
	if err != nil || !found {
		return false
	}
	visible, err := panel.Visible()
	if err != nil || !visible {
		return false
	}
	found, _, err = panel.Has("input[type=file]")
	return err == nil && found
}

func clickPublishTab(page *rod.Page, tabName string) error {
	ctx := page.GetContext()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for ctx.Err() == nil {
		tab, blocked, err := findPublishTab(page, tabName)
		switch {
		case err != nil:
		case blocked:
			dismissPopCover(ctx, page)
		case tab != nil:
			if browser.Click(tab) == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return fmt.Errorf("publish tab %q unavailable: %w", tabName, ctx.Err())
}

func findPublishTab(page *rod.Page, tabName string) (*rod.Element, bool, error) {
	elems, err := page.Elements("div.creator-tab")
	if err != nil {
		return nil, false, err
	}
	for _, elem := range elems {
		if !isPublishElemVisible(elem) {
			continue
		}
		text, err := elem.Text()
		if err != nil || strings.TrimSpace(text) != tabName {
			continue
		}
		blocked, err := isElemBlocked(elem)
		if err != nil {
			return nil, false, err
		}
		return elem, blocked, nil
	}
	return nil, false, nil
}

func isElemBlocked(elem *rod.Element) (bool, error) {
	res, err := elem.Eval(`() => {
		const rect = this.getBoundingClientRect()
		if (rect.width === 0 || rect.height === 0) return true
		const target = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2)
		return !(target === this || this.contains(target))
	}`)
	if err != nil {
		return false, err
	}
	return res.Value.Bool(), nil
}

func dismissPopCover(ctx context.Context, page *rod.Page) {
	hasPop := func() bool {
		ok, _, err := page.Has("div.d-popover")
		return err == nil && ok
	}
	_ = page.Keyboard.Press(input.Escape)
	_ = browser.Sleep(ctx, 200*time.Millisecond)
	if !hasPop() {
		return
	}
	_ = browser.ClickBox(page, browser.Box{X: float64(380 + rand.Intn(100)), Y: float64(20 + rand.Intn(60)), W: 4, H: 4}, nil)
	_ = browser.Sleep(ctx, 200*time.Millisecond)
	if !hasPop() {
		return
	}
	if ok, elem, err := page.Has("div.d-popover"); err == nil && ok {
		_ = elem.Remove()
	}
}

func uploadImages(ctx context.Context, page *rod.Page, paths []string) error {
	if len(paths) == 0 {
		return errors.New("no images provided")
	}
	for i, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return err
		}
		in, err := findImageUploadInput(page, i == 0)
		if err != nil {
			return err
		}
		if err := in.SetFiles([]string{path}); err != nil {
			return err
		}
		if err := waitImageUploadCount(ctx, page, i+1); err != nil {
			return err
		}
		if err := browser.Sleep(ctx, 500*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

func findImageUploadInput(page *rod.Page, first bool) (*rod.Element, error) {
	if first {
		return page.Element(".upload-input")
	}
	inputs, err := page.Elements(`input[type="file"]`)
	if err != nil || len(inputs) == 0 {
		return nil, errors.New("image upload input missing")
	}
	for _, in := range inputs {
		accept, err := in.Attribute("accept")
		if err != nil || accept == nil {
			continue
		}
		a := strings.ToLower(*accept)
		if strings.Contains(a, "image/") || strings.Contains(a, ".jpg") || strings.Contains(a, ".png") || strings.Contains(a, ".webp") {
			return in, nil
		}
	}
	return inputs[0], nil
}

func waitImageUploadCount(ctx context.Context, page *rod.Page, want int) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if elems, err := page.Elements(".img-preview-area .pr"); err == nil && len(elems) >= want {
			return nil
		}
		if err := browser.Sleep(ctx, 300*time.Millisecond); err != nil {
			return err
		}
	}
	return fmt.Errorf("image upload %d timed out", want)
}

func uploadVideo(ctx context.Context, page *rod.Page, videoPath string) error {
	if _, err := os.Stat(videoPath); err != nil {
		return err
	}
	in, err := page.Element(".upload-input")
	if err != nil || in == nil {
		in, err = page.Element(`input[type="file"]`)
		if err != nil || in == nil {
			return errors.New("video upload input missing")
		}
	}
	if err := in.SetFiles([]string{videoPath}); err != nil {
		return err
	}
	_, err = waitPublishButtonClickable(ctx, page, 5*time.Minute)
	return err
}

func fillAndSubmitPublish(ctx context.Context, page *rod.Page, c social.Command) error {
	titleEl, err := page.Element("div.d-input input")
	if err != nil {
		return err
	}
	if err := browser.Type(ctx, titleEl, c.Media.Title); err != nil {
		return err
	}
	browser.Delay(ctx, browser.AfterType)
	if has, _, err := page.Has("div.title-container div.max_suffix"); err == nil && has {
		return errors.New("title exceeds maximum length")
	}

	contentEl, err := findContentEditor(ctx, page, 15*time.Second)
	if err != nil {
		return err
	}
	if err := browser.TypeContent(ctx, contentEl, c.Media.Content); err != nil {
		return err
	}
	closeFeatureGuide(page)
	tryRefocusTitle(ctx, page)

	if len(c.Media.Tags) > 0 {
		if err := appendPublishTags(ctx, contentEl, c.Media.Tags); err != nil {
			return err
		}
	}
	browser.Delay(ctx, browser.AfterType)
	if has, _, err := page.Has("div.edit-container div.length-error"); err == nil && has {
		return errors.New("content exceeds maximum length")
	}

	if err := setVisibility(ctx, page, c.Visibility); err != nil {
		return err
	}
	if c.Original {
		if err := setOriginal(ctx, page); err != nil {
			return err
		}
	}
	if c.AI {
		if err := setAIDeclaration(page); err != nil {
			return err
		}
	}

	if err := clickPublishButton(ctx, page); err != nil {
		return err
	}
	return waitPublishSuccess(ctx, page, 15*time.Second)
}

func findContentEditor(ctx context.Context, page *rod.Page, timeout time.Duration) (*rod.Element, error) {
	selectors := []string{
		`div[role="textbox"][contenteditable="true"]`,
		`div.tiptap[contenteditable="true"]`,
		`div.ql-editor`,
	}
	deadline := time.Now().Add(timeout)
	for {
		for _, sel := range selectors {
			elems, err := page.Elements(sel)
			if err != nil {
				continue
			}
			for _, el := range elems {
				if isPublishElemVisible(el) {
					return el, nil
				}
			}
		}
		if el := findTextboxByPlaceholder(page); el != nil {
			return el, nil
		}
		if time.Now().After(deadline) {
			return nil, errors.New("content editor not found")
		}
		if err := browser.Sleep(ctx, 250*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

func findTextboxByPlaceholder(page *rod.Page) *rod.Element {
	ps, err := page.Elements("p")
	if err != nil {
		return nil
	}
	for _, p := range ps {
		ph, err := p.Attribute("data-placeholder")
		if err != nil || ph == nil || !strings.Contains(*ph, "输入正文描述") || !isPublishElemVisible(p) {
			continue
		}
		cur := p
		for range 5 {
			parent, err := cur.Parent()
			if err != nil {
				break
			}
			if role, err := parent.Attribute("role"); err == nil && role != nil && *role == "textbox" {
				return parent
			}
			cur = parent
		}
	}
	return nil
}

func closeFeatureGuide(page *rod.Page) {
	ok, btn, err := page.Has(".feature-guide__btn")
	if err != nil || !ok {
		return
	}
	if vis, err := btn.Visible(); err != nil || !vis {
		return
	}
	b := btn.Timeout(5 * time.Second)
	defer b.CancelTimeout()
	_ = browser.Click(b)
}

func tryRefocusTitle(ctx context.Context, page *rod.Page) {
	if browser.Sleep(ctx, 500*time.Millisecond) != nil {
		return
	}
	if el, err := page.Timeout(3 * time.Second).Element("div.d-input input"); err == nil {
		_ = browser.Click(el)
	}
}

func appendPublishTags(ctx context.Context, editor *rod.Element, tags []string) error {
	for range 20 {
		ka, err := editor.KeyActions()
		if err != nil {
			return err
		}
		if err := ka.Type(input.ArrowDown).Do(); err != nil {
			return err
		}
	}
	ka, err := editor.KeyActions()
	if err != nil {
		return err
	}
	if err := ka.Press(input.Enter).Press(input.Enter).Do(); err != nil {
		return err
	}
	if err := browser.Sleep(ctx, 500*time.Millisecond); err != nil {
		return err
	}

	for _, raw := range tags {
		tag := strings.TrimSpace(strings.TrimLeft(raw, "#"))
		if tag == "" {
			continue
		}
		if err := browser.Type(ctx, editor, "#"); err != nil {
			return err
		}
		if err := browser.Sleep(ctx, 200*time.Millisecond); err != nil {
			return err
		}
		if err := browser.Type(ctx, editor, tag); err != nil {
			return err
		}
		prev, err := editor.Elements("a[data-topic]")
		if err != nil {
			return err
		}
		selected, err := selectTopicSuggestion(ctx, editor.Page(), tag)
		if err != nil {
			return err
		}
		if !selected {
			if err := browser.Type(ctx, editor, " "); err != nil {
				return err
			}
			continue
		}
		if err := verifyInsertedTopic(editor, len(prev), tag); err != nil {
			return err
		}
	}
	return nil
}

func selectTopicSuggestion(ctx context.Context, page *rod.Page, tag string) (bool, error) {
	tp := page.Timeout(2 * time.Second)
	defer tp.CancelTimeout()
	for attempts := 0; tp.GetContext().Err() == nil && attempts < 3; {
		items, err := tp.Elements("#creator-editor-topic-container .item")
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && tp.GetContext().Err() != nil {
				break
			}
			return false, err
		}
		var match *rod.Element
		for _, item := range items {
			names, err := item.Elements(".name")
			if err != nil || len(names) == 0 {
				continue
			}
			name, err := names[0].Text()
			if err != nil {
				continue
			}
			clean := strings.TrimPrefix(strings.TrimSpace(name), "#")
			if clean == "" || !strings.EqualFold(clean, tag) {
				continue
			}
			if vis, err := item.Visible(); err == nil && vis {
				match = item
				break
			}
		}
		if match != nil {
			if browser.Click(match) == nil {
				return true, nil
			}
			attempts++
		}
		if err := browser.Sleep(tp.GetContext(), 100*time.Millisecond); err != nil {
			break
		}
	}
	return false, ctx.Err()
}

func verifyInsertedTopic(editor *rod.Element, prev int, tag string) error {
	wait := editor.Timeout(time.Second)
	defer wait.CancelTimeout()
	for {
		nodes, err := wait.Elements("a[data-topic]")
		if err != nil {
			return err
		}
		if len(nodes) > prev {
			if len(nodes) != prev+1 {
				return errors.New("unexpected topic count")
			}
			raw, err := nodes[prev].Attribute("data-topic")
			if err != nil || raw == nil {
				return errors.New("missing data-topic")
			}
			var topic struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal([]byte(*raw), &topic); err != nil {
				return err
			}
			if !strings.EqualFold(topic.Name, tag) {
				return fmt.Errorf("topic mismatch: want %q got %q", tag, topic.Name)
			}
			return nil
		}
		if err := browser.Sleep(wait.GetContext(), 50*time.Millisecond); err != nil {
			return err
		}
	}
}

func setVisibility(ctx context.Context, page *rod.Page, visibility string) error {
	if visibility == "" || visibility == "公开可见" {
		return nil
	}
	dropdown, err := page.Element("div.permission-card-wrapper div.d-select-content")
	if err != nil {
		return err
	}
	if err := browser.Click(dropdown); err != nil {
		return err
	}
	if err := browser.Sleep(ctx, 400*time.Millisecond); err != nil {
		return err
	}
	opts, err := page.Elements("div.d-options-wrapper div.d-grid-item div.custom-option")
	if err != nil {
		return err
	}
	chosen := false
	for _, opt := range opts {
		text, err := opt.Text()
		if err != nil || !strings.Contains(text, visibility) {
			continue
		}
		if err := browser.Click(opt); err != nil {
			return err
		}
		chosen = true
		break
	}
	if !chosen {
		return fmt.Errorf("visibility option %q not found", visibility)
	}
	if err := browser.Sleep(ctx, 200*time.Millisecond); err != nil {
		return err
	}
	// Verify the final displayed visibility label matches the requested setting.
	finalEl, err := page.Element("div.permission-card-wrapper div.d-select-content")
	if err != nil {
		return err
	}
	finalText, err := finalEl.Text()
	if err != nil || strings.TrimSpace(finalText) != visibility {
		return fmt.Errorf("visibility not applied: want %q got %q", visibility, strings.TrimSpace(finalText))
	}
	return nil
}

func setOriginal(ctx context.Context, page *rod.Page) error {
	cards, err := page.Elements("div.custom-switch-card")
	if err != nil {
		return err
	}
	for _, card := range cards {
		text, err := card.Text()
		if err != nil || !strings.Contains(text, "原创声明") {
			continue
		}
		sw, err := card.Element("div.d-switch")
		if err != nil {
			continue
		}
		checked, err := sw.Eval(`() => !!this.querySelector('input[type="checkbox"]')?.checked`)
		if err == nil && checked.Value.Bool() {
			return nil
		}
		if err := browser.Click(sw); err != nil {
			return err
		}
		if err := browser.Sleep(ctx, 600*time.Millisecond); err != nil {
			return err
		}
		return confirmOriginalDeclaration(ctx, page)
	}
	return errors.New("original switch not found")
}

func confirmOriginalDeclaration(ctx context.Context, page *rod.Page) error {
	findFooter := func(kw string) (*rod.Element, error) {
		footers, err := page.Elements("div.footer")
		if err != nil {
			return nil, err
		}
		for _, f := range footers {
			if t, err := f.Text(); err == nil && strings.Contains(t, kw) {
				return f, nil
			}
		}
		return nil, fmt.Errorf("footer %q not found", kw)
	}
	checkBox := func(footer *rod.Element) {
		cb, err := footer.Element("div.d-checkbox")
		if err != nil {
			return
		}
		res, err := cb.Eval(`() => {
			const i = this.querySelector('input[type="checkbox"]')
			return (i && i.checked) || this.querySelector('.checked') !== null
		}`)
		if err == nil && !res.Value.Bool() {
			_ = browser.Click(cb)
		}
	}
	if f, err := findFooter("原创声明须知"); err == nil {
		checkBox(f)
	}
	if err := browser.Sleep(ctx, 500*time.Millisecond); err != nil {
		return err
	}
	footer, err := findFooter("声明原创")
	if err != nil {
		return err
	}
	btn, err := footer.Element("button.custom-button")
	if err != nil {
		return err
	}
	if isBtnDisabled(btn) {
		checkBox(footer)
		if err := browser.Sleep(ctx, 300*time.Millisecond); err != nil {
			return err
		}
		if isBtnDisabled(btn) {
			return errors.New("original declaration button still disabled")
		}
	}
	if err := browser.Click(btn); err != nil {
		return err
	}
	return browser.Sleep(ctx, 300*time.Millisecond)
}

func setAIDeclaration(page *rod.Page) error {
	p := page.Timeout(10 * time.Second)
	defer p.CancelTimeout()
	const menuSel = "div.declaration-drop-down"

	trigger, label, err := findDeclarationControl(p)
	if err != nil {
		return err
	}
	menus, err := visibleElements(p.Elements(menuSel))
	if err != nil {
		return err
	}
	if len(menus) == 0 {
		if label == aiDeclarationOption {
			return nil
		}
		if err := tapElement(trigger); err != nil {
			return err
		}
	}

	ctx := p.GetContext()
	poll := utils.BackoffSleeper(100*time.Millisecond, 100*time.Millisecond, nil)
	if err := utils.Retry(ctx, poll, func() (bool, error) {
		opts, err := visibleElements(p.Elements(menuSel + " div.d-option-content"))
		if err != nil {
			return true, err
		}
		for _, opt := range opts {
			t, err := opt.Text()
			if err != nil {
				if ctx.Err() != nil {
					return true, err
				}
				return false, nil
			}
			if strings.TrimSpace(t) == aiDeclarationOption {
				return true, tapElement(opt)
			}
		}
		return false, nil
	}); err != nil {
		return err
	}

	return utils.Retry(ctx, poll, func() (bool, error) {
		_, label, err := findDeclarationControl(p)
		if err != nil || label != aiDeclarationOption {
			return false, nil
		}
		menus, err := visibleElements(p.Elements(menuSel))
		if err != nil {
			return true, err
		}
		return len(menus) == 0, nil
	})
}

func tapElement(elem *rod.Element) error {
	if err := elem.WaitEnabled(); err != nil {
		return err
	}
	pt, err := elem.WaitInteractable()
	if err != nil {
		return err
	}
	if err := elem.GetContext().Err(); err != nil {
		return err
	}
	return (proto.InputSynthesizeTapGesture{
		X:                 pt.X,
		Y:                 pt.Y,
		GestureSourceType: proto.InputGestureSourceTypeMouse,
	}).Call(elem)
}

func findDeclarationControl(page *rod.Page) (*rod.Element, string, error) {
	wrappers, err := visibleElements(page.Elements("div.d-select-wrapper"))
	if err != nil {
		return nil, "", err
	}
	var trigger *rod.Element
	var label string
	for _, w := range wrappers {
		labels, err := w.Elements("div.d-select-content")
		if err != nil {
			return nil, "", err
		}
		content := w
		if len(labels) > 0 {
			vis, err := visibleElements(labels, nil)
			if err != nil {
				return nil, "", err
			}
			content = vis.First()
			if content == nil {
				continue
			}
		}
		text, err := content.Text()
		if err != nil {
			return nil, "", err
		}
		text = strings.TrimSpace(text)
		switch text {
		case "添加内容类型声明", "虚构演绎，仅供娱乐", aiDeclarationOption, "内容包含营销广告", "内容来源声明":
		default:
			marked, err := w.Matches(`.declaration-wrapper, [lass~="declaration-wrapper"]`)
			if err != nil || !marked {
				continue
			}
		}
		if trigger != nil {
			return nil, "", errors.New("multiple declaration dropdowns")
		}
		trigger, label = content, text
	}
	if trigger == nil {
		return nil, "", errors.New("declaration dropdown not found")
	}
	return trigger, label, nil
}

func visibleElements(elems rod.Elements, err error) (rod.Elements, error) {
	if err != nil {
		return nil, err
	}
	var out rod.Elements
	for _, el := range elems {
		if vis, err := el.Visible(); err != nil {
			return nil, err
		} else if vis {
			out = append(out, el)
		}
	}
	return out, nil
}

type publishBtn struct {
	elem     *rod.Element
	isWidget bool
}

func clickPublishButton(ctx context.Context, page *rod.Page) error {
	btn, err := waitPublishButtonClickable(ctx, page, 15*time.Second)
	if err != nil {
		return err
	}
	browser.Delay(ctx, browser.BeforeSubmit)
	if !btn.isWidget {
		return browser.Click(btn.elem)
	}
	if err := btn.elem.ScrollIntoView(); err != nil {
		return err
	}
	if err := browser.Sleep(ctx, 200*time.Millisecond); err != nil {
		return err
	}
	shape, err := btn.elem.Shape()
	if err != nil || shape.Box() == nil {
		return errors.New("publish widget box unavailable")
	}
	b := shape.Box()
	return browser.ClickBox(page, browser.Box{X: b.X + b.Width*0.65, Y: b.Y + b.Height/2, W: 4, H: 4}, nil)
}

func waitPublishButtonClickable(ctx context.Context, page *rod.Page, maxWait time.Duration) (*publishBtn, error) {
	deadline := time.Now().Add(maxWait)
	var lastReason string
	for time.Now().Before(deadline) {
		btn, reason, err := findPublishButton(page)
		if err == nil && btn != nil && reason == "" {
			return btn, nil
		}
		if reason != "" {
			lastReason = reason
		}
		if err := browser.Sleep(ctx, 500*time.Millisecond); err != nil {
			return nil, err
		}
	}
	if lastReason != "" {
		return nil, fmt.Errorf("publish button not clickable: %s", lastReason)
	}
	return nil, errors.New("publish button not clickable")
}

func findPublishButton(page *rod.Page) (*publishBtn, string, error) {
	if widgets, err := page.Elements("xhs-publish-btn"); err == nil {
		for _, w := range widgets {
			if !isPublishElemVisible(w) {
				continue
			}
			if ip, _ := w.Attribute("is-publish"); ip != nil && *ip == "false" {
				continue
			}
			if sd, _ := w.Attribute("submit-disabled"); sd != nil && *sd == "true" {
				return &publishBtn{elem: w, isWidget: true}, "widget submit-disabled", nil
			}
			return &publishBtn{elem: w, isWidget: true}, "", nil
		}
	}
	if buttons, err := page.Elements(".publish-page-publish-btn button.bg-red"); err == nil {
		for _, b := range buttons {
			if !isPublishElemVisible(b) {
				continue
			}
			if isBtnDisabled(b) {
				return &publishBtn{elem: b}, "button disabled", nil
			}
			if ad, _ := b.Attribute("aria-disabled"); ad != nil && *ad == "true" {
				return &publishBtn{elem: b}, "aria-disabled", nil
			}
			return &publishBtn{elem: b}, "", nil
		}
	}
	return nil, "", nil
}

func waitPublishSuccess(ctx context.Context, page *rod.Page, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if info, err := page.Info(); err == nil && !strings.Contains(info.URL, creatorPublishPath) {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("publish did not navigate away from publish page")
		}
		if err := browser.Sleep(ctx, 300*time.Millisecond); err != nil {
			return err
		}
	}
}

var opacityZeroRE = regexp.MustCompile(`opacity:\s*0(\s|;|$)`)

func isPublishElemVisible(elem *rod.Element) bool {
	if style, err := elem.Attribute("style"); err == nil && style != nil {
		s := *style
		if strings.Contains(s, "left: -9999px") || strings.Contains(s, "top: -9999px") ||
			strings.Contains(s, "display: none") || strings.Contains(s, "visibility: hidden") ||
			strings.Contains(s, "opacity: 1e-05") || (strings.Contains(s, "opacity: 0") && opacityZeroRE.MatchString(s)) {
			return false
		}
	}
	if ah, err := elem.Attribute("aria-hidden"); err == nil && ah != nil && *ah == "true" {
		return false
	}
	if ti, err := elem.Attribute("tabindex"); err == nil && ti != nil && *ti == "-1" {
		cls, _ := elem.Attribute("class")
		if cls == nil || !hasExactClass(*cls, "active") {
			return false
		}
	}
	vis, err := elem.Visible()
	return err != nil || vis
}

func isBtnDisabled(btn *rod.Element) bool {
	if d, _ := btn.Attribute("disabled"); d != nil {
		return true
	}
	if cls, _ := btn.Attribute("class"); cls != nil && hasExactClass(*cls, "disabled") {
		return true
	}
	return false
}

func hasExactClass(classStr, className string) bool {
	return slices.Contains(strings.Fields(classStr), className)
}
