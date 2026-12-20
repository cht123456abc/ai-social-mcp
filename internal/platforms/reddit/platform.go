package reddit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

const home = "https://www.reddit.com/"

func Platform() social.Platform {
	return social.Platform{
		Name: "reddit", Home: home, Identify: identify,
		Capabilities: []social.Capability{
			social.Read("account.profile", "读取 Reddit 本人资料页显示的名称和粉丝数。", social.Self, validateProfile, profile),
		},
	}
}

type profileInput struct{}

func validateProfile(profileInput) error { return nil }

type selfLink struct {
	Path  string
	Label string
}

const menuButton = `() => {
 if (location.origin !== 'https://www.reddit.com') return null
 const buttons = document.querySelectorAll('header button#expand-user-drawer-button')
 if (buttons.length !== 1 || !buttons[0].hasAttribute('aria-expanded') || !buttons[0].checkVisibility({visibilityProperty:true})) return null
 return buttons[0]
}`

const readSelfLink = `() => {
 if (location.origin !== 'https://www.reddit.com') return '{}'
 const drawers = document.querySelectorAll('header #user-drawer-content')
 if (drawers.length !== 1 || document.querySelector('header button#expand-user-drawer-button')?.getAttribute('aria-expanded') !== 'true') return '{}'
 const links = drawers[0].querySelectorAll('faceplate-tracker[source="user_drawer"][action="click"][noun="profile"] a')
 if (links.length !== 1 || !links[0].checkVisibility({visibilityProperty:true})) return '{}'
 const a = links[0]
 const lines = a.innerText.trim().split(/\n+/).map(s => s.trim())
 if (a.origin !== location.origin || a.username || a.password || a.search || a.hash || lines.length !== 2 || lines[0] !== 'View Profile') return '{}'
 return JSON.stringify({Path: a.pathname, Label: lines[1]})
}`

func (link selfLink) account() string {
	match := userPath.FindStringSubmatch(link.Path)
	if match == nil || link.Label != "u/"+match[1] {
		return ""
	}
	return match[1]
}

func identify(_ context.Context, page *rod.Page) social.Result {
	p := page.Timeout(20 * time.Second)
	defer p.CancelTimeout()
	if p.Navigate(home) != nil {
		return social.PageError()
	}
	return drawerIdentity(p)
}

func drawerIdentity(p *rod.Page) social.Result {
	unknown := social.Fail("identity_unknown", "account", "无法从 Reddit 登录菜单核实本人的资料入口。")
	button, err := p.ElementByJS(rod.Eval(menuButton))
	if err != nil {
		return unknown
	}
	expanded, err := button.Attribute("aria-expanded")
	if err != nil || expanded == nil {
		return unknown
	}
	switch *expanded {
	case "false":
		if _, err := button.Eval(`() => this.click()`); err != nil {
			return unknown
		}
	case "true":
	default:
		return unknown
	}
	if p.Wait(rod.Eval(`() => (`+readSelfLink+`)() !== '{}'`)) != nil {
		return unknown
	}
	data, err := p.Eval(readSelfLink)
	if err != nil {
		return unknown
	}
	var link selfLink
	if json.Unmarshal([]byte(data.Value.Str()), &link) != nil {
		return unknown
	}
	account := link.account()
	if account == "" {
		return unknown
	}
	return social.DataResult(account, nil)
}
