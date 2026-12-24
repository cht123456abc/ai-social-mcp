package xiaohongshu

import (
	"testing"
	"time"

	"github.com/go-rod/rod"
)

func TestPublishRoute(t *testing.T) {
	for _, raw := range []string{creatorPublishURL, creatorTabSwitchURL} {
		if ok, _ := creatorPublishRoute(raw); !ok {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{
		"https://creator.xiaohongshu.com/publish/publish-other",
		"https://creator.xiaohongshu.com:8443/publish/publish?source=official",
		"https://other@creator.xiaohongshu.com/publish/publish?source=official",
		creatorPublishURL + "#draft", creatorPublishURL + "&noteId=old",
		creatorTabSwitchURL + "&noteId=old", creatorPublishURL + "&from=draft",
	} {
		if ok, _ := creatorPublishRoute(raw); ok {
			t.Fatal(raw)
		}
	}
}

func testPublishGuards(t *testing.T, p *rod.Page) {
	remove, err := p.EvalOnNewDocument(publishGuard)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	open := func() {
		p.MustNavigate(creatorPublishURL).MustWaitLoad()
	}
	start := `()=>window.__socialPublish('start',{account:'test-xhs',badge:{Name:'测试',Avatar:'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=='},tab:'上传图文',video:false,count:2,
    title:'title',body:'content',tags:[],original:false,ai:false,visibility:'仅自己可见'})`
	t.Run("video_preview", func(t *testing.T) {
		open()
		if !p.MustEval(`() => {
          if(!window.__socialPublish('start',{account:'test-xhs',badge:{Name:'测试',Avatar:document.querySelector('.user_avatar').currentSrc},tab:'上传视频',video:true,count:1}))return false
          const i=window.__socialPublish('input',{name:'v.mp4',size:1}), dt=new DataTransfer()
          dt.items.add(new File(['v'],'v.mp4'))
          i.files=dt.files
          i.dispatchEvent(new Event('change',{bubbles:true}))
          document.querySelectorAll('.creator-tab,.upload-content').forEach(e=>e.remove())
          document.body.insertAdjacentHTML('beforeend','<div class="user-info">预览</div><div class="cover-container"><input class="upload-input" type=file accept=".mp4"></div><video class="exact-video"></video>')
          const v=document.querySelector('video')
          v.src=URL.createObjectURL(i.files[0])
          Object.defineProperty(v,'currentSrc',{get:()=>v.src})
          if(!window.__socialPublish('edit'))return false
          v.src=URL.createObjectURL(new File(['v'],'v.mp4'))
          return !window.__socialPublish('edit')
        }`).Bool() {
			t.Fatal("video preview must match the selected file")
		}
	})
	t.Run("creator_mismatch", func(t *testing.T) {
		open()
		p.MustEval(`()=>window.__INITIAL_STATE__.user.userInfo.value.userId='another'`)
		if p.MustEval(start).Bool() {
			t.Fatal("wrong creator before upload")
		}
	})
	t.Run("multiple_inputs", func(t *testing.T) {
		open()
		if !p.MustEval(start).Bool() {
			t.Fatal("tab not selected")
		}
		if p.MustEval(`()=>{const i=document.querySelector('input');i.after(i.cloneNode());return !!window.__socialPublish('input',{})}`).Bool() {
			t.Fatal("duplicate upload target")
		}
	})
	for _, variant := range []string{"scope", "owner", "badge", "target", "route", "title", "body", "duplicate", "capture",
		"album_ok", "component", "closed", "light", "ambiguous", "album_before_arm", "album_reorder", "album_replace", "album_capture"} {
		t.Run(variant, func(t *testing.T) {
			open()
			if !p.MustEval(start).Bool() {
				t.Fatal("tab not selected")
			}
			p.MustEval(`() => {
    for(const name of ['x.png','y.png']){
      const i=window.__socialPublish('input',{name,size:1})
      const dt=new DataTransfer()
      dt.items.add(new File([name[0]],name))
      i.files=dt.files
      i.dispatchEvent(new Event('change',{bubbles:true}))
      const preview=document.createElement('div')
      preview.className='pr'
      preview.textContent=name
      document.querySelector('.img-preview-area').append(preview)
    }
    if(!window.__socialPublish('edit'))throw Error('album not ready')
    document.querySelector('.d-input input').value='title'
    document.querySelector('[role=textbox]').innerText='content'
    document.querySelector('.d-select-content').innerText='仅自己可见'
    const b=document.querySelector('button')
    b.disabled=false
    window.clicks=0
    b.onclick=()=>window.clicks++
    b.click()
   }`)
			if variant == "album_before_arm" {
				p.MustEval(`()=>document.querySelector('.pr').textContent='other.png'`)
				if _, err := armPublish(p); err == nil {
					t.Fatal("replaced image accepted before arming")
				}
				return
			}
			if variant == "component" || variant == "closed" || variant == "light" || variant == "ambiguous" {
				p.MustEval(`mode=>{
     const b=document.querySelector('button'),host=document.createElement('xhs-publish-btn')
     host.style.display="inline-block"
     b.replaceWith(host)
     const save=document.createElement('button')
     save.textContent='暂存离开'
     save.onclick=()=>window.clicks+=10
     const root=mode==='light'?host:host.attachShadow({mode:mode==='component'?'open':'closed'})
     root.append(save,b)
     if(mode==='ambiguous')root.append(b.cloneNode(true))
    }`, variant)
			}
			fn, err := armPublish(p)
			if variant == "ambiguous" {
				if err == nil {
					t.Fatal("ambiguous publish buttons")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			p.MustEval(`variant=>{
    const b=document.querySelector('button')
    const first=document.querySelector('.pr')
    const reset=()=>document.querySelector('.d-select-content').innerText='公开可见'
    switch(variant){
     case 'scope':reset();break
     case 'owner':window.__INITIAL_STATE__.user.userInfo.value.userId='another';break
     case 'badge':document.querySelector('.user-info').innerText='wrong';break
     case 'target':b.replaceWith(b.cloneNode(true));break
     case 'route':history.pushState(null,'','/publish/publish-other');break
     case 'title':document.querySelector('.d-input input').value='changed';break
     case 'body':document.querySelector('[role=textbox]').innerText='changed';break
     case 'duplicate':b.after(b.cloneNode(true));break
     case 'capture':document.addEventListener('click',reset,true);break
     case 'album_reorder':first.parentElement.append(first);break
     case 'album_replace':first.replaceWith(first.cloneNode(true));break
     case 'album_capture':document.addEventListener('click',()=>first.textContent='other.png',true);break
    }
   }`, variant)
			if variant == "album_ok" || variant == "component" || variant == "closed" || variant == "light" {
				for want := 1; want <= 2; want++ {
					if err := clickPublish(p, fn); err != nil || p.MustEval(`()=>window.clicks`).Int() != want {
						t.Fatalf("click %d: %v", want, err)
					}
				}
				return
			}
			if clickPublish(p, fn) == nil || p.MustEval(`()=>window.clicks`).Int() != 0 {
				t.Fatal("unsafe submit")
			}
		})
	}
	t.Run("delayed_success", func(t *testing.T) {
		open()
		badge := creatorBadge{Name: "测试", Avatar: p.MustEval(`()=>document.querySelector(".user_avatar").currentSrc`).Str()}
		p.MustEval(`()=>{history.replaceState(null,'','/publish/success?source=official&noteId=new');setTimeout(()=>document.body.insertAdjacentHTML('beforeend','<div class="publish-success">发布成功！</div>'),200)}`)
		if id, ok := publishReceipt(p, fixtureAccount, badge); !ok || id != "new" {
			t.Fatal("missed delayed success")
		}
		p.MustEval(`()=>document.querySelector(".publish-success").dataset.noteId="wrong"`)
		if _, ok := publishReceipt(p, fixtureAccount, badge); ok {
			t.Error("conflicting evidence")
		}
	})
	t.Run("redirect_without_receipt", func(t *testing.T) {
		open()
		p.MustEval(`()=>history.replaceState(null,'','/publish/success?noteId=old')`)
		short := p.Timeout(500 * time.Millisecond)
		defer short.CancelTimeout()
		if _, ok := publishReceipt(short, fixtureAccount, creatorBadge{Name: "测试", Avatar: "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="}); ok {
			t.Fatal("route alone confirmed publication")
		}
	})
}
