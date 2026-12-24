package browser

import (
	"crypto/rand"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

// EditorGuard confines a driver's capture listeners to its own attempt.
// On a pre-submit change the live document may pass to the Agent. Retire
// only the driver's handlers, leaving the site's own controls intact.
func EditorGuard(page *rod.Page, script string) (func(*social.Result), error) {
	event := rand.Text()
	remove, err := page.EvalOnNewDocument(`(()=>{
        const controller=new AbortController()
        const guardOptions={capture:true,signal:controller.signal}
        window.addEventListener("` + event + `",()=>controller.abort(),{once:true})
        ;` + script + "\n})()")
	if err != nil {
		return nil, err
	}
	return func(r *social.Result) {
		_ = remove()
		if r.Submission == "not_sent" && (r.Code == "page_changed" || r.Code == "timeout") {
			_, _ = page.Eval(`name=>window.dispatchEvent(new Event(name))`, event)
		}
	}, nil
}
