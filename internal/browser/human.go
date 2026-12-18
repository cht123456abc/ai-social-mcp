package browser

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"strings"
	"time"
	"unicode"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
)

// Timing identifies a human-like pause profile.
type Timing uint8

const (
	Keystroke Timing = iota
	ClickHold
	PointerSettle
	BeforeClick
	AfterClick
	AfterType
	BeforeSubmit
	AfterNavigate
)

type timingDist struct {
	mu, sigma float64
	min, max  time.Duration
}

func (d timingDist) sample() time.Duration {
	ms := math.Exp(d.mu + d.sigma*rand.NormFloat64())
	dur := time.Duration(ms * float64(time.Millisecond))
	if dur < d.min {
		return d.min
	}
	if dur > d.max {
		return d.max
	}
	return dur
}

var timings = [...]timingDist{
	Keystroke:     {mu: math.Log(45), sigma: 0.35, min: 20 * time.Millisecond, max: 120 * time.Millisecond},
	ClickHold:     {mu: math.Log(55), sigma: 0.35, min: 25 * time.Millisecond, max: 140 * time.Millisecond},
	PointerSettle: {mu: math.Log(90), sigma: 0.35, min: 40 * time.Millisecond, max: 220 * time.Millisecond},
	BeforeClick:   {mu: math.Log(140), sigma: 0.35, min: 60 * time.Millisecond, max: 350 * time.Millisecond},
	AfterClick:    {mu: math.Log(220), sigma: 0.35, min: 100 * time.Millisecond, max: 500 * time.Millisecond},
	AfterType:     {mu: math.Log(260), sigma: 0.35, min: 120 * time.Millisecond, max: 600 * time.Millisecond},
	BeforeSubmit:  {mu: math.Log(320), sigma: 0.35, min: 150 * time.Millisecond, max: 700 * time.Millisecond},
	AfterNavigate: {mu: math.Log(450), sigma: 0.35, min: 200 * time.Millisecond, max: 1000 * time.Millisecond},
}

// Box describes a target element's center and size in top-level viewport coordinates.
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Rect constrains mouse movement inside a viewport rectangle (e.g. a hover-sensitive row).
type Rect struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

func (r Rect) clamp(p proto.Point) proto.Point {
	return proto.Point{
		X: math.Min(math.Max(p.X, r.Left), r.Right),
		Y: math.Min(math.Max(p.Y, r.Top), r.Bottom),
	}
}

// Delay pauses using the shared LogNormal timing profile.
func Delay(ctx context.Context, kind Timing) {
	if int(kind) >= len(timings) {
		return
	}
	_ = Sleep(ctx, timings[kind].sample())
}

// MoveTo moves the mouse along a curved Bezier path instead of teleporting.
// If the pointer is already parked on pt (e.g. after a page reload), nudge
// slightly first so CSS :hover transitions still fire.
func MoveTo(page *rod.Page, pt proto.Point) error {
	cur := page.Mouse.Position()
	if math.Hypot(pt.X-cur.X, pt.Y-cur.Y) < 4 {
		nudge := proto.Point{X: math.Max(1, pt.X-4), Y: math.Max(1, pt.Y-4)}
		if err := page.Mouse.MoveTo(nudge); err != nil {
			return err
		}
	}
	return moveCurved(page.Mouse, pt, nil)
}

func elementBox(elem *rod.Element) (Box, error) {
	_ = elem.ScrollIntoView()
	shape, err := elem.Shape()
	if err != nil {
		return Box{}, err
	}
	b := shape.Box()
	if b == nil {
		return Box{}, errors.New("element has no visible box")
	}
	return Box{X: b.X + b.Width/2, Y: b.Y + b.Height/2, W: b.Width, H: b.Height}, nil
}

func jitteredPoint(box Box) proto.Point {
	jitter := func(size float64) float64 {
		if size <= 4 {
			return 0
		}
		limit := math.Min(size*0.15, 6)
		return (rand.Float64() - 0.5) * 2 * limit
	}
	return proto.Point{
		X: box.X + jitter(box.W),
		Y: box.Y + jitter(box.H),
	}
}

// Click moves along a curved path with jitter, settles, and clicks with human hold timing.
func Click(elem *rod.Element) error {
	box, err := elementBox(elem)
	if err != nil {
		return err
	}
	return ClickBox(elem.Page(), box, nil)
}

// Hover moves along a curved path onto the element with slight jitter.
func Hover(elem *rod.Element) error {
	box, err := elementBox(elem)
	if err != nil {
		return err
	}
	return MoveTo(elem.Page(), jitteredPoint(box))
}

// ClickBox moves the mouse along a curved Bezier path to a jittered point inside box,
// settles briefly, and performs a real trusted left-button press/hold/release.
// When bounds is non-nil, intermediate points stay clamped inside bounds so
// hover-revealed controls do not collapse mid-move.
func ClickBox(page *rod.Page, box Box, bounds *Rect) error {
	target := jitteredPoint(box)
	if err := moveCurved(page.Mouse, target, bounds); err != nil {
		return err
	}
	Delay(page.GetContext(), PointerSettle)
	if err := page.Mouse.Down(proto.InputMouseButtonLeft, 1); err != nil {
		return err
	}
	Delay(page.GetContext(), ClickHold)
	return page.Mouse.Up(proto.InputMouseButtonLeft, 1)
}

func moveCurved(mouse *rod.Mouse, target proto.Point, bounds *Rect) error {
	start := mouse.Position()
	dist := math.Hypot(target.X-start.X, target.Y-start.Y)
	if dist < 6 {
		return mouse.MoveTo(target)
	}
	steps := int(math.Round(dist / 10))
	if steps < 8 {
		steps = 8
	}
	if steps > 32 {
		steps = 32
	}
	nx, ny := -(target.Y-start.Y)/dist, (target.X-start.X)/dist
	off := dist * (0.05 + rand.Float64()*0.10)
	if rand.Intn(2) == 0 {
		off = -off
	}
	c1 := proto.Point{X: start.X + (target.X-start.X)/3 + nx*off, Y: start.Y + (target.Y-start.Y)/3 + ny*off}
	c2 := proto.Point{X: start.X + (target.X-start.X)*2/3 + nx*off*0.5, Y: start.Y + (target.Y-start.Y)*2/3 + ny*off*0.5}
	perStep := time.Duration(5+rand.Intn(5)) * time.Millisecond

	i := 0
	return mouse.MoveAlong(func() (proto.Point, bool) {
		i++
		if i >= steps {
			return target, true
		}
		t := float64(i) / float64(steps)
		var ease float64
		if t < 0.5 {
			ease = 2 * t * t
		} else {
			ease = 1 - math.Pow(-2*t+2, 2)/2
		}
		u := 1 - ease
		p := proto.Point{
			X: u*u*u*start.X + 3*u*u*ease*c1.X + 3*u*ease*ease*c2.X + ease*ease*ease*target.X,
			Y: u*u*u*start.Y + 3*u*u*ease*c1.Y + 3*u*ease*ease*c2.Y + ease*ease*ease*target.Y,
		}
		time.Sleep(perStep)
		if bounds != nil {
			p = bounds.clamp(p)
		}
		return p, false
	})
}

func focusEditable(elem *rod.Element) error {
	if err := elem.Focus(); err != nil {
		return err
	}
	if err := elem.WaitEnabled(); err != nil {
		return err
	}
	return elem.WaitWritable()
}

// Type focuses elem and types text with human keystroke intervals.
func Type(ctx context.Context, elem *rod.Element, text string) error {
	if text == "" {
		return nil
	}
	if err := focusEditable(elem); err != nil {
		return err
	}
	return TypeText(ctx, elem.Page(), text)
}

// TypeContent focuses a contenteditable element and types multiline text,
// translating newlines into Enter key presses and committing inline #topic
// suggestion popups so rich editors preserve empty paragraphs and tags.
func TypeContent(ctx context.Context, elem *rod.Element, text string) error {
	if text == "" {
		return nil
	}
	if err := focusEditable(elem); err != nil {
		return err
	}
	return TypeLines(ctx, elem.Page(), text)
}

// TypeLines inserts multiline text into the currently focused rich editor.
func TypeLines(ctx context.Context, page *rod.Page, text string) error {
	if text == "" {
		return nil
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if !strings.Contains(normalized, "\n") && !hasTrailingTopic(normalized) {
		return TypeText(ctx, page, normalized)
	}
	lines := strings.Split(normalized, "\n")
	dist := timings[Keystroke]
	for i, line := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		if line != "" {
			if err := TypeText(ctx, page, line); err != nil {
				return err
			}
			if hasTrailingTopic(line) {
				if err := commitTopicPopup(ctx, page); err != nil {
					return err
				}
			}
		}
		if i < len(lines)-1 {
			if err := page.Keyboard.Type(input.Enter); err != nil {
				return err
			}
			if err := Sleep(ctx, dist.sample()); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasTrailingTopic(line string) bool {
	idx := strings.LastIndexByte(line, '#')
	return idx >= 0 && strings.IndexFunc(line[idx:], unicode.IsSpace) < 0
}

func commitTopicPopup(ctx context.Context, page *rod.Page) error {
	p := page.Context(ctx)
	deadline := time.Now().Add(350 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		v, err := p.Timeout(500 * time.Millisecond).Eval(`() => [...document.querySelectorAll('.mention-suggest-mount-dom,[class*="mention-suggest-"]')].some(e => !e.closest('[contenteditable]') && e.getClientRects().length > 0)`)
		if err == nil && v.Value.Bool() {
			if err := p.InsertText(" "); err != nil {
				return err
			}
			return Sleep(ctx, 80*time.Millisecond)
		}
		if err := Sleep(ctx, 50*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

// Sleep waits for d or returns early if ctx is cancelled.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TypeText inserts text into the currently focused element with LogNormal keystroke delays.
func TypeText(ctx context.Context, page *rod.Page, text string) error {
	if text == "" {
		return nil
	}
	runes := []rune(text)
	dist := timings[Keystroke]
	p := page.Context(ctx)
	chunked := len(runes) > 40
	for i := 0; i < len(runes); {
		if err := ctx.Err(); err != nil {
			return err
		}
		step := 1
		if chunked {
			step = 2 + rand.Intn(4)
			if i+step > len(runes) {
				step = len(runes) - i
			}
		}
		if err := p.InsertText(string(runes[i : i+step])); err != nil {
			return err
		}
		i += step
		if err := Sleep(ctx, dist.sample()); err != nil {
			return err
		}
	}
	return nil
}
