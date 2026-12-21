//go:build linux && wglive

package ibus

// VM 真机 live 探针（WG_LIVE=1 + 本机 ibus-daemon 运行）：
// go test -c -tags wglive ./wg/platform/linux/ibus -o ibus.test
// 不在门禁内编译运行（需真实输入法环境），配方见 08 手册 §10。

import (
	"os"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// waitFor 轮询异步 IME 状态直到条件成立或超时。
func waitFor(t *testing.T, what string, cond func() bool) {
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

// probeClient 是 live 测试的最小 Client（属性/候选不依赖编辑内容）。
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

func TestLiveEngineController(t *testing.T) {
	if os.Getenv("WG_LIVE") == "" {
		t.Skip("需要 WG_LIVE=1 与运行中的 ibus-daemon")
	}
	m := New()
	if err := m.Start(nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop()
	var engs []textinput.Engine
	waitFor(t, "Engines 非空", func() bool {
		engs = m.Engines()
		return len(engs) > 0
	})
	hasLibpinyin := false
	for _, e := range engs {
		t.Logf("engine id=%q name=%q lang=%q", e.ID, e.Name, e.Language)
		if e.ID == "libpinyin" {
			hasLibpinyin = true
		}
	}
	if !hasLibpinyin {
		t.Fatalf("引擎列表无 libpinyin（共 %d 个）", len(engs))
	}
	if err := m.SetEngine("libpinyin"); err != nil {
		t.Fatalf("SetEngine(libpinyin): %v", err)
	}
	waitFor(t, "CurrentEngine=libpinyin", func() bool { return m.CurrentEngine() == "libpinyin" })
	t.Logf("engines=%d current=%q", len(engs), m.CurrentEngine())
	t.Logf("engine controller OK")
	// 能力位与 GTK3/Qt 同口径：候选/属性归 IBus 面板，客户端只收
	// preedit/focus/surrounding。这里验证 Ctrl+Space 触发器=切全局引擎
	// （IME↔键盘，面板顶栏随 GlobalEngineChanged 同步）。
	b, err := m.Attach(43)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if err := b.Focus(probeClient{}, textinput.InputText); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	waitFor(t, "Focus 后引擎就绪", func() bool { return m.CurrentEngine() != "" })
	down := textinput.KeyInput{KeyVal: keySpace, State: modControl, Down: true}
	up := textinput.KeyInput{KeyVal: keySpace, State: modControl | modReleased, Down: false}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		// Wayland 切换权归系统/合成器：焦点在 IME 时按键仍路由到 IME
		// 层（FilterKey=true），但应用不做 consumeTrigger 兜底；真实
		// 切换由合成器/系统绑定完成，测试进程无法合成该路径。
		if !m.FilterKey(43, down) {
			t.Fatalf("聚焦 IME 时按键应路由到 IME 层")
		}
		m.FilterKey(43, up)
		t.Logf("trigger: Wayland 按键路由 IME（切换归系统，未做应用层触发）")
	} else {
		if !m.FilterKey(43, down) {
			t.Fatalf("Ctrl+Space down 未消费")
		}
		var kb string
		waitFor(t, "Ctrl+Space 切键盘引擎", func() bool {
			kb = m.CurrentEngine()
			return isKeyboardEngine(kb)
		})
		m.FilterKey(43, up)
		if !m.FilterKey(43, down) {
			t.Fatalf("Ctrl+Space 第二次 down 未消费")
		}
		waitFor(t, "Ctrl+Space 切回 IME", func() bool { return m.CurrentEngine() == "libpinyin" })
		m.FilterKey(43, up)
		t.Logf("trigger: %s -> %s -> libpinyin", "libpinyin", kb)
	}
	if err := m.ClickCandidate(0, 1, 0); err != nil {
		t.Logf("CandidateClicked（无候选时的空操作）: %v", err)
	}
	t.Logf("trigger/candidate OK（属性/候选归面板）")
}
