package xiaohongshu

import (
	"context"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

const managerURL = "https://" + creatorHost + "/new/note-manager"

type managedNote struct {
	ID, Title, Visibility, Status, Published string
}

func (n managedNote) evidence() []string { return []string{n.ID, n.Title, n.Visibility} }

// A management row alone (even one with the same title) cannot prove a submission.
func matchManaged(rows map[string]managedNote, proof string) (string, string) {
	var found managedNote
	for _, n := range rows {
		if n.Visibility != "" && social.Digest(n.evidence()) == proof {
			found = n
		}
	}
	if found.ID == "" {
		return "", "management_unconfirmed"
	}
	switch found.Status {
	case "", "已发布", "审核通过":
		return found.ID, "verified"
	case "审核中", "处理中", "发布中", "转码中":
		return "", "processing"
	case "未通过", "审核未通过", "发布失败", "已下架":
		return "", "rejected"
	default:
		return "", "management_unconfirmed"
	}
}

// The current success page omits the note ID. Only link a single new
// matching card in the same account and submission window.
func newManagedID(before, after map[string]managedNote, in publication.Post, start, end time.Time) string {
	const minute = "2006-01-02 15:04"
	var id string
	for _, n := range after {
		if _, old := before[n.ID]; old || n.Title != in.Title {
			continue
		}
		if id != "" || n.Visibility != in.Visibility || n.Published < start.Format(minute) || n.Published > end.Format(minute) {
			return ""
		}
		id = n.ID
	}
	return id
}

// Both snapshots use the original account's leased page.
func readManaged(ctx context.Context, p *rod.Page, account string, badge creatorBadge) (map[string]managedNote, string) {
	tab := p.Context(ctx).Timeout(12 * time.Second)
	defer tab.CancelTimeout()
	if tab.Navigate(managerURL) != nil {
		return nil, "management_unavailable"
	}
	return managedRows(tab.GetContext(), tab, account, badge)
}
func managedRows(ctx context.Context, p *rod.Page, account string, badge creatorBadge) (map[string]managedNote, string) {
	tab := p.Context(ctx).Timeout(8 * time.Second)
	defer tab.CancelTimeout()
	for tab.GetContext().Err() == nil {
		var rows []managedNote
		val, err := tab.Eval(managementRows, managerURL, account, badge)
		if err == nil && val.Value.Unmarshal(&rows) == nil && rows != nil {
			byID := make(map[string]managedNote, len(rows))
			for _, n := range rows {
				if n.ID == "" || byID[n.ID].ID != "" {
					return nil, "management_conflict"
				}
				byID[n.ID] = n
			}
			return byID, ""
		}
		select {
		case <-tab.GetContext().Done():
		case <-time.After(250 * time.Millisecond):
		}
	}
	return nil, "management_unavailable"
}

func managementReceipt(ctx context.Context, p *rod.Page, account string, badge creatorBadge, proof string, rows map[string]managedNote) (string, string) {
	if rows == nil {
		var stage string
		rows, stage = readManaged(ctx, p, account, badge)
		if stage != "" {
			return "", stage
		}
	}
	id, stage := matchManaged(rows, proof)
	if id != "" && identify(ctx, p).Account != account {
		return "", "account_unconfirmed"
	}
	return id, stage
}

func review(ctx context.Context, v social.View, old social.Result, args map[string]any) string {
	proof, _ := old.Data["review_digest"].(string)
	if len(args) != 0 || old.Action != publication.Action || old.Account != v.Account {
		return ""
	}
	red, _ := v.Identity.Data["red_id"].(string)
	if red == "" {
		prior, r := publishProfile(ctx, v.Page, v.Account)
		if r.Code != "" {
			return ""
		}
		red = prior.ProfileRedID
	}
	badge, err := creatorIdentity(v.Page, red)
	if err != nil {
		return ""
	}
	id, _ := managementReceipt(ctx, v.Page, v.Account, badge, proof, nil)
	return id
}

const managementRows = `(url,account,badge)=>{
 if(location.href!==url||window!==top||document.readyState!=='complete'||document.querySelector('.login-container,.captcha-container,[aria-busy=true]'))return null
 const u=window.__INITIAL_STATE__?.user?.userInfo, me=u?.value??u?._value??u
 if(me&&(me.guest||(me.userId||me.user_id)!==account||(me.user_id&&me.user_id!==account)))return null
 const shown=(sel,parent=document)=>[...parent.querySelectorAll(sel)].filter(e=>e.getClientRects().length&&e.checkVisibility({visibilityProperty:true,opacityProperty:true})&&!e.closest('[aria-hidden=true],[inert]'))
 const users=shown('.user-info')
 if(users.length>1)return [{}]
 if(users.length!==1||users[0].innerText.trim()!==badge.Name)return null
 const imgs=shown('img.user_avatar,.user_avatar img',users[0])
 if(imgs.length!==1||imgs[0].currentSrc!==badge.Avatar)return null
 const cards=shown('.note-card,.note-item,[data-note-id]')
 const empty=shown('.empty,.empty-text,.empty-state,.notes-container div').some(el=>!el.closest('.note-card,.note-item,[data-note-id]')&&/^(暂无笔记|还没有发布笔记)[。！!]?$/.test(el.innerText.trim()))
 if(empty&&cards.length)return [{}]
 if(!cards.length)return empty?[]:null
 return cards.map(row=>{
  const ids=new Set([row.dataset.noteId].filter(Boolean))
  try{
   const id=JSON.parse(row.dataset.impression||'null')?.noteTarget?.value?.noteId
   if(id)ids.add(id)
  }catch{return {}}
  for(const a of row.querySelectorAll('a[href*="/explore/"]')){
   const u=new URL(a.href), id=u.pathname.match(/^\/explore\/([a-zA-Z0-9_-]+)$/)?.[1]
   if(u.origin!=='https://www.xiaohongshu.com'||!id)return {}
   ids.add(id)
  }
  const titles=shown('.note-card__title,.note-title,.title',row)
  const tags=shown('.note-card__tag,.note-card__cover-badge,.note-card__row--tags span',row).map(el=>el.innerText.trim())
  const scopes=new Set(shown('.visibility,.note-visibility,.note-card__visibility,.permission,.permission_msg',row).map(el=>el.innerText.trim()))
  const status=new Set(shown('.status,.note-status,.note-card__status',row).map(el=>el.innerText.trim()))
  for(const text of tags){
   if(['公开可见','仅自己可见','仅互关好友可见','私密'].includes(text))scopes.add(text==='私密'?'仅自己可见':text)
   if(/审核|未通过|处理中|发布中|转码中|失败|下架|草稿/.test(text))status.add(text)
  }
  const id=[...ids][0]
  if(ids.size!==1||typeof id!=='string'||!/^[a-zA-Z0-9_-]{1,128}$/.test(id)||titles.length!==1||scopes.size>1||status.size>1)return {}
  const published=row.innerText.split('\n').find(t=>/^\d{4}-\d\d-\d\d \d\d:\d\d$/.test(t))||''
  return {id,published,title:titles[0].innerText.trim(),visibility:[...scopes][0]||'',status:[...status][0]||''}
 })
}`
