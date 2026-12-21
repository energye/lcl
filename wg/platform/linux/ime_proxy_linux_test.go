//go:build linux

package linux

// 热切换代理单测：会话对象不变，切换只替换内部 Binding 并重放状态。

import (
	"errors"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

type fakeHost struct{}

func (fakeHost) Scale(uintptr) float32        { return 1 }
func (fakeHost) RequestFrame()                {}
func (fakeHost) RunOnUI(_ uintptr, fn func()) { fn() }

type fakeIMClient struct {
	v textinput.EditValue
}

func (c *fakeIMClient) Value() textinput.EditValue { return c.v }
func (c *fakeIMClient) InsertText(string)          {}
func (c *fakeIMClient) DeleteBackward()            {}
func (c *fakeIMClient) DeleteForward()             {}
func (c *fakeIMClient) SetComposingRegion(textinput.TextRange, string, textinput.CompositionStyle) {
}
func (c *fakeIMClient) CommitComposing(string)         {}
func (c *fakeIMClient) CancelComposing()               {}
func (c *fakeIMClient) PerformAction(textinput.Action) {}
func (c *fakeIMClient) CursorRect() geom.Rect          { return geom.Rect{} }

type fakeMethod struct {
	name    string
	started bool
	stopped chan struct{}
	binds   map[uintptr]*fakeBinding
	keys    []textinput.KeyInput
}

func newFakeMethod(name string) *fakeMethod {
	return &fakeMethod{name: name, stopped: make(chan struct{}), binds: map[uintptr]*fakeBinding{}}
}

func (m *fakeMethod) Start(textinput.Host) error { m.started = true; return nil }
func (m *fakeMethod) Prewarm() error             { return nil }
func (m *fakeMethod) Attach(win uintptr) (textinput.Binding, error) {
	b := &fakeBinding{m: m, win: win}
	m.binds[win] = b
	return b, nil
}
func (m *fakeMethod) Stop() {
	select {
	case <-m.stopped:
	default:
		close(m.stopped)
	}
}
func (m *fakeMethod) FilterKey(_ uintptr, in textinput.KeyInput) bool {
	m.keys = append(m.keys, in)
	return true
}
func (m *fakeMethod) Composing(uintptr) bool { return false }

type fakeBinding struct {
	m              *fakeMethod
	win            uintptr
	blur           bool
	detach         bool
	focused        bool
	carets         []geom.Rect
	texts          []string
	cursor, anchor int
}

func (b *fakeBinding) Focus(textinput.Client, textinput.InputType) error {
	b.focused = true
	return nil
}
func (b *fakeBinding) Blur()                { b.blur = true }
func (b *fakeBinding) SetCaret(r geom.Rect) { b.carets = append(b.carets, r) }
func (b *fakeBinding) Detach()              { b.detach = true }
func (b *fakeBinding) SetSurroundingText(text string, cur, anchor int) {
	b.texts = append(b.texts, text)
	b.cursor, b.anchor = cur, anchor
}
func (b *fakeBinding) RefreshCaret() {}

func newTestSwitchable(kind imeKind, factory func(imeKind) textinput.Method, pick func(imeKind) (imeKind, bool)) *switchableIM {
	p := &switchableIM{
		kind: kind, pinned: true, bindings: map[uintptr]*imeSwitchBinding{},
		newMethod: factory, selectFn: pick, interval: 10 * time.Millisecond,
	}
	p.current = factory(kind)
	return p
}

func TestSwitchReplaysBindingState(t *testing.T) {
	ibusM := newFakeMethod("ibus")
	fcitxM := newFakeMethod("fcitx")
	p := newTestSwitchable(imeKindIBus, func(k imeKind) textinput.Method {
		if k == imeKindIBus {
			return ibusM
		}
		return fcitxM
	}, func(cur imeKind) (imeKind, bool) { return imeKindFcitx, true })
	if err := p.Start(fakeHost{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	proxy, err := p.Attach(11)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	b := proxy.(*imeSwitchBinding)
	c := &fakeIMClient{}
	_ = b.Focus(c, textinput.InputText)
	b.SetCaret(geom.RectXYWH(3, 4, 2, 16))
	b.SetSurroundingText("你好", 2, 2)

	p.mu.Lock()
	p.pending = imeKindFcitx
	p.mu.Unlock()
	p.applyPending()

	if !ibusM.started || !fcitxM.started {
		t.Fatalf("后端未 Start: ibus=%v fcitx=%v", ibusM.started, fcitxM.started)
	}
	old := ibusM.binds[11]
	if old == nil || !old.blur || !old.detach {
		t.Fatalf("旧 binding 未 Blur/Detach: %+v", old)
	}
	newB := fcitxM.binds[11]
	if newB == nil || !newB.focused {
		t.Fatalf("新 binding 未重放 Focus")
	}
	if len(newB.carets) == 0 || newB.carets[0] != geom.RectXYWH(3, 4, 2, 16) {
		t.Fatalf("未重放 caret: %v", newB.carets)
	}
	if len(newB.texts) == 0 || newB.texts[0] != "你好" || newB.cursor != 2 || newB.anchor != 2 {
		t.Fatalf("未重放 surrounding: %+v %d/%d", newB.texts, newB.cursor, newB.anchor)
	}
	// 代理 Binding 对象不变，后续输入落到新后端。
	b.SetCaret(geom.RectXYWH(5, 6, 2, 16))
	if got := fcitxM.binds[11].carets; len(got) < 2 || got[1] != geom.RectXYWH(5, 6, 2, 16) {
		t.Fatalf("切换后 SetCaret 未转发新后端: %v", got)
	}
	if p.currentKind() != imeKindFcitx {
		t.Fatalf("kind=%v", p.currentKind())
	}
	if !p.FilterKey(11, textinput.KeyInput{KeyVal: 'n', Down: true}) {
		t.Fatalf("FilterKey 未转发新后端")
	}
	if len(fcitxM.keys) != 1 {
		t.Fatalf("新后端未收到按键: %v", fcitxM.keys)
	}
	select {
	case <-ibusM.stopped:
	case <-time.After(2 * time.Second):
		t.Fatalf("旧后端未异步 Stop")
	}
}

func TestSwitchAbortKeepsOldOnAttachError(t *testing.T) {
	bad := &badAttachMethod{fakeMethod: newFakeMethod("bad")}
	ok := newFakeMethod("ibus")
	p := newTestSwitchable(imeKindIBus, func(k imeKind) textinput.Method {
		if k == imeKindIBus {
			return ok
		}
		return bad
	}, nil)
	b, _ := p.Attach(1)
	if err := p.switchBackend(imeKindFcitx); err == nil {
		t.Fatalf("Attach 失败应中止切换")
	}
	if p.currentKind() != imeKindIBus {
		t.Fatalf("失败后应保留旧后端")
	}
	if b.(*imeSwitchBinding).inner == nil {
		t.Fatalf("失败后旧 inner 丢失")
	}
}

type badAttachMethod struct{ *fakeMethod }

func (m *badAttachMethod) Attach(uintptr) (textinput.Binding, error) {
	return nil, errors.New("attach fail")
}
