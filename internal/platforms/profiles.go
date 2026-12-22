package platforms

// These aliases only preserve existing directories, permission settings and
// receipt sources. They never register an operation or enable a session.
type Profile struct {
	Directory, Prefix, Source, Home string
	Writes                          bool
}

var V2Profiles = map[string]Profile{
	"xiaohongshu":     {"xhs-profile", "AI_SOCIAL_XHS", "xhs-rod", "https://www.xiaohongshu.com/", true},
	"douyin":          {"douyin-profile", "AI_SOCIAL_DOUYIN", "douyin-rod", "https://creator.douyin.com/", true},
	"wechat_channels": {"wechat_channels-profile", "AI_SOCIAL_CHANNELS", "wechat_channels-rod", "https://channels.weixin.qq.com/", true},
	"bilibili":        {"bilibili-profile", "AI_SOCIAL_BILIBILI", "bilibili-rod", "https://member.bilibili.com/", false},
	"x":               {"x-profile", "AI_SOCIAL_X", "x-rod", "https://x.com/", false},
	"youtube":         {"youtube-profile", "AI_SOCIAL_YOUTUBE", "youtube-rod", "https://studio.youtube.com/", false},
}
