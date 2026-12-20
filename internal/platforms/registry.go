package platforms

import (
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Registry() []social.Platform {
	return []social.Platform{
		xiaohongshu.Platform(),
	}
}
