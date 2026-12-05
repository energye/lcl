package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
)

// TestTextAreaEmptyScrollbarsHidden 空内容（含 placeholder）不得显示纵横
// 滚动条（Auto 默认）。真窗曾因重建时 hbarInit 未重置，新轨道默认可见。
func TestTextAreaEmptyScrollbarsHidden(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("请输入内容")
	ta.Width, ta.Height = 760, 140
	r.mount(ta)
	if ta.sb == nil || ta.sb.Visible() {
		t.Fatal("空内容纵向滚动条应隐藏")
	}
	if ta.hb == nil || ta.hb.Visible() {
		t.Fatal("空内容横向滚动条应隐藏")
	}
	// Auto 不显示即不占位：视口铺满内边距（文本贴边）。
	if ta.innerW != 760-2*ta.padX || ta.innerH != 140-2*ta.padY {
		t.Fatalf("空内容视口应铺满内边距: inner=%.1fx%.1f", ta.innerW, ta.innerH)
	}
	// 重建（页面二次 Build）后新条节点同样必须隐藏。
	ta.Build(r.ctx)
	if ta.hb == nil || ta.hb.Visible() {
		t.Fatal("重建后空内容横向滚动条应隐藏")
	}
}

// TestTextAreaScrollbarPolicies 滚动条策略：Always 始终显示；Never 不显示
// 但滚轮/键盘滚动能力保留。
func TestTextAreaScrollbarPolicies(t *testing.T) {
	// Always：空内容也显示。
	ra := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 140
	ta.VScrollbar, ta.HScrollbar = ScrollbarAlways, ScrollbarAlways
	ra.mount(ta)
	if !ta.sb.Visible() || !ta.hb.Visible() {
		t.Fatal("Always 策略应始终显示纵横滚动条")
	}
	barT, hT := ta.scroller.ThicknessPx(), ta.hscroller.ThicknessPx()
	if wantW := 360 - 2*ta.padX - (barT + taBarGap); ta.innerW != wantW {
		t.Fatalf("Always 视口宽应扣条占位 %.1f，实际 %.1f", wantW, ta.innerW)
	}
	if wantH := 140 - 2*ta.padY - (hT + taBarGap); ta.innerH != wantH {
		t.Fatalf("Always 视口高应扣条占位 %.1f，实际 %.1f", wantH, ta.innerH)
	}

	// Never：长行内容也不显示，但横向滚轮仍能滚动。
	rn := newControlRig()
	tn := NewTextArea("")
	tn.Width, tn.Height = 360, 140
	tn.Value = strings.Repeat("长行内容abcdef;", 100)
	tn.VScrollbar, tn.HScrollbar = ScrollbarNever, ScrollbarNever
	rn.mount(tn)
	if tn.sb.Visible() || tn.hb.Visible() {
		t.Fatal("Never 策略不应显示滚动条")
	}
	if tn.innerW != 360-2*tn.padX || tn.innerH != 140-2*tn.padY {
		t.Fatalf("Never 不应占位: inner=%.1fx%.1f", tn.innerW, tn.innerH)
	}
	before := tn.hOff
	rn.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(120, 0), Pos: geom.Pt(10, 10)})
	if tn.hOff <= before {
		t.Fatalf("Never 策略下横向滚轮应仍可滚动: %v -> %v", before, tn.hOff)
	}
}

// TestTextAreaCaretAutoScrollOnType 多行输入回车到视口底部后，插入符必须
// 整行可见（视口与纵向滚动条跟随），而不是被 rowsVisible 预取行"误判可见"。
func TestTextAreaCaretAutoScrollOnType(t *testing.T) {
	r, ta := mountTA(t, "")
	r.click(ta.padX+1, ta.padY+ta.lineH*0.5)
	e := ta.Editor()
	for i := 0; i < 12; i++ {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "\r"})
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "x"})
	}
	caretLine := e.LineOf(e.FocusPosition())
	top := ta.scrollPx
	cy := float32(caretLine) * ta.lineH
	if cy < top {
		t.Fatalf("插入符在视口上方: caret=%d top=%v scrollPx=%v", caretLine, top, ta.scrollPx)
	}
	if cy+ta.lineH > top+ta.innerH {
		t.Fatalf("插入符未整行在视口内: caretViewY=%.1f bottom=%.1f innerH=%.1f（scrollPx=%v）",
			cy-top, cy+ta.lineH-top, ta.innerH, ta.scrollPx)
	}
	if ta.scrollPx <= 0 {
		t.Fatal("回车到视口底部后视口应自动下滚")
	}
	if got := ta.scroller.Value; got != ta.scrollPx {
		t.Fatalf("纵向滚动条未跟随: value=%.1f want=%.1f", got, ta.scrollPx)
	}
	// 文档末尾：偏移必须按**新**内容高收口（增行后不等布局即可见末行）。
	maxPx := float32(e.LineCount())*ta.lineH - ta.innerH
	if maxPx < 0 {
		maxPx = 0
	}
	if ta.scrollPx != maxPx {
		t.Fatalf("末尾偏移未收口: scrollPx=%.1f want=%.1f", ta.scrollPx, maxPx)
	}
	if got := ta.view.ScrollOffset(); got != ta.scrollPx {
		t.Fatalf("视口偏移滞后于 scrollPx: view=%.1f want=%.1f（末行不可见/需再滚的根因）", got, ta.scrollPx)
	}
	if n := ta.nodes[e.LineCount()-1]; n == nil {
		t.Fatal("最后一行节点未创建")
	}
}

// TestTextAreaRebuildKeepsScrollbarPolicy 重建后策略仍生效（Always 重建
// 后仍显示；Auto 空内容重建后仍隐藏由 EmptyScrollbarsHidden 覆盖）。
func TestTextAreaRebuildKeepsScrollbarPolicy(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 140
	ta.VScrollbar, ta.HScrollbar = ScrollbarAlways, ScrollbarAlways
	r.mount(ta)
	for i := 0; i < 2; i++ {
		ta.Build(r.ctx)
		if !ta.sb.Visible() || !ta.hb.Visible() {
			t.Fatalf("第 %d 次重建后 Always 策略失效", i+1)
		}
	}
}

// TestTextAreaScrollbarThicknessFromConfig 滚动条粗细可自定义：占位与
// 轨道厚度都从组件配置取，不写死常数。
func TestTextAreaScrollbarThicknessFromConfig(t *testing.T) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 140
	ta.ScrollbarThickness = 12
	ta.Value = strings.Repeat("行内容abcdef;\n", 100)
	r.mount(ta)
	if got := ta.scroller.ThicknessPx(); got != 12 {
		t.Fatalf("滚动条实际厚度应为配置 12，实际 %v", got)
	}
	if !ta.needV {
		t.Fatal("溢出内容应显示纵向条")
	}
	wantW := 360 - 2*ta.padX - (12 + taBarGap)
	if ta.innerW != wantW {
		t.Fatalf("视口宽应按配置厚度占位 %.1f，实际 %.1f", wantW, ta.innerW)
	}
}
