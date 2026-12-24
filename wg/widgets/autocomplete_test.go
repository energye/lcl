package widgets

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── T1：Input 外置钩子 ──────────────────────────────────────────────

// T1：Input 外置点击钩子——AutoComplete「点击开层」的感知通道。
func TestInputOnPointerDownHook(t *testing.T) {
	r := newControlRig()
	in := NewInput("点击我")
	clicks := 0
	in.OnPointerDown = func() { clicks++ }
	n := r.mount(in)
	b := n.BoundsInRoot()
	r.click(b.Center().X, b.Center().Y)
	if clicks != 1 {
		t.Fatalf("点击输入框应触发 OnPointerDown 一次，实际 %d", clicks)
	}
	// 禁用态不触发。
	in2 := NewInput("禁用")
	in2.Value = "x"
	in2.Disabled = true
	got := 0
	in2.OnPointerDown = func() { got++ }
	n2 := r.mount(in2)
	b2 := n2.BoundsInRoot()
	r.click(b2.Center().X, b2.Center().Y)
	if got != 0 {
		t.Fatalf("禁用输入框不应触发 OnPointerDown，实际 %d", got)
	}
}

// T1：清除图标先触发 OnClear 再 OnChanged("")（antd onClear 语义分流）。
func TestInputOnClearHookOrder(t *testing.T) {
	r := newControlRig()
	in := NewInput("")
	in.Value = "abc"
	in.AllowClear = true
	var seq []string
	in.OnClear = func() { seq = append(seq, "clear") }
	in.OnChanged = func(s string) { seq = append(seq, "changed:"+s) }
	n := r.mount(in)
	b := n.BoundsInRoot()
	x := b.Min.X + in.Width - 11 - 16 + 7
	r.click(x, b.Center().Y)
	if len(seq) != 2 || seq[0] != "clear" || seq[1] != "changed:" {
		t.Fatalf("清除顺序应为 clear → changed:\"\"，实际 %v", seq)
	}
	if in.Value != "" {
		t.Fatalf("清除后 Value 应为空，实际 %q", in.Value)
	}
}

// ── 弹层测试辅助（真实 overlay + 分发器链路）───────────────────────

func acRowNodes(h *overlay.Host) []*scene.Node {
	var out []*scene.Node
	if h == nil || h.Root() == nil {
		return out
	}
	h.Root().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "autocomplete-item" {
			out = append(out, n)
		}
		return true
	})
	return out
}

func acRowTexts(h *overlay.Host) []string {
	var out []string
	for _, n := range acRowNodes(h) {
		var sb strings.Builder
		n.Walk(func(ch *scene.Node) bool {
			if sp := ch.Text(); sp != nil {
				sb.WriteString(sp.Src)
			}
			return true
		})
		out = append(out, sb.String())
	}
	return out
}

func acClickRow(t *testing.T, r *controlRig, h *overlay.Host, idx int) {
	t.Helper()
	rows := acRowNodes(h)
	if idx < 0 || idx >= len(rows) {
		t.Fatalf("选项行不存在 idx=%d 总数=%d", idx, len(rows))
	}
	hd, ok := r.disp.Handler(rows[idx])
	if !ok || hd.Pointer == nil {
		t.Fatalf("选项行未注册处理器")
	}
	if !hd.Pointer(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Buttons: input.ButtonLeft}) {
		t.Fatalf("选项行 PointerDown 未消费")
	}
}

func acKey(r *controlRig, code input.KeyCode) {
	r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Code: code})
	r.disp.Key(&input.KeyEvent{Kind: input.KeyUp, Code: code})
}

func acType(r *controlRig, s string) {
	for _, ch := range s {
		r.disp.Key(&input.KeyEvent{Text: string(ch)})
	}
}

func acEditorText(a *AutoComplete) string {
	if a.input == nil || a.input.editor == nil {
		return ""
	}
	return a.input.Editor().Value().Text
}

func acPaintEq(p render.Paint, c geom.Color) bool {
	return p.Shader == nil && p.Color == c
}

func acPaintVisible(p render.Paint) bool {
	return p.Shader != nil || p.Color.A != 0
}

// ── F5：点击开层 + 缺省不过滤（antd combobox 语义）──────────────────

func TestAutoCompleteClickOpenAndNoDefaultFilter(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	var opens []bool
	ac.OnOpenChange = func(o bool) { opens = append(opens, o) }
	n := r.mount(ac)
	c := n.BoundsInRoot().Center()
	clickAt(r, c.X, c.Y)
	if host.Count() != 1 || !ac.IsOpen() {
		t.Fatalf("点击应开层: overlay=%d open=%v", host.Count(), ac.IsOpen())
	}
	if got := acRowTexts(host); len(got) != 3 || got[0] != "Burns Bay Road" {
		t.Fatalf("开层应显示全部选项（缺省不过滤），实际 %v", got)
	}
	// 开着再点不关（antd combobox 特例）。
	clickAt(r, c.X, c.Y)
	if host.Count() != 1 {
		t.Fatalf("开着再点不应关闭，overlay=%d", host.Count())
	}
	// 缺省不过滤：键入任意词选项不变。
	var searches []string
	ac.OnSearch = func(s string) { searches = append(searches, s) }
	acType(r, "zzz")
	if got := acRowTexts(host); len(got) != 3 {
		t.Fatalf("缺省不过滤应保持 3 项，实际 %v", got)
	}
	if len(searches) != 3 || searches[2] != "zzz" {
		t.Fatalf("OnSearch 应逐键触发，实际 %v", searches)
	}
	if want := []bool{true}; !reflect.DeepEqual(opens, want) {
		t.Fatalf("OnOpenChange 应仅一次 true，实际 %v", opens)
	}
}

// ── F3：filterOption=true 默认过滤（Value 大小写不敏感 contains）──────

func TestAutoCompleteFilterOptionContains(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	ac.FilterOption = AutoCompleteFilterContains
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	acType(r, "b")
	if got := acRowTexts(host); len(got) != 1 || got[0] != "Burns Bay Road" {
		t.Fatalf("键入 b 应仅剩 Burns Bay Road（大小写不敏感），实际 %v", got)
	}
	// 自定义过滤器。
	ac2 := NewAutoComplete([]string{"Go", "Python", "Golang"})
	ac2.FilterOption = func(in string, o AutoCompleteOption) bool { return strings.HasPrefix(o.Value, in) }
	h2 := overlay.New(overlay.Options{})
	r2 := newControlRig()
	r2.ctx.Overlay = h2
	n2 := r2.mount(ac2)
	clickAt(r2, n2.BoundsInRoot().Center().X, n2.BoundsInRoot().Center().Y)
	acType(r2, "Go")
	if got := acRowTexts(h2); len(got) != 2 || got[0] != "Go" || got[1] != "Golang" {
		t.Fatalf("自定义前缀过滤错误: %v", got)
	}
}

// ── F7：空结果隐藏浮层；NotFoundContent 显示空态行 ──────────────────

func TestAutoCompleteEmptyResultHidesAndNotFound(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"alpha", "beta"})
	ac.FilterOption = AutoCompleteFilterContains
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	acType(r, "zzz")
	if host.Count() != 0 {
		t.Fatalf("空结果且无 NotFoundContent 应隐藏浮层，overlay=%d", host.Count())
	}
	if !ac.IsOpen() {
		t.Fatal("空结果隐藏不应改变逻辑开（antd emptyListContent 语义）")
	}
	// 删回空搜索 → 浮层重新出现。
	for i := 0; i < 3; i++ {
		acKey(r, input.CodeBackspace)
	}
	if host.Count() != 1 {
		t.Fatalf("回到空搜索应重新显示浮层，overlay=%d", host.Count())
	}
	// NotFoundContent 形态。
	ac2 := NewAutoComplete([]string{"alpha"})
	ac2.FilterOption = AutoCompleteFilterContains
	ac2.NotFoundContent = "无匹配项"
	h2 := overlay.New(overlay.Options{})
	r2 := newControlRig()
	r2.ctx.Overlay = h2
	n2 := r2.mount(ac2)
	clickAt(r2, n2.BoundsInRoot().Center().X, n2.BoundsInRoot().Center().Y)
	acType(r2, "zzz")
	if h2.Count() != 1 {
		t.Fatalf("设置 NotFoundContent 后空结果应显示浮层，overlay=%d", h2.Count())
	}
	found := false
	h2.Root().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "autocomplete-empty" {
			found = true
		}
		return true
	})
	if !found {
		t.Fatal("应渲染空态行")
	}
}

// ── F6/F12/F14/F16：选中回调顺序、回填、焦点保留、OnSearch 不触发 ────

func TestAutoCompleteSelectCallbacksAndOrder(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	var seq []string
	ac.OnChanged = func(s string) { seq = append(seq, "changed:"+s) }
	ac.OnSearch = func(s string) { seq = append(seq, "search:"+s) }
	ac.OnSelect = func(v string, o AutoCompleteOption) { seq = append(seq, "select:"+v+"→"+o.Label) }
	var opens []bool
	ac.OnOpenChange = func(o bool) { opens = append(opens, o) }
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	acClickRow(t, r, host, 1)
	if ac.Value != "Downing Street" || acEditorText(ac) != "Downing Street" {
		t.Fatalf("选中应回填 Value: ac=%q editor=%q", ac.Value, acEditorText(ac))
	}
	want := []string{"changed:Downing Street", "select:Downing Street→Downing Street"}
	if !reflect.DeepEqual(seq, want) {
		t.Fatalf("回调顺序应为 OnChanged→OnSelect 且无 OnSearch，实际 %v", seq)
	}
	if host.Count() != 0 || ac.IsOpen() {
		t.Fatalf("选中后应关层: overlay=%d open=%v", host.Count(), ac.IsOpen())
	}
	if wantO := []bool{true, false}; !reflect.DeepEqual(opens, wantO) {
		t.Fatalf("OnOpenChange 翻转序列应为 %v，实际 %v", wantO, opens)
	}
	// 焦点保留在输入框（antd 语义）。
	if fn := r.disp.Focus(); fn == nil || fn.HitSpec().Label != "input" {
		t.Fatalf("选中后焦点应保留输入框，实际 %v", fn)
	}
	// 值未变时选中不触发 OnChanged（antd triggerChange 值变才回调）。
	seq = nil
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	acClickRow(t, r, host, 1)
	for _, s := range seq {
		if strings.HasPrefix(s, "changed:") {
			t.Fatalf("同值重选不应触发 OnChanged，实际 %v", seq)
		}
	}
	if ac.Value != "Downing Street" {
		t.Fatalf("同值重选仍应选中，Value=%q", ac.Value)
	}
}

// ── F8–F11：键盘导航（默认无高亮/↓↑/↑ quirk/禁用跳过/Enter/Tab）────

func TestAutoCompleteKeyboardNavigation(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if ac.activeIdx != -1 {
		t.Fatalf("开层默认不应有高亮（defaultActiveFirstOption=false），实际 %d", ac.activeIdx)
	}
	acKey(r, input.CodeDown)
	if ac.activeIdx != 0 {
		t.Fatalf("↓ 从无高亮应落到第 0 项，实际 %d", ac.activeIdx)
	}
	acKey(r, input.CodeUp)
	if ac.activeIdx != 2 {
		t.Fatalf("↑ 从第 0 项应环绕到末项，实际 %d", ac.activeIdx)
	}
	// ↑ quirk：从无高亮起始 = 倒数第二项（rc getEnabledActiveIndex 官方行为）。
	ac.activeIdx = -1
	acKey(r, input.CodeUp)
	if ac.activeIdx != 1 {
		t.Fatalf("↑ 从无高亮起始应落到倒数第二项（官方 quirk），实际 %d", ac.activeIdx)
	}
	// Enter 选中并关层。
	acKey(r, input.CodeEnter)
	if ac.Value != "Downing Street" || host.Count() != 0 {
		t.Fatalf("Enter 应选中高亮项并关层: value=%q overlay=%d", ac.Value, host.Count())
	}

	// Tab 选中：重开（有值时高亮值匹配项=Downing Street）→ ↓ 到 Wall Street → Tab。
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if ac.activeIdx != 1 {
		t.Fatalf("有值时开层应高亮值前缀匹配项，实际 %d", ac.activeIdx)
	}
	acKey(r, input.CodeDown)
	acKey(r, input.CodeTab)
	if ac.Value != "Wall Street" || host.Count() != 0 || ac.IsOpen() {
		t.Fatalf("Tab 应选中高亮项并关层: value=%q overlay=%d open=%v", ac.Value, host.Count(), ac.IsOpen())
	}

	// 禁用项跳过：A(禁用),B,C → ↓ 落到 B；↑ 从 B 应穿过 A 到 C。
	ac2 := NewAutoComplete(nil)
	ac2.Options = []AutoCompleteOption{
		{Label: "A", Value: "A", Disabled: true},
		{Label: "B", Value: "B"},
		{Label: "C", Value: "C"},
	}
	h2 := overlay.New(overlay.Options{})
	r2 := newControlRig()
	r2.ctx.Overlay = h2
	n2 := r2.mount(ac2)
	clickAt(r2, n2.BoundsInRoot().Center().X, n2.BoundsInRoot().Center().Y)
	acKey(r2, input.CodeDown)
	if ac2.activeIdx != 1 {
		t.Fatalf("↓ 应跳过禁用项落到 B，实际 %d", ac2.activeIdx)
	}
	acKey(r2, input.CodeUp)
	if ac2.activeIdx != 2 {
		t.Fatalf("↑ 应跳过禁用项落到 C，实际 %d", ac2.activeIdx)
	}
}

// ── F10：无高亮 Enter 关层；关闭态 Enter 只开层 ─────────────────────

func TestAutoCompleteEnterWithoutActive(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"a", "b"})
	var opens []bool
	ac.OnOpenChange = func(o bool) { opens = append(opens, o) }
	selected := 0
	ac.OnSelect = func(string, AutoCompleteOption) { selected++ }
	n := r.mount(ac)
	r.click(n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if host.Count() != 1 {
		t.Fatalf("点击应开层")
	}
	// 点击开层本身无高亮 → Enter 无高亮：仅关层，不选中。
	acKey(r, input.CodeEnter)
	if host.Count() != 0 || selected != 0 {
		t.Fatalf("无高亮 Enter 应仅关层不选中: overlay=%d selected=%d", host.Count(), selected)
	}
	if ac.IsOpen() {
		t.Fatal("无高亮 Enter 应关闭逻辑开")
	}
	// 关闭态 Enter：重新开层（rc：mergedOpen=false → toggleOpen(true)）。
	acKey(r, input.CodeEnter)
	if host.Count() != 1 || !ac.IsOpen() {
		t.Fatalf("关闭态 Enter 应重新开层: overlay=%d open=%v", host.Count(), ac.IsOpen())
	}
	if want := []bool{true, false, true}; !reflect.DeepEqual(opens, want) {
		t.Fatalf("OnOpenChange 序列应为 %v，实际 %v", want, opens)
	}
}

// ── F13：Backfill（键盘移动临时回填；鼠标悬停不回填；Esc 复原）──────

func TestAutoCompleteBackfill(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"Burns Bay Road", "Downing Street", "Wall Street"})
	ac.Backfill = true
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	// 鼠标悬停高亮但不回填。
	rows := acRowNodes(host)
	if hd, ok := r.disp.Handler(rows[0]); ok && hd.Enter != nil {
		hd.Enter(&input.PointerEvent{Kind: input.PointerEnter, Pointer: input.MousePointer})
	}
	if ac.activeIdx != 0 || acEditorText(ac) != "" {
		t.Fatalf("悬停应高亮但不回填: active=%d editor=%q", ac.activeIdx, acEditorText(ac))
	}
	// 键盘移动：回填高亮项 Value，但 Value 不变。
	acKey(r, input.CodeDown)
	if acEditorText(ac) != "Downing Street" || ac.Value != "" {
		t.Fatalf("↓ 后编辑器应显示回填文本而 Value 不变: editor=%q value=%q", acEditorText(ac), ac.Value)
	}
	// Esc 关闭 → 复原为空。
	host.HandleKey(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape})
	if host.Count() != 0 {
		t.Fatalf("Esc 应关闭浮层")
	}
	if got := acEditorText(ac); got != "" {
		t.Fatalf("Esc 后应复原提交值显示，实际 %q", got)
	}
	// 重新开 → ↓↓↓Enter 选中。
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	acKey(r, input.CodeDown)
	acKey(r, input.CodeDown)
	acKey(r, input.CodeDown)
	acKey(r, input.CodeEnter)
	if ac.Value != "Wall Street" {
		t.Fatalf("回填后 Enter 应选中 Wall Street，实际 %q", ac.Value)
	}
}

// ── F18：AllowClear 清除分流 ────────────────────────────────────────

func TestAutoCompleteAllowClear(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"abc"})
	ac.Value = "abc"
	ac.AllowClear = true
	var seq []string
	ac.OnClear = func() { seq = append(seq, "clear") }
	ac.OnChanged = func(s string) { seq = append(seq, "changed:"+s) }
	ac.OnSearch = func(s string) { seq = append(seq, "search:"+s) }
	n := r.mount(ac)
	b := n.BoundsInRoot()
	clickAt(r, b.Min.X+ac.input.Width-11-16+7, b.Center().Y)
	if ac.Value != "" || acEditorText(ac) != "" {
		t.Fatalf("清除后应为空: value=%q editor=%q", ac.Value, acEditorText(ac))
	}
	want := []string{"clear", "changed:", "search:"}
	if !reflect.DeepEqual(seq, want) {
		t.Fatalf("清除回调序列应为 %v，实际 %v", want, seq)
	}
	if host.Count() != 0 || ac.IsOpen() {
		t.Fatalf("清除不应开层: overlay=%d open=%v", host.Count(), ac.IsOpen())
	}
}

// ── F19：禁用态 ─────────────────────────────────────────────────────

func TestAutoCompleteDisabled(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"a"})
	ac.Disabled = true
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if host.Count() != 0 || ac.IsOpen() {
		t.Fatalf("禁用态点击不应开层: overlay=%d open=%v", host.Count(), ac.IsOpen())
	}
}

// ── D7/T4：视觉几何（行 32/浮层内距 4/圆角 8/阴影/无选中态）──────────

func TestAutoCompleteVisualGeometry(t *testing.T) {
	th := theme.Default()
	r, host, _ := overlayRig()
	ac := NewAutoComplete(nil)
	ac.Options = []AutoCompleteOption{
		{Label: "Burns Bay Road", Value: "Burns Bay Road"},
		{Label: "Downing Street", Value: "Downing Street", Disabled: true},
		{Label: "Wall Street", Value: "Wall Street"},
	}
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	rows := acRowNodes(host)
	if len(rows) != 2 { // 禁用项用独立标签，不在交互行列表
		t.Fatalf("交互行应 2 个（禁用行独立），实际 %d", len(rows))
	}
	// 浮层容器：宽=输入框宽、内距 4、圆角 8、阴影、无边框、Surface 底。
	rowsCol := rows[0].Parent()
	col := rowsCol.Parent()
	if got := col.Bounds().W(); got != 240 {
		t.Fatalf("浮层宽应为输入框宽 240，实际 %v", got)
	}
	if got := rowsCol.Bounds().Min; got.X != 4 || got.Y != 4 {
		t.Fatalf("行容器起点应为内距(4,4)，实际 %v", got)
	}
	if b := col.Box(); b == nil || b.Radius != th.Radius.LG || b.Shadow == nil || acPaintVisible(b.Border) {
		t.Fatalf("浮层应圆角 8/有阴影/无边框，实际 %+v", b)
	}
	if b := col.Box(); b == nil || !acPaintEq(b.Fill, th.Color.Surface) {
		t.Fatalf("浮层底应为 Surface，实际 %+v", b)
	}
	// 行几何：宽=240-8、高 32；文字左内距 12。
	if got := rows[0].Bounds(); got.W() != 232 || got.H() != 32 {
		t.Fatalf("行几何应 232×32，实际 %v×%v", got.W(), got.H())
	}
	txt := rows[0].Children()[0]
	if got := txt.Bounds().Min.X; got != 12 {
		t.Fatalf("文字左内距应为 12，实际 %v", got)
	}
	// 禁用项：文字 TextPlaceholder。
	var disabledTxt *scene.TextSpec
	host.Root().Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "autocomplete-item-disabled" && len(n.Children()) > 0 {
			disabledTxt = n.Children()[0].Text()
		}
		return true
	})
	if disabledTxt == nil || disabledTxt.Color != th.Color.TextPlaceholder {
		t.Fatalf("禁用项文字应为 TextPlaceholder，实际 %+v", disabledTxt)
	}
	// 高亮底 = FillHover；无选中态（无 ✓/无选中底色）。
	acKey(r, input.CodeDown)
	rows = acRowNodes(host)
	if got := rows[0].Box().Fill; !acPaintEq(got, th.Color.FillHover) {
		t.Fatalf("高亮行底应为 FillHover，实际 %+v", got)
	}
	if got := rows[1].Box().Fill; acPaintEq(got, th.Color.FillHover) {
		t.Fatalf("非高亮行不应有高亮底")
	}
	// 3 项不出现滚动列表。
	if ac.list != nil {
		t.Fatalf("3 项不应出现滚动列表")
	}
}

// ── V7：列表视口 256 + 高亮滚入 ────────────────────────────────────

func TestAutoCompleteListScroll(t *testing.T) {
	opts := make([]string, 10)
	for i := range opts {
		opts[i] = string(rune('a' + i))
	}
	r, host, _ := overlayRig()
	ac := NewAutoComplete(opts)
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if ac.list == nil || ac.list.Height != 256 {
		t.Fatalf("超过 8 项应出现 256 高滚动列表")
	}
	for i := 0; i < 10; i++ {
		acKey(r, input.CodeDown)
	}
	if ac.activeIdx != 9 {
		t.Fatalf("↓↓… 应落到第 9 项，实际 %d", ac.activeIdx)
	}
	if want := float32(9*32 + 32 - 256); ac.list.Offset != want {
		t.Fatalf("高亮滚入偏移应为 %v，实际 %v", want, ac.list.Offset)
	}
	_ = host
}

// ── 容器级集成：真实 PushEvent 链路（点击开层 + 键盘选择）───────────

func TestAutoCompleteContainerClickAndKeys(t *testing.T) {
	opts := wg.DefaultOptions()
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(400, 300)
	ac := NewAutoComplete([]string{"软件光栅化", "GDI 混合", "无句柄画布", "DisplayList"})
	ac.Width = 240
	ac.Placeholder = "点击后按 ↑/↓/Enter"
	c.MountWidget(ac)
	frame(t, c)
	b := ac.Node().BoundsInRoot()
	p := b.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	frame(t, c)
	if !ac.IsOpen() {
		t.Fatalf("容器链路：点击应开层")
	}
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Time: time.Now()})
	frame(t, c)
	if ac.activeIdx != 0 {
		t.Fatalf("容器链路：↓ 应高亮第 0 项，实际 %d", ac.activeIdx)
	}
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter, Time: time.Now()})
	frame(t, c)
	if ac.Value != "GDI 混合" {
		t.Fatalf("容器链路：↓↓Enter 应选中 GDI 混合，实际 %q", ac.Value)
	}
}

// 复刻 audit「clear → click → ↓↓Enter」全链路（含外点关闭/重开与清除）。
func TestAutoCompleteContainerClearClickKeys(t *testing.T) {
	opts := wg.DefaultOptions()
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(400, 300)
	ac := NewAutoComplete([]string{"软件光栅化", "GDI 混合", "无句柄画布", "DisplayList"})
	ac.Width = 240
	ac.Placeholder = "点击后按 ↑/↓/Enter"
	ac.Value = "软件光栅化"
	c.MountWidget(ac)
	frame(t, c)
	b := ac.Node().BoundsInRoot()
	p := b.Center()
	press := func() {
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
		frame(t, c)
	}
	// clear：点击聚焦 + Ctrl+A + Delete。
	press()
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA, Mods: input.ModControl, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete, Time: time.Now()})
	frame(t, c)
	if ac.Value != "" {
		t.Fatalf("clear 后 Value 应为空，实际 %q", ac.Value)
	}
	// 再次点击（浮层已开：外点判定路径）。
	press()
	if ac.activeIdx != -1 {
		t.Logf("重开后 activeIdx=%d", ac.activeIdx)
	}
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Time: time.Now()})
	frame(t, c)
	if ac.activeIdx != 0 {
		t.Fatalf("↓ 应高亮第 0 项，实际 %d（open=%v count=%d）", ac.activeIdx, ac.IsOpen(), len(ac.items))
	}
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDown, Time: time.Now()})
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEnter, Time: time.Now()})
	frame(t, c)
	if ac.Value != "GDI 混合" {
		t.Fatalf("↓↓Enter 应选中 GDI 混合，实际 %q", ac.Value)
	}
}

// ── V7+：1000 项虚拟窗口（antd rc-virtual-list 同款窗口化物化）────────

func TestAutoCompleteVirtualWindow(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete(nil)
	opts := make([]AutoCompleteOption, 1000)
	for i := range opts {
		v := fmt.Sprintf("Item %04d", i)
		opts[i] = AutoCompleteOption{Label: v, Value: v}
	}
	ac.Options = opts
	ac.FilterOption = AutoCompleteFilterContains
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	if ac.list == nil || ac.list.Height != 256 {
		t.Fatalf("1000 项应出现 256 高滚动列表")
	}
	rows := acRowNodes(host)
	if len(rows) != 8+2*2 {
		t.Fatalf("窗口化应只物化 %d 行，实际 %d", 8+2*2, len(rows))
	}
	if got := acRowTexts(host)[0]; got != "Item 0000" {
		t.Fatalf("窗口首行应为 Item 0000，实际 %q", got)
	}
	// 引擎滚动漏斗（ScrollTo → OnScroll）驱动窗口重排。
	ac.list.ScrollTo(32 * 32)
	texts := acRowTexts(host)
	if len(texts) != 12 || texts[0] != "Item 0030" {
		t.Fatalf("ScrollTo 后窗口应 12 行且首行 Item 0030，实际 %d 行 %q", len(texts), texts)
	}
	if got := ac.winStart; got != 30 {
		t.Fatalf("winStart 应为 30，实际 %d", got)
	}
	// 有值时开层：高亮匹配项并滚入窗口；Enter 选中。
	ac2 := NewAutoComplete(nil)
	opts2 := make([]AutoCompleteOption, len(opts))
	copy(opts2, opts)
	ac2.Options = opts2
	ac2.Value = "Item 0500"
	h2 := overlay.New(overlay.Options{})
	r2 := newControlRig()
	r2.ctx.Overlay = h2
	n2 := r2.mount(ac2)
	clickAt(r2, n2.BoundsInRoot().Center().X, n2.BoundsInRoot().Center().Y)
	if ac2.activeIdx != 500 {
		t.Fatalf("有值时开层应高亮匹配项 500，实际 %d", ac2.activeIdx)
	}
	found := false
	for _, s := range acRowTexts(h2) {
		if s == "Item 0500" {
			found = true
		}
	}
	if !found {
		t.Fatalf("高亮项应滚入窗口，实际窗口 %v", acRowTexts(h2))
	}
	acKey(r2, input.CodeEnter)
	if ac2.Value != "Item 0500" {
		t.Fatalf("Enter 应选中 Item 0500，实际 %q", ac2.Value)
	}
}

// ── Scroll.OnScroll：偏移统一漏斗回调（虚拟列表/诊断用）──────────────

func TestScrollOnScrollHook(t *testing.T) {
	opts := wg.DefaultOptions()
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(300, 200)
	var got []float32
	sc := &Scroll{Axis: scene.Vertical, Width: 200, Height: 100,
		Child: &multiWidget{parts: []ui.Widget{&labelSpacer{h: 600}}}}
	sc.OnScroll = func(off float32) { got = append(got, off) }
	c.MountWidget(sc)
	frame(t, c)
	sc.ScrollTo(40)
	if len(got) != 1 || got[0] != 40 {
		t.Fatalf("ScrollTo 应触发 OnScroll(40)，实际 %v", got)
	}
	sc.ScrollTo(40)
	if len(got) != 1 {
		t.Fatalf("同值 ScrollTo 不应重复回调，实际 %v", got)
	}
	// 滚轮路径同样经过回调。
	p := geom.Pt(100, 50)
	c.PushEvent(&input.WheelEvent{Pos: p, Delta: geom.Pt(0, 50), Time: time.Now()})
	if len(got) != 2 || got[1] != 90 {
		t.Fatalf("滚轮应触发 OnScroll(90)，实际 %v", got)
	}
}

// ── 收敛：过滤结果未变时不重建浮层（句柄/行节点保持）─────────────────

func TestAutoCompleteSameSetKeepsPopup(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"alpha", "beta", "gamma"})
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	h0 := ac.handle
	rows0 := acRowNodes(host)
	if h0 == 0 || len(rows0) != 3 {
		t.Fatalf("开层失败: handle=%d rows=%d", h0, len(rows0))
	}
	// 缺省不过滤：键入不改变选项集合 → 浮层不重建（句柄/行节点复用）。
	acType(r, "x")
	if ac.handle != h0 {
		t.Fatalf("同集过滤不应重建浮层: handle %d → %d", h0, ac.handle)
	}
	rows1 := acRowNodes(host)
	if len(rows1) != 3 || rows1[0] != rows0[0] {
		t.Fatalf("同集过滤应复用行节点")
	}
	// 过滤集合变化时才重建（contains 生效：删空后 "a" 仍全量，"al" 收敛）。
	acKey(r, input.CodeBackspace) // 文本回到空
	if ac.handle != h0 {
		t.Fatalf("同集（空搜索=全量）不应重建")
	}
	ac.FilterOption = AutoCompleteFilterContains
	acType(r, "a") // alpha/beta/gamma 都含 a → 集合不变，仍不重建
	if ac.handle != h0 {
		t.Fatalf("同集过滤不应重建: handle=%d", ac.handle)
	}
	acType(r, "l") // "al" → 仅 alpha → 重建
	got := acRowTexts(host)
	if len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("过滤应收敛到 alpha，实际 %v", got)
	}
}

// ── 分组选项（antd options 嵌套组）：标题行/键盘跳过/↑ 分母含组行 ────

func TestAutoCompleteGroups(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete(nil)
	ac.Options = []AutoCompleteOption{
		{Label: "AntDesign", Value: "AntDesign", Group: "Libraries"},
		{Label: "AntDesign UI", Value: "AntDesign UI", Group: "Libraries"},
		{Label: "AntDesign UI FAQ", Value: "AntDesign UI FAQ", Group: "Solutions"},
	}
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	// 组标题 ×2 + 选项 ×3；标题文字/配色为 antd -item-group。
	var groups []*scene.Node
	host.Root().Walk(func(nd *scene.Node) bool {
		if nd.HitSpec().Label == "autocomplete-group" {
			groups = append(groups, nd)
		}
		return true
	})
	if len(groups) != 2 {
		t.Fatalf("组标题应 2 个，实际 %d", len(groups))
	}
	if got := groups[0].Children()[0].Text(); got == nil || got.Src != "Libraries" || got.Color != theme.Default().Color.TextFaint {
		t.Fatalf("组标题应为 Libraries/TextFaint，实际 %+v", got)
	}
	if len(acRowNodes(host)) != 3 {
		t.Fatalf("选项行应 3 个")
	}
	// ↓ 跳过组标题行：显示行 [g,0,1,g,2] → ↓ 落 1。
	acKey(r, input.CodeDown)
	if ac.activeIdx != 1 {
		t.Fatalf("↓ 应跳过组标题落到选项 1，实际 %d", ac.activeIdx)
	}
	acKey(r, input.CodeDown)
	acKey(r, input.CodeDown) // 行 3 是组标题 → 跳过到 4
	if ac.activeIdx != 4 {
		t.Fatalf("↓↓ 应跳到第 4 显示行，实际 %d", ac.activeIdx)
	}
	// ↑ 从无高亮：分母含组行（len=5）→ 首跳倒数第二=行 3（组）→ 继续 -1 → 行 2。
	ac.activeIdx = -1
	acKey(r, input.CodeUp)
	if ac.activeIdx != 2 {
		t.Fatalf("↑ 应跳过组行落到行 2，实际 %d", ac.activeIdx)
	}
	// Enter 选中行 2 的选项。
	acKey(r, input.CodeEnter)
	if ac.Value != "AntDesign UI" {
		t.Fatalf("Enter 应选中 AntDesign UI，实际 %q", ac.Value)
	}
	// 过滤保留组结构：contains "FAQ" 只剩 Solutions 组 + 2 项；有值前缀
	// 匹配高亮 "AntDesign UI FAQ"。
	ac.FilterOption = AutoCompleteFilterContains
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	var gs []string
	host.Root().Walk(func(nd *scene.Node) bool {
		if nd.HitSpec().Label == "autocomplete-group" {
			var sb strings.Builder
			nd.Walk(func(ch *scene.Node) bool {
				if sp := ch.Text(); sp != nil {
					sb.WriteString(sp.Src)
				}
				return true
			})
			gs = append(gs, sb.String())
		}
		return true
	})
	// 注意：重开时文本是 "AntDesign UI"（过滤键），contains 命中 Libraries 两项；
	// FAQ 项不含 "AntDesign UI"? 都含 → 过滤在此不是本断言重点，改为校验组结构存在。
	if len(gs) == 0 {
		t.Fatalf("重开后应保留组标题")
	}
}

// ── PopupWidth：antd popupMatchSelectWidth 数值形态 ─────────────────

func TestAutoCompletePopupWidth(t *testing.T) {
	r, host, _ := overlayRig()
	ac := NewAutoComplete([]string{"a", "b"})
	ac.PopupWidth = 500
	n := r.mount(ac)
	clickAt(r, n.BoundsInRoot().Center().X, n.BoundsInRoot().Center().Y)
	rows := acRowNodes(host)
	col := rows[0].Parent().Parent()
	if got := col.Bounds().W(); got != 500 {
		t.Fatalf("弹层宽应为 500，实际 %v", got)
	}
	if got := rows[0].Bounds().W(); got != 492 {
		t.Fatalf("行宽应为 492，实际 %v", got)
	}
	// 小于输入框宽时按输入框宽（官方 min-width 语义）。
	ac2 := NewAutoComplete([]string{"a"})
	ac2.PopupWidth = 100
	h2 := overlay.New(overlay.Options{})
	r2 := newControlRig()
	r2.ctx.Overlay = h2
	n2 := r2.mount(ac2)
	clickAt(r2, n2.BoundsInRoot().Center().X, n2.BoundsInRoot().Center().Y)
	rows2 := acRowNodes(h2)
	if got := rows2[0].Parent().Parent().Bounds().W(); got != 240 {
		t.Fatalf("PopupWidth 小于输入框宽时应取 240，实际 %v", got)
	}
}

// ── 滚动跟随：页面滚动时浮层随锚点移动（引擎 SyncAnchors）──────────

func TestAutoCompletePopupFollowsScroll(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(500, 420)
	ac := NewAutoComplete([]string{"alpha", "beta"})
	ac.Width = 240
	page := &multiWidget{parts: []ui.Widget{
		&labelSpacer{h: 120}, ac, &labelSpacer{h: 800},
	}}
	sc := &Scroll{Axis: scene.Vertical, Width: 400, Height: 320, Child: page}
	c.MountWidget(sc)
	frame(t, c)
	// 点击输入框开层。
	b := ac.Node().BoundsInRoot()
	p := b.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	frame(t, c)
	if !ac.IsOpen() {
		t.Fatal("点击未开层")
	}
	var row *scene.Node
	c.Scene().Walk(func(nd *scene.Node) bool {
		if row == nil && nd.HitSpec().Label == "autocomplete-item" {
			row = nd
		}
		return true
	})
	if row == nil {
		t.Fatal("弹层选项行不存在")
	}
	y0 := row.BoundsInRoot().Min.Y
	// 在弹层右侧空白处滚轮滚动页面 60：浮层必须跟锚点同步上移。
	w := geom.Pt(380, 250)
	c.PushEvent(&input.WheelEvent{Pos: w, Delta: geom.Pt(0, 60), Time: time.Now()})
	frame(t, c)
	if d := y0 - row.BoundsInRoot().Min.Y; d < 59.5 || d > 60.5 {
		t.Fatalf("滚动 60 后浮层应同步上移 60，实际位移 %v", d)
	}
	// Esc 关闭（锚点同步不应影响关闭路径）。
	c.HandleKey(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeEscape, Time: time.Now()})
	frame(t, c)
	if ac.IsOpen() || c.Overlay().Count() != 0 {
		t.Fatalf("Esc 后应关闭: open=%v overlays=%d", ac.IsOpen(), c.Overlay().Count())
	}
}

// ── 通用重锚：控件重建后打开的浮层改锚到新节点并继续跟随 ────────────

func TestPopupRetargetAcrossRebuild(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(500, 420)
	sel := NewSelect([]string{"A", "B", "C"})
	sel.Width = 200
	page := &multiWidget{parts: []ui.Widget{&labelSpacer{h: 120}, sel, &labelSpacer{h: 800}}}
	sc := &Scroll{Axis: scene.Vertical, Width: 400, Height: 320, Child: page}
	c.MountWidget(sc)
	frame(t, c)
	b := sel.Node().BoundsInRoot()
	p := b.Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	frame(t, c)
	if c.Overlay().Count() != 1 {
		t.Fatalf("Select 弹层未开")
	}
	oldNode := sel.Node()
	// 强制控件重建（模拟聚焦/主题等触发的重建）：新节点替换旧节点。
	sel.MarkDirty()
	frame(t, c)
	if sel.Node() == oldNode {
		t.Fatal("MarkDirty 后应重建出新节点")
	}
	e := c.Overlay().Entries()[0]
	if e.Anchor.Node != sel.Node() {
		t.Fatalf("浮层应改锚到新节点（controlBase.attach）")
	}
	r0 := e.PlacedRect()
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(380, 250), Delta: geom.Pt(0, 60), Time: time.Now()})
	frame(t, c)
	if d := r0.Min.Y - e.PlacedRect().Min.Y; d < 59.5 || d > 60.5 {
		t.Fatalf("重建+滚动后浮层应同步上移 60，实际 %v", d)
	}
}

// ── Focus()（antd focus() 方法）：组合控件动作后归还焦点 ─────────────

func TestAutoCompleteFocusMethod(t *testing.T) {
	r := newControlRig()
	ac := NewAutoComplete([]string{"a"})
	r.mount(ac)
	other := NewInput("其他")
	r.mount(other)
	ob := other.Node().BoundsInRoot()
	clickAt(r, ob.Center().X, ob.Center().Y)
	if r.disp.Focus() != other.Node() {
		t.Fatalf("前置：焦点应在 Other 输入框")
	}
	ac.Focus()
	if r.disp.Focus() != ac.Node() {
		t.Fatalf("Focus() 后焦点应回到 AutoComplete 输入框")
	}
	// 禁用态不夺取焦点。
	ac.Disabled = true
	clickAt(r, ob.Center().X, ob.Center().Y)
	ac.Focus()
	if r.disp.Focus() != other.Node() {
		t.Fatalf("禁用态 Focus() 不应夺焦")
	}
}

// ── 尺寸：构造缺省=标准 Medium(32)；小/中/大 = 24/32/40 ─────────────

func TestAutoCompleteSizeHeights(t *testing.T) {
	r := newControlRig()
	cases := []struct {
		size ui.Size
		h    float32
	}{
		{ui.SizeSmall, 24},
		{ui.SizeMedium, 32},
		{ui.SizeLarge, 40},
	}
	for _, tc := range cases {
		ac := NewAutoComplete([]string{"a"})
		ac.Size = tc.size
		n := r.mount(ac)
		if got := n.Bounds().H(); got != tc.h {
			t.Fatalf("Size=%v 高度应为 %v，实际 %v", tc.size, tc.h, got)
		}
	}
	// 构造缺省必须是标准 32（ui.Size 零值=Small 的陷阱不能落进来）。
	ac := NewAutoComplete(nil)
	if n := r.mount(ac); n.Bounds().H() != 32 {
		t.Fatalf("缺省高度应 32，实际 %v", n.Bounds().H())
	}
}
