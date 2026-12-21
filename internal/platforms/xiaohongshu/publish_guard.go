package xiaohongshu

import (
	_ "embed"
	"errors"

	"github.com/go-rod/rod"
)

//go:embed publish_guard.js
var publishGuard string

// Install before the creator document loads, ahead of the page's own handlers.
// Defense-in-depth capture guard ensuring private visibility is applied before submit.
const privateGuard = `(() => {
 if (window !== top || location.href !== "https://creator.xiaohongshu.com/publish/publish?source=official") return
 const visible = e => e.getClientRects().length && getComputedStyle(e).visibility === "visible"
 let attempted = false
 function guard(ev) {
   const publish = ev.composedPath().some(el=>el.matches?.("xhs-publish-btn,.publish-page-publish-btn"))
   if (!publish && ev.type !== "submit") return
   let allow = false
   try {
     const controls = [...document.querySelectorAll("div.permission-card-wrapper div.d-select-content")].filter(visible)
     allow = location.href === "https://creator.xiaohongshu.com/publish/publish?source=official" && !attempted && controls.length === 1 && controls[0].innerText.trim() === "仅自己可见"
     if (allow && (ev.type === "click" || ev.type === "submit")) attempted = true
   } finally {
     if (!allow) {
       ev.preventDefault()
       ev.stopImmediatePropagation()
       window.__socialPrivateBlocked = true
     }
   }
 }
 for (const event of ["pointerdown","mousedown","pointerup","mouseup","click","submit"]) window.addEventListener(event,guard,true)
 window.__socialPrivateGuard = true
})()`

func requirePrivateGuard(page *rod.Page) error {
	v, err := page.Eval(`()=>window.__socialPrivateGuard===true`)
	if err != nil || !v.Value.Bool() {
		return errors.New("private visibility guard unavailable")
	}
	return nil
}
