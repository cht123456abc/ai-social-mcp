package browser

import "testing"

func TestClassifyRoute(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"about:blank", RouteOK},
		{"https://creator.douyin.com/creator-micro/home", RouteOK},
		{"https://channels.weixin.qq.com/platform/post/create", RouteOK},
		{"https://creator.douyin.com/creator-micro/content/manage?next=/verify", RouteOK},
		{"https://www.xiaohongshu.com/website-login/captcha", RouteVerification},
		{"https://creator.douyin.com/passport/verify?redirect=home", RouteVerification},
		{"https://verify.snssdk.com/challenge/123", RouteVerification},
		{"https://channels.weixin.qq.com/platform/security-verify", RouteVerification},
		{"https://creator.douyin.com/login?redirect=/verify", RouteLogin},
		{"https://channels.weixin.qq.com/login.html", RouteLogin},
		{"https://www.xiaohongshu.com/website-login?redirectPath=/website-login/captcha", RouteLogin},
	}
	for _, tc := range cases {
		if got := ClassifyRoute(tc.url); got != tc.want {
			t.Errorf("ClassifyRoute(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}
