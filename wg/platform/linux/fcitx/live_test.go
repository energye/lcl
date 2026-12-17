//go:build linux && wglive

package fcitx

// VM 真机 live 探针（WG_LIVE=1 + 本机 fcitx5 在会话总线运行）：
// go test -c -tags wglive ./wg/platform/linux/fcitx -o fcitx.test
// 不在门禁内编译运行（需真实输入法环境），配方见 08 手册 §10。

import (
	"os"
	"testing"
)

func TestLiveEngineController(t *testing.T) {
	if os.Getenv("WG_LIVE") == "" {
		t.Skip("需要 WG_LIVE=1 与运行中的 fcitx5")
	}
	m := New()
	if err := m.Start(nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop()
	// 真实会话：建 IC 并 FocusIn（引擎信号只在有焦点时下发）。
	b := &binding{m: m, winID: 42}
	if err := m.ensureIC(b); err != nil {
		t.Fatalf("ensureIC: %v", err)
	}
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if _, err := conn.Call(service, b.path, icIface, "FocusIn"); err != nil {
		t.Fatalf("FocusIn: %v", err)
	}
	m.drain()
	engs := m.Engines()
	if len(engs) == 0 {
		t.Fatalf("Engines 为空（AvailableInputMethods 解析失败，err=%v）", m.LastError())
	}
	hasPinyin := false
	for _, e := range engs {
		if e.ID == "pinyin" {
			hasPinyin = true
		}
	}
	if !hasPinyin {
		t.Fatalf("引擎列表无 pinyin（共 %d 个）", len(engs))
	}
	t.Logf("engines=%d current=%q", len(engs), m.CurrentEngine())
	if err := m.SetEngine("pinyin"); err != nil {
		t.Fatalf("SetEngine(pinyin): %v", err)
	}
	m.drain()
	if got := m.CurrentEngine(); got != "pinyin" {
		t.Fatalf("CurrentEngine=%q，期望 pinyin", got)
	}
	if err := m.SetEngine("keyboard-us"); err != nil {
		t.Fatalf("SetEngine(keyboard-us): %v", err)
	}
	m.drain()
	if got := m.CurrentEngine(); got != "keyboard-us" {
		t.Fatalf("CurrentEngine=%q，期望 keyboard-us", got)
	}
	if err := m.Toggle(); err != nil {
		t.Fatalf("Toggle: %v", err)
	}
	m.drain()
	if err := m.Toggle(); err != nil {
		t.Fatalf("Toggle(back): %v", err)
	}
	m.drain()
	t.Logf("engine controller OK")
	// 候选导航 API（无候选列表时为空操作；按键路径走真实 IC）。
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
