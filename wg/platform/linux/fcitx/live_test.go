//go:build linux && wglive

package fcitx

// VM 真机 live 探针（WG_LIVE=1 + 本机 fcitx5 在会话总线运行）：
// go test -c -tags wglive ./wg/platform/linux/fcitx -o fcitx.test
// 不在门禁内编译运行（需真实输入法环境），配方见 08 手册 §10。

import (
	"os"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

type probeClient struct{}

func (probeClient) Value() textinput.EditValue                                                 { return textinput.EditValue{} }
func (probeClient) InsertText(string)                                                          {}
func (probeClient) DeleteBackward()                                                            {}
func (probeClient) DeleteForward()                                                             {}
func (probeClient) SetComposingRegion(textinput.TextRange, string, textinput.CompositionStyle) {}
func (probeClient) CommitComposing(string)                                                     {}
func (probeClient) CancelComposing()                                                           {}
func (probeClient) PerformAction(textinput.Action)                                             {}
func (probeClient) CursorRect() geom.Rect                                                      { return geom.ZeroRect }

func waitForLive(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

func TestLiveEngineController(t *testing.T) {
	if os.Getenv("WG_LIVE") == "" {
		t.Skip("需要 WG_LIVE=1 与运行中的 fcitx5")
	}
	m := New()
	if err := m.Start(nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop()
	b, err := m.Attach(42)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if err := b.Focus(probeClient{}, textinput.InputText); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	var engs []textinput.Engine
	waitForLive(t, "Engines 非空", func() bool {
		engs = m.Engines()
		return len(engs) > 0
	})
	hasPinyin := false
	for _, e := range engs {
		if e.ID == "pinyin" {
			hasPinyin = true
		}
	}
	if !hasPinyin {
		t.Fatalf("引擎列表无 pinyin（共 %d 个）", len(engs))
	}
	if err := m.SetEngine("pinyin"); err != nil {
		t.Fatalf("SetEngine(pinyin): %v", err)
	}
	waitForLive(t, "CurrentEngine=pinyin", func() bool { return m.CurrentEngine() == "pinyin" })
	if err := m.SetEngine("keyboard-us"); err != nil {
		t.Fatalf("SetEngine(keyboard-us): %v", err)
	}
	waitForLive(t, "CurrentEngine=keyboard-us", func() bool { return m.CurrentEngine() == "keyboard-us" })
	if err := m.Toggle(); err != nil {
		t.Fatalf("Toggle: %v", err)
	}
	if err := m.Toggle(); err != nil {
		t.Fatalf("Toggle(back): %v", err)
	}
	t.Logf("engines=%d engine controller OK", len(engs))
	if err := m.PrevPage(); err != nil {
		t.Logf("PrevPage: %v", err)
	}
	if err := m.NextPage(); err != nil {
		t.Logf("NextPage: %v", err)
	}
	if err := m.SelectCandidate(0); err != nil {
		t.Logf("SelectCandidate: %v", err)
	}
	t.Logf("candidate API OK")
}
