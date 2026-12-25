package browser

import (
	"context"
	"slices"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

// IDs are visible record attributes or same-origin detail links. Never
// accept an arbitrary selector, script, title-only match, or an input echo.
const recordDOM = `() => {
 const visible=el=>el.getClientRects().length&&el.checkVisibility({opacityProperty:true,visibilityProperty:true})&&
 !el.closest('[hidden],[inert],[aria-hidden=true],form,[contenteditable],template')
 const selector='[data-id],[data-record-id],[data-item-id],[data-note-id],[data-key],article,li,tr,[role=row],[role=listitem]'
 const identify=el=>{
  const id=el.dataset.recordId||el.dataset.itemId||el.dataset.noteId||el.dataset.key||el.dataset.id
  if(id)return id
  const links=[...el.querySelectorAll('a[href]')].filter(a=>a.origin===location.origin && a.pathname!=='/' && visible(a))
  const paths=new Set(links.map(a=>a.pathname))
  return paths.size===1?links[0].pathname:''
 }
 return {visible,selector,identify}
}`

const recordList = `(target,before,after)=>{
 if(document.readyState!=='complete'||document.querySelector('[aria-busy=true]'))return null
 const {visible,selector,identify}=(` + recordDOM + `)()
 const result=[]
 for(const el of document.querySelectorAll(selector)){
  if(!visible(el))continue
  const id=identify(el)
  if(!id||id.length>256)continue
  if(!target){
   result.push({id,label:el.innerText.trim().split('\n')[0].slice(0,60)})
   if(result.length===20)break
   continue
  }
  const row={id}
  // A removal needs a surviving peer in this list, not just a nav link.
  if(id===target && !after){
   const peer=[...el.parentElement.children].some(s=>s!==el && s.matches(selector) && visible(s) && identify(s))
   if(!peer)return null
  }
  if(id===target){
   const texts=[]
   for(const node of [el,...el.querySelectorAll('*')]){
    if(!visible(node)||node.closest('button,input,textarea,select')||node.closest(selector)!==el)continue
    for(const child of node.childNodes)if(child.nodeType===3&&child.data.trim())texts.push(child.data.trim())
   }
   row.before=texts.filter(s=>s===before).length
   row.after=texts.filter(s=>s===after).length
  }
  result.push(row)
  if(result.length>500)return null
 }
 return result
}`

func backendRecords(p *rod.Page, snap map[string]any) {
	v, err := p.Eval(recordList, "", "", "")
	if err == nil && len(v.Value.Arr()) > 0 {
		snap["records"] = v.Value.Val()
	}
}

type recordRow struct {
	ID            string
	Before, After int
}

func inventory(p *rod.Page, b social.Backend, after bool) ([]string, bool) {
	v, err := p.Eval(recordList, b.Record, b.Before, b.After)
	var rows []recordRow
	if err != nil || v.Value.Unmarshal(&rows) != nil || rows == nil {
		return nil, false
	}
	var ids []string
	found := false
	for _, r := range rows {
		if r.ID == b.Record {
			if found || !after && (r.Before != 1 || r.After != 0) ||
				after && (b.After == "" || r.After != 1 || r.Before != 0) {
				return nil, false
			}
			found = true
		} else {
			ids = append(ids, r.ID)
		}
	}
	slices.Sort(ids)
	if len(slices.Compact(ids)) != len(ids) {
		return nil, false
	}
	if after && b.After == "" {
		return ids, !found && len(ids) > 0
	}
	return ids, found && (b.After != "" || len(ids) > 0)
}

// Snapshot each inventory independently. Their surrounding records may
// differ but must survive unchanged in their respective views.
func recordCheck(b social.Backend, account, entry string) social.PageCheck {
	var baseline [2][]string
	initialized := false
	return func(ctx context.Context, p *rod.Page, action string) social.Result {
		bad := social.Fail("unconfirmed", "records", "需两页唯一匹配账号、记录标识和状态，且其他记录标识不变。")
		after := action == "verify"
		if after && !initialized {
			return bad
		}
		var lists [2][]string
		check := func(tab *rod.Page, i int) bool {
			lines, ok := evidence(tab)
			if !ok || !uniqueLine(lines, account) {
				return false
			}
			ids, ok := inventory(tab, b, after)
			if !ok || initialized && !slices.Equal(ids, baseline[i]) {
				return false
			}
			lists[i] = ids
			return true
		}
		if after {
			if !readWitness(ctx, p, entry, func(tab *rod.Page) bool { return check(tab, 0) }) ||
				!readWitness(ctx, p, b.CheckURL, func(tab *rod.Page) bool { return check(tab, 1) }) {
				return bad
			}
			return social.Verified(account, "smart_"+social.Digest([]string{account, entry, b.Record, b.Before, b.After})[:32])
		}
		if !check(p, 0) {
			return bad
		}
		if !initialized || action == "submit" {
			if !readWitness(ctx, p, b.CheckURL, func(tab *rod.Page) bool { return check(tab, 1) }) {
				return bad
			}
			baseline = lists
			initialized = true
		}
		return social.Success()
	}
}
