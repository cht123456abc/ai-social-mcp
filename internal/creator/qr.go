package creator

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/color"
	"image/png"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// Restrict capture to the login widget, never the containing page.
const loginWidget = `(originURL,loginOriginURL,selector,text)=>{
 if(location.origin!==originURL&&location.origin!==loginOriginURL)return null
 const nodes=document.querySelectorAll(selector)
 const matches=Array.from(nodes).filter(e=>{
 const {width,height}=e.getBoundingClientRect()
 return width>=140&&width<=320&&Math.abs(width-height)<3&&
 (!text||e.innerText.trim()===text)
 })
 return matches.length===1?matches[0]:null
}`

// Reject empty or loading widgets. QR modules alternate across many rows.
func populated(b []byte) bool {
	im, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	bounds := im.Bounds()
	rows := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 4 {
		changes := 0
		prev := false
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dark := color.GrayModel.Convert(im.At(x, y)).(color.Gray).Y < 128
			if dark != prev {
				changes++
			}
			prev = dark
		}
		if changes >= 12 {
			rows++
		}
	}
	return rows > bounds.Dy()/12
}

func (d *Session) LoginQR(ctx context.Context, _ social.Command) social.Result {
	if d.status.Account != "" {
		return d.status
	}
	d.waiting = true
	p := d.Page.Context(ctx).Timeout(15 * time.Second)
	switched := false
	for p.GetContext().Err() == nil {
		el, err := p.ElementByJS(rod.Eval(loginWidget, d.Origin, d.loginOrigin(), d.QRSelector, d.QRText))
		if err != nil {
			break
		}
		b, err := el.Screenshot(proto.PageCaptureScreenshotFormatPng, 0)
		if err == nil && populated(b) {
			return social.DataResult("", map[string]any{"logged_in": false, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)})
		}
		// Some login iframes default to quick-login when a desktop client is open.
		// Only click the site-configured switch-to-QR toggle, never quick-login itself.
		if !switched && d.QRSwitchSelector != "" {
			if fp, err := el.Frame(); err == nil && fp != nil {
				v, err := fp.Timeout(2*time.Second).Eval(`sel => {
					const btn = [...document.querySelectorAll(sel)].find(e => e.getClientRects().length)
					if (!btn) return false
					btn.click()
					return true
				}`, d.QRSwitchSelector)
				if err == nil && v.Value.Bool() {
					switched = true
				}
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	return social.Fail("page_changed", "qr", "未取得可用二维码，请重新请求扫码。")
}

// A publication challenge is never a reason to retry the submission.
func (d *Session) challenge(p *rod.Page) social.Result {
	d.TTL = 20 * time.Minute
	r := social.Uncertain("")
	r.Code = "verification"
	r.Advice = "原发布页等待本人验证。验证后只读核对作品，禁止重新发布。"
	if d.Verification != "" {
		v, err := p.Eval(d.Verification, d.Origin)
		if err == nil {
			img := v.Value.Str()
			if strings.HasPrefix(img, "data:image/png;base64,") && len(img) < 512*1024 {
				r.Data = map[string]any{"image": img}
			}
		}
	}
	// Keep the challenge open. Future status/list calls use a separate tab.
	if next, err := d.Browser.Page(proto.TargetCreateTarget{}); err == nil {
		d.Page = next
	}
	return r
}
