//go:build gateprobe

package probes

// Linux IME 双后端契约探针（跨平台，Windows 门禁执行）：
//
//  1. 服务级可选控制器透传：EngineController / PropertyController /
//     CandidateController（后端实现与否决定 Service 返回 nil）。
//  2. 编辑器契约：preedit 游标（CompositionStyle.Cursor）、分段样式映射、
//     周边文本排除组合串、引擎侧周边删除（DeleteSurroundingText）、
//     任意区间删除与组合区间收缩。
//
// 真实后端语义（ibus/fcitx live）在 VM 内由 wglive 测试与验收脚本覆盖。

import (
	"testing"

	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/textinput"
)

// ctlMethod 同时实现三款可选控制器（模拟 IBus/fcitx 后端）。
type ctlMethod struct {
	*textinput.FakeMethod
	engines  []textinput.Engine
	props    []textinput.Property
	curEng   string
	activated string
}

func (m *ctlMethod) Engines() []textinput.Engine          { return m.engines }
func (m *ctlMethod) CurrentEngine() string               { return m.curEng }
func (m *ctlMethod) SetEngine(id string) error           { m.curEng = id; return nil }
func (m *ctlMethod) Toggle() error                       { return nil }
func (m *ctlMethod) Properties() []textinput.Property    { return m.props }
func (m *ctlMethod) ActivateProperty(id string) error    { m.activated = id; return nil }
func (m *ctlMethod) PrevPage() error                     { return nil }
func (m *ctlMethod) NextPage() error                     { return nil }
func (m *ctlMethod) SelectCandidate(index int) error     { return nil }
func (m *ctlMethod) ClickCandidate(i, b, s int) error    { return nil }

func TestProbeLinuxIMEControlPassthrough(t *testing.T) {
	cm := &ctlMethod{FakeMethod: textinput.NewFakeMethod(),
		engines: []textinput.Engine{{ID: "pinyin", Name: "拼音"}},
		props:   []textinput.Property{{ID: "InputMode", Label: "英文", Enabled: true}},
	}
	svc := textinput.NewService(nil, cm)
	ec := svc.EngineController()
	if ec == nil || len(ec.Engines()) != 1 || ec.Engines()[0].ID != "pinyin" {
		t.Fatal("EngineController 透传失败")
	}
	if err := ec.SetEngine("keyboard-us"); err != nil || cm.curEng != "keyboard-us" {
		t.Fatal("SetEngine 未生效")
	}
	pc := svc.PropertyController()
	if pc == nil || len(pc.Properties()) != 1 {
		t.Fatal("PropertyController 透传失败")
	}
	if err := pc.ActivateProperty("InputMode"); err != nil || cm.activated != "InputMode" {
		t.Fatal("ActivateProperty 未生效")
	}
	if svc.CandidateController() == nil {
		t.Fatal("CandidateController 透传失败")
	}
	// 未实现控制器的后端应返回 nil。
	plain := textinput.NewService(nil, textinput.NewFakeMethod())
	if plain.EngineController() != nil || plain.PropertyController() != nil || plain.CandidateController() != nil {
		t.Fatal("无控制器后端应返回 nil")
	}
}

func TestProbeLinuxIMECompositionContract(t *testing.T) {
	e := input.NewTextEditor(false)
	e.InsertText("ab")
	c := input.TextInputClientOf(e)

	// 组合串插入 + 游标停在串首（fcitx pinyin cursor=0）。
	c.SetComposingRegion(textinput.RangeOf(2, 2), "ni hao", textinput.CompositionStyle{
		Underline: true,
		Cursor:    0,
		Clauses: []textinput.CompositionClause{
			{Range: textinput.RangeOf(0, 6), Kind: textinput.ClauseConverted},
		},
	})
	v := e.Value()
	if v.Text != "abni hao" {
		t.Fatalf("组合文本=%q", v.Text)
	}
	if v.Composing != input.RangeOf(2, 8) {
		t.Fatalf("组合区间=%v", v.Composing)
	}
	if v.Selection.Start != 2 || v.Selection.End != 2 {
		t.Fatalf("组合游标=%v，期望停在串首 2", v.Selection)
	}
	if got := e.ComposingClauses(); len(got) != 1 || got[0].Kind != input.CompClauseConverted {
		t.Fatalf("分段映射=%v", got)
	}

	// 周边文本排除组合串，光标落在组合起点。
	p, ok := c.(textinput.SurroundingTextProvider)
	if !ok {
		t.Fatal("TextInputClient 未实现 SurroundingTextProvider")
	}
	text, sel, ok := p.SurroundingText()
	if !ok || text != "ab" || sel.Start != 2 || sel.End != 2 {
		t.Fatalf("周边文本=%q sel=%v，期望 ab 且光标 2", text, sel)
	}

	// 引擎侧周边删除（光标前 1 字符）→ 组合区间随之收缩。
	d, ok := c.(textinput.SurroundingTextDeleter)
	if !ok {
		t.Fatal("TextInputClient 未实现 SurroundingTextDeleter")
	}
	d.DeleteSurroundingText(-1, 1)
	v = e.Value()
	if v.Text != "ani hao" {
		t.Fatalf("周边删除后文本=%q", v.Text)
	}
	if v.Composing != input.RangeOf(1, 7) {
		t.Fatalf("周边删除后组合区间=%v", v.Composing)
	}

	// 提交后任意区间删除（光标前 2 字符=你好）。
	c.CommitComposing("你好")
	d.DeleteSurroundingText(-2, 2)
	if got := e.Value().Text; got != "a" {
		t.Fatalf("提交后删除文本=%q，期望 a", got)
	}
}
