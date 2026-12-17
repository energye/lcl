//go:build linux && wglive

package ibus

// VM 真机 live 探针（WG_LIVE=1 + 本机 ibus-daemon 运行）：
// go test -c -tags wglive ./wg/platform/linux/ibus -o ibus.test
// 不在门禁内编译运行（需真实输入法环境），配方见 08 手册 §10。

import (
	"os"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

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
	engs := m.Engines()
	if len(engs) == 0 {
		t.Fatalf("Engines 为空（GetEngines 解析失败，err=%v）", m.LastError())
	}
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
	t.Logf("engines=%d current=%q", len(engs), m.CurrentEngine())
	if err := m.SetEngine("libpinyin"); err != nil {
		t.Fatalf("SetEngine(libpinyin): %v", err)
	}
	if got := m.CurrentEngine(); got != "libpinyin" {
		t.Fatalf("CurrentEngine=%q，期望 libpinyin", got)
	}
	t.Logf("engine controller OK")
	// 属性/候选需要引擎实例已实现：走完整 Focus 路径（SetCapabilities→
	// FocusIn→SetEngine→属性注册），与应用聚焦一致。
	b, err := m.Attach(43)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if err := b.Focus(probeClient{}, textinput.InputText); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	m.drain()
	props := m.Properties()
	hasMode, hasPunct := false, false
	for _, pr := range props {
		t.Logf("prop id=%q label=%q active=%v", pr.ID, pr.Label, pr.Active)
		if pr.ID == "InputMode" {
			hasMode = true
		}
		if pr.ID == "mode.full_punct" {
			hasPunct = true
		}
	}
	if !hasMode || !hasPunct {
		t.Fatalf("属性列表缺少 InputMode/full_punct（共 %d 项）", len(props))
	}
	if err := m.ActivateProperty("mode.full_punct"); err != nil {
		t.Fatalf("ActivateProperty: %v", err)
	}
	if err := m.ActivateProperty("mode.full_punct"); err != nil {
		t.Fatalf("ActivateProperty(restore): %v", err)
	}
	if err := m.ClickCandidate(0, 1, 0); err != nil {
		t.Logf("CandidateClicked（无候选时的空操作）: %v", err)
	}
	t.Logf("property/candidate OK")
}
