//go:build linux

package linux

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

type registryBinding struct{ win uintptr }

func (b *registryBinding) Focus(textinput.Client, textinput.InputType) error { return nil }
func (b *registryBinding) Blur()                                             {}
func (b *registryBinding) SetCaret(geom.Rect)                                {}
func (b *registryBinding) Detach()                                           {}

type registryMethod struct {
	host     textinput.Host
	attaches []uintptr
	stopped  bool
}

func (m *registryMethod) Start(h textinput.Host) error { m.host = h; return nil }
func (m *registryMethod) Prewarm() error               { return nil }
func (m *registryMethod) Attach(win uintptr) (textinput.Binding, error) {
	m.attaches = append(m.attaches, win)
	return &registryBinding{win: win}, nil
}
func (m *registryMethod) Stop() { m.stopped = true }

// TestAttachTextInputHostRegistry 验证 B3 每线程宿主导航：
// 两个窗口共享线程服务但路由互不串；Close 后宿主移除、最后窗口停后端。
func TestAttachTextInputHostRegistry(t *testing.T) {
	fm := &registryMethod{}
	uiCalls := 0
	mk := func(scale float32, display string) TextInputHost {
		return TextInputHost{
			ScaleFn:    func() float32 { return scale },
			Display:    display,
			UIFn:       func(fn func()) { uiCalls++; fn() },
			ClientSide: true,
		}
	}
	s1, err := AttachTextInput(9101, fm, mk(2, "wayland:wayland-0"))
	if err != nil || s1 == nil {
		t.Fatalf("attach win1: %v", err)
	}
	s2, err := AttachTextInput(9102, fm, mk(3, "x11::0"))
	if err != nil || s2 == nil {
		s1.Close()
		t.Fatalf("attach win2: %v", err)
	}
	if len(fm.attaches) != 2 {
		t.Fatalf("后端 Attach 次数=%d", len(fm.attaches))
	}
	h := fm.host
	if h == nil {
		s1.Close()
		s2.Close()
		t.Fatal("Method.Start 未收到 Host")
	}
	hd := h.(textinput.HostDisplay)
	if got := hd.HostDisplay(9101); got != "wayland:wayland-0" {
		t.Errorf("win1 display=%q", got)
	}
	if got := hd.HostDisplay(9102); got != "x11::0" {
		t.Errorf("win2 display=%q", got)
	}
	if got := h.Scale(9101); got != 2 {
		t.Errorf("win1 scale=%v", got)
	}
	if got := h.Scale(9102); got != 3 {
		t.Errorf("win2 scale=%v", got)
	}
	if cs, ok := h.(textinput.HostClientSideCandidates); !ok || !cs.ClientSideCandidates(9101) {
		t.Error("win1 客户端候选标志丢失")
	}
	h.(textinput.HostUIA).RunOnUI(9101, func() {})
	if uiCalls != 1 {
		t.Errorf("RunOnUI 未路由到窗口 UIFn: %d", uiCalls)
	}

	s1.Close()
	if got := hd.HostDisplay(9101); got != "" {
		t.Errorf("win1 Close 后宿主未移除: %q", got)
	}
	if got := hd.HostDisplay(9102); got != "x11::0" {
		t.Errorf("win2 被他窗 Close 影响: %q", got)
	}
	s2.Close()
	if len(fm.attaches) != 2 {
		t.Fatalf("异常重复 Attach")
	}
	if !fm.stopped {
		t.Error("最后窗口关闭后线程后端未 Stop")
	}
	hostsMu.Lock()
	n := len(hostsByTID)
	hostsMu.Unlock()
	if n != 0 {
		t.Errorf("线程宿主表未清理: %d", n)
	}
}
