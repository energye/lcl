package widgets

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TestCheckboxIndeterminateClickKeepsState 官方语义：indeterminate 只负责
// 样式，点击只 toggle checked，不自动清除 Indeterminate（由宿主聚合更新）。
func TestCheckboxIndeterminateClickKeepsState(t *testing.T) {
	r := newControlRig()
	cb := NewCheckbox("聚合", false)
	cb.Indeterminate = true
	var got []bool
	cb.OnChange = func(v bool) { got = append(got, v) }
	r.mount(cb)
	r.click(8, 8)
	if !cb.Checked || !cb.Indeterminate {
		t.Fatalf("半选点击 checked=%v indet=%v，期望 true/true", cb.Checked, cb.Indeterminate)
	}
	if len(got) != 1 || !got[0] {
		t.Fatalf("OnChange = %v，期望 [true]", got)
	}
}

// TestCheckboxLabelTrailingPadding 官方 label span padding 左右各 8：
// 独立形态（默认 HitLabel）行尾留 8，嵌入形态（自定义 HitLabel）不加。
func TestCheckboxLabelTrailingPadding(t *testing.T) {
	r := newControlRig()
	a := NewCheckbox("选项", false)
	na := r.mount(a)
	b := NewCheckbox("选项", false)
	b.HitLabel = "checkbox-x"
	nb := r.mount(b)
	dw := na.BoundsInRoot().W() - nb.BoundsInRoot().W()
	if math.Abs(float64(dw-8)) > 0.01 {
		t.Fatalf("尾内距差 = %.2f，期望 8", dw)
	}
}

// TestCheckboxGroupGapAndWrap 官方 group：column-gap 8、可换行（无 row-gap）。
func TestCheckboxGroupGapAndWrap(t *testing.T) {
	g := &CheckboxGroup{Options: []string{"AAAA", "BBBB"}}
	r := newControlRig()
	node := r.mount(g)
	kids := node.Children()
	if len(kids) != 2 {
		t.Fatalf("组子项 = %d", len(kids))
	}
	r0 := kids[0].BoundsInRoot()
	r1 := kids[1].BoundsInRoot()
	if gap := r1.Min.X - (r0.Min.X + r0.W()); math.Abs(float64(gap-8)) > 0.01 {
		t.Fatalf("组列间距 = %.2f，期望 8", gap)
	}

	// 定宽 100：两项（各约 62 宽）换到两行，runGap=0 → 第二行紧贴第一行底。
	g2 := &CheckboxGroup{Options: []string{"AAAA", "BBBB"}}
	wrap := &fixedWidthWidget{w: g2, width: 100}
	node2 := r.mount(wrap)
	kids = node2.Children()
	if len(kids) != 2 {
		t.Fatalf("换行组子项 = %d", len(kids))
	}
	r0 = kids[0].BoundsInRoot()
	r1 = kids[1].BoundsInRoot()
	if r1.Min.Y < r0.Min.Y+r0.H()-0.01 {
		t.Fatalf("未换行：y0=%.2f h0=%.2f y1=%.2f", r0.Min.Y, r0.H(), r1.Min.Y)
	}
	if dy := r1.Min.Y - (r0.Min.Y + r0.H()); math.Abs(float64(dy)) > 0.01 {
		t.Fatalf("行间距 = %.2f，期望 0（无 row-gap）", dy)
	}
}

// fixedWidthWidget 把子控件定宽构建（模拟官方 demo 的受限宽度容器）。
type fixedWidthWidget struct {
	w     ui.Widget
	width float32
}

func (f *fixedWidthWidget) Build(ctx *ui.BuildContext) *scene.Node {
	n := f.w.Build(ctx)
	n.SetWidth(f.width)
	return n
}

// TestCheckboxGroupValueOrder 官方 Group.onChange：过滤已注册值并按
// options 顺序排序（与勾选先后无关）。
func TestCheckboxGroupValueOrder(t *testing.T) {
	g := &CheckboxGroup{Options: []string{"A", "B", "C"}}
	g.Values = []string{"C", "Ghost"}
	var got []string
	g.OnChange = func(vs []string) { got = vs }

	g.toggle("A", true)
	want := []string{"A", "C"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("勾选 A 后 = %v，期望 %v（排序+过滤）", got, want)
	}
	g.toggle("C", false)
	if len(g.Values) != 1 || g.Values[0] != "A" {
		t.Fatalf("取消 C 后 = %v，期望 [A]", g.Values)
	}
}

// TestCheckboxGroupControlledSync 官方 Group 以 value 驱动子项：外部改
// Values 后 Build 必须把 Checked 同步到每个子项。
func TestCheckboxGroupControlledSync(t *testing.T) {
	g := &CheckboxGroup{Options: []string{"A", "B"}, Values: []string{"A"}}
	ctx := &ui.BuildContext{Theme: theme.Default()}
	g.Build(ctx)
	if !g.boxes["A"].Checked || g.boxes["B"].Checked {
		t.Fatal("初始同步错误")
	}
	g.Values = []string{"B"}
	g.Build(ctx)
	if g.boxes["A"].Checked || !g.boxes["B"].Checked {
		t.Fatal("外部改 Values 后子项未同步")
	}
}
