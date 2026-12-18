package douyin

import (
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	_ "embed"
)

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

//go:embed verify.js
var verification string

func Site() creator.Site {
	return creator.Site{Platform: "douyin", Origin: "https://creator.douyin.com", Home: "/creator-micro/home", List: "/creator-micro/content/manage", Upload: "/creator-micro/content/upload",
		ProfileSelector: `[class*="unique_id-"],header,aside,[class*="user-info"]`, HandlePattern: `抖音号\s*[:：]\s*([\w.-]+)`,
		NameSelector: `div[class^="name-"]`,
		QRSelector: "div", QRText: "如何扫码", Private: true, Delete: true, Verification: verification,
		Notice: `origin=>{if(location.origin!==origin)return null
 const bell=document.querySelector('button[aria-label="通知"]')
 return bell?!!bell.querySelector('[class*="entryDot-"]')?.offsetWidth:null}`,
		Button: "发布", EditPath: "/creator-micro/content/post/video", Read: posts, Editor: publish}
}

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
