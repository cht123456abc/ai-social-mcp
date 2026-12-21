package creator

import (
	"context"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func (d *Driver) Publish(ctx context.Context, c social.Command) social.Result {
	return d.publish(ctx, c)
}
