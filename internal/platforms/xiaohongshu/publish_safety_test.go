package xiaohongshu

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

func TestPublishSnapshots(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := newRodSession(root, "unused", true)
	d.Acquire(time.Second)
	defer d.Release()
	c := social.Command{Op: "publish_content"}
	for _, key := range []string{"a", "b"} {
		dir := filepath.Join(root, "media", key)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "same.jpg")
		if err := os.WriteFile(path, []byte(key), 0600); err != nil {
			t.Fatal(err)
		}
		c.Images = append(c.Images, path)
	}
	fp := c
	if err := d.Fingerprint(t.Context(), &fp); err != nil {
		t.Fatal(err)
	}
	dir := d.uploadDir
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 || len(d.uploads) != 2 {
		t.Fatal("missing private upload directory")
	}
	for i, key := range []string{"a", "b"} {
		if err := os.WriteFile(c.Images[i], []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		b, e := os.ReadFile(d.uploads[i])
		if e != nil || string(b) != key || filepath.Base(d.uploads[i]) != "same.jpg" || fp.Images[i] != fmt.Sprintf("%x", sha256.Sum256(b)) {
			t.Fatal("snapshot mismatch")
		}
	}
	d.Release()
	d.Acquire(time.Second)
	if _, err := os.Stat(dir); !os.IsNotExist(err) || len(d.uploads) > 0 {
		t.Fatal("release retained snapshot")
	}
}

func TestPublishRoute(t *testing.T) {
	if ok, _ := creatorPublishRoute(creatorPublishURL); !ok {
		t.Fatal("expected exact route")
	}
	for _, raw := range []string{
		"https://creator.xiaohongshu.com/publish/publish-other",
		"https://creator.xiaohongshu.com:8443/publish/publish?source=official",
		"https://other@creator.xiaohongshu.com/publish/publish?source=official",
		creatorPublishURL + "#draft", creatorPublishURL + "&noteId=old",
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
		"album_ok", "album_before_arm", "album_reorder", "album_replace", "album_capture"} {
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
			fn, err := armPublish(p)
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
			if variant == "album_ok" {
				if clickPublish(p, fn) != nil || p.MustEval(`()=>window.clicks`).Int() != 1 {
					t.Fatal("expected exactly one album submission")
				}
				return
			}
			if clickPublish(p, fn) == nil || p.MustEval(`()=>window.clicks`).Int() != 0 {
				t.Fatal("unsafe submit")
			}
		})
	}
	t.Run("redirect_without_receipt", func(t *testing.T) {
		open()
		p.MustEval(`()=>history.replaceState(null,'','/publish/success?noteId=old')`)
		if publishReceipt(p, fixtureAccount, creatorBadge{Name: "测试", Avatar: "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="}) != "" {
			t.Fatal("route alone confirmed publication")
		}
	})
}
