package platforms

import (
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/github"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/reddit"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Registry() []social.Platform {
	return []social.Platform{
		douyin.Platform(),
		github.Platform(),
		xiaohongshu.Platform(),
		reddit.Platform(),
	}
}
