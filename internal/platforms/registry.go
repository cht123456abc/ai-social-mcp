package platforms

import (
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/bilibili"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/github"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/reddit"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/x"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/youtube"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Registry() []social.Platform {
	return []social.Platform{
		bilibili.Platform(),
		douyin.Platform(),
		github.Platform(),
		reddit.Platform(),
		wechat_channels.Platform(),
		x.Platform(),
		xiaohongshu.Platform(),
		youtube.Platform(),
	}
}
