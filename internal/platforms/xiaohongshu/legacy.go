package xiaohongshu

import (
	"context"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func (d *rodSession) Legacy() social.Legacy {
	return social.Legacy{
		"check_login_status": d.loginStatus,
		"get_login_qrcode":   d.loginQRCode,
	}
}

func (d *rodSession) loginStatus(_ context.Context, _ social.Command) social.Result {
	return social.DataResult(d.owner, map[string]any{"logged_in": d.owner != ""})
}

func (d *rodSession) loginQRCode(ctx context.Context, _ social.Command) social.Result {
	page := d.Page.Context(ctx)
	if d.owner != "" {
		return social.DataResult(d.owner, map[string]any{"logged_in": true})
	}
	img, ok, e := fetchQRCode(ctx, page)
	if e != nil {
		return browserFailure(e)
	}
	if ok {
		return social.DataResult(d.owner, map[string]any{"logged_in": true})
	}
	if !strings.HasPrefix(img, "data:image/") || len(img) > 512*1024 {
		return social.PageError()
	}
	d.TTL = 2 * time.Minute
	return social.DataResult(d.owner, map[string]any{"image": img, "expires_in": 120})
}
