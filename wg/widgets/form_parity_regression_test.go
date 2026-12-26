package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func formFrames(c *wg.Container, n int) {
	for i := 0; i < n; i++ {
		_, _ = c.FrameOnce()
	}
}

// 反馈图标必须在控件盒内（右侧后缀位），不得作为兄弟节点排在控件外。
func TestFormFeedbackIconInsideControl(t *testing.T) {
	f := NewForm()
	sel := &Select{Width: 350, Placeholder: "", Items: []SelectOption{{Label: "A", Value: "a"}}}
	dp := &DatePicker{Width: 350, HitLabel: "fb-dp"}
	tp := &TimePicker{Width: 350, HitLabel: "fb-tp"}
	casc := &Cascader{Width: 350, Placeholder: ""}
	tree := &TreeSelect{Width: 350, Placeholder: ""}
	num := &InputNumber{Min: 0, Max: 10, Width: 350}
	men := &Mentions{Width: 300, Placeholder: ""}
	in := &Input{Width: 350, HitLabel: "fb-in"}
	items := []FormItem{
		{Name: "sel", ValidateStatus: FormValidateError, HasFeedback: true, Child: sel},
		{Name: "dp", ValidateStatus: FormValidateError, HasFeedback: true, Child: dp},
		{Name: "tp", ValidateStatus: FormValidateError, HasFeedback: true, Child: tp},
		{Name: "casc", ValidateStatus: FormValidateError, HasFeedback: true, Child: casc},
		{Name: "tree", ValidateStatus: FormValidateError, HasFeedback: true, Child: tree},
		{Name: "num", ValidateStatus: FormValidateError, HasFeedback: true, Child: num},
		{Name: "men", ValidateStatus: FormValidateError, HasFeedback: true, Child: men},
		{Name: "in", ValidateStatus: FormValidateError, HasFeedback: true, Child: in},
	}
	f.Items = items
	c, _ := newFormContainer(t, f, 600, 600)
	formFrames(c, 4)
	fbs := formAll(c, "form-feedback")
	if len(fbs) != len(items) {
		t.Fatalf("form-feedback 数=%d 期望 %d", len(fbs), len(items))
	}
	ctrlLabels := []string{"select", "fb-dp", "fb-tp", "cascader", "tree-select", "input-number", "mentions-input", "fb-in"}
	var boxes []geom.Rect
	for _, l := range ctrlLabels {
		n := formFind(c, l)
		if n == nil {
			t.Fatalf("未找到控件节点 %s", l)
		}
		boxes = append(boxes, n.BoundsInRoot())
	}
	for i, fb := range fbs {
		b := fb.BoundsInRoot()
		cx, cy := b.Center().X, b.Center().Y
		inside := false
		for _, cb := range boxes {
			if cx >= cb.Min.X && cx <= cb.Max.X && cy >= cb.Min.Y && cy <= cb.Max.Y {
				inside = true
				// 圆点式反馈位在右半区
				if cx < cb.Min.X+cb.W()*0.5 {
					t.Fatalf("反馈图标 #%d 中心 %.1f 应在控件右半区 [%.1f..%.1f]", i, cx, cb.Min.X, cb.Max.X)
				}
				break
			}
		}
		if !inside {
			t.Fatalf("反馈图标 #%d bounds=%v 不在任何控件盒内", i, b)
		}
	}
}

// ValidateStatus error/warning 必须落到各输入类控件（边框红/黄 + 控件 Status 字段）。
func TestFormStatusBorderReachesControls(t *testing.T) {
	f := NewForm()
	sel := &Select{Width: 350, Placeholder: "", Items: []SelectOption{{Label: "A", Value: "a"}}}
	dp := &DatePicker{Width: 350, HitLabel: "st-dp"}
	tp := &TimePicker{Width: 350, HitLabel: "st-tp"}
	casc := &Cascader{Width: 350, Placeholder: ""}
	tree := &TreeSelect{Width: 350, Placeholder: ""}
	num := &InputNumber{Min: 0, Max: 10, Width: 350}
	ac := &AutoComplete{Width: 240}
	men := &Mentions{Width: 300, Placeholder: ""}
	cp := &ColorPicker{AllowClear: true}
	f.Items = []FormItem{
		{Name: "sel", ValidateStatus: FormValidateError, HasFeedback: true, Child: sel},
		{Name: "dp", ValidateStatus: FormValidateError, HasFeedback: true, Child: dp},
		{Name: "tp", ValidateStatus: FormValidateError, HasFeedback: true, Child: tp},
		{Name: "casc", ValidateStatus: FormValidateError, HasFeedback: true, Child: casc},
		{Name: "tree", ValidateStatus: FormValidateWarning, HasFeedback: true, Child: tree},
		{Name: "num", ValidateStatus: FormValidateError, HasFeedback: true, Child: num},
		{Name: "ac", ValidateStatus: FormValidateError, HasFeedback: true, Child: ac},
		{Name: "men", ValidateStatus: FormValidateError, HasFeedback: true, Child: men},
		{Name: "cp", ValidateStatus: FormValidateError, HasFeedback: true, Child: cp},
	}
	c, _ := newFormContainer(t, f, 700, 800)
	formFrames(c, 4)
	if sel.Status != InputStatusError || dp.Status != InputStatusError || tp.Status != InputStatusError ||
		casc.Status != InputStatusError || num.Status != InputStatusError || ac.Status != InputStatusError || men.Status != InputStatusError {
		t.Fatalf("控件 Status 未传播: sel=%v dp=%v tp=%v casc=%v num=%v ac=%v men=%v",
			sel.Status, dp.Status, tp.Status, casc.Status, num.Status, ac.Status, men.Status)
	}
	// autoComplete / mentions 把状态转发到内嵌 Input。
	if ac.input == nil || ac.input.Status != InputStatusError {
		t.Fatalf("AutoComplete 内嵌 Input 状态未同步: %+v", ac.input)
	}
	if men.input == nil || men.input.Status != InputStatusError {
		t.Fatalf("Mentions 内嵌 Input 状态未同步: %+v", men.input)
	}
	th := theme.Default()
	checkBorder := func(label string, want geom.Color) {
		t.Helper()
		n := formFind(c, label)
		if n == nil {
			t.Fatalf("未找到 %s", label)
		}
		var got geom.Color
		n.Walk(func(x *scene.Node) bool {
			if x.Box() != nil && x.Box().Border.StrokeWidth > 0 && x.Box().Border.Color != (geom.Color{}) {
				got = x.Box().Border.Color
				return false
			}
			return true
		})
		if got != want {
			t.Fatalf("%s 边框色=%v 期望 %v", label, got, want)
		}
	}
	checkBorder("select", th.Color.Danger)
	checkBorder("cascader", th.Color.Danger)
	checkBorder("tree-select", th.Color.Warning)
	checkBorder("input-number", th.Color.Danger)
	checkBorder("st-dp", th.Color.Danger)
	checkBorder("st-tp", th.Color.Danger)
}

// fillWidth 回填宽应扣控件列 padding（ContentPaddingStart），否则右侧越界。
func TestFormFillWidthAfterLayoutExcludesPadding(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 4}
	f.WrapperCol = FormCol{Span: 20}
	f.Style = &FormStyle{ContentPaddingStart: 12}
	in := &Input{Width: 0, HitLabel: "pad-in"}
	f.Items = []FormItem{{Name: "x", Label: "X", Child: in}}
	c, _ := newFormContainer(t, f, 600, 160)
	formFrames(c, 5)
	// 600 * 20/24 = 500，扣 padding 12 => 488。
	if !formNear(in.Width, 488, 1) {
		t.Fatalf("Input.Width=%.1f 期望≈488（控件列内容宽，不含 padding）", in.Width)
	}
	n := formFind(c, "pad-in")
	if n == nil {
		t.Fatal("未找到 pad-in")
	}
	if b := n.BoundsInRoot(); b.Max.X > 600.5 {
		t.Fatalf("Input 越过表单右缘: %v", b)
	}
}

// Form disabled 必须传播到池化子控件（RadioGroup/Tree/Transfer/Upload/TimePicker）。
func TestFormDisabledPropagatesToPooledChildren(t *testing.T) {
	f := NewForm()
	f.Disabled = true
	rg := &RadioGroup{Options: []string{"A", "B"}, Value: "A"}
	cbg := &CheckboxGroup{Options: []string{"A", "B"}, Values: []string{"A"}}
	tree := NewTree([]TreeNode{{Key: "p", Label: "P", Children: []TreeNode{{Key: "c", Label: "C"}}}})
	tree.Checkable = true
	tree.Expanded = map[string]bool{"p": true}
	tr := NewTransfer([]TransferItem{{Key: "1", Title: "one"}, {Key: "2", Title: "two"}})
	tr.TargetKeys = []string{"2"}
	up := NewUpload()
	up.ButtonText = "Upload"
	tp := &TimePicker{}
	f.Items = []FormItem{
		{Name: "rg", Label: "Radio", Child: rg},
		{Name: "cbg", Label: "Checkbox", Child: cbg},
		{Name: "tree", Label: "Tree", Child: tree},
		{Name: "tr", Label: "Transfer", Child: tr},
		{Name: "up", Label: "Upload", Child: up},
		{Name: "tp", Label: "Time", Child: tp},
	}
	c, _ := newFormContainer(t, f, 900, 800)
	formFrames(c, 5)
	if !rg.Disabled || !cbg.Disabled || !tree.Disabled || !tr.Disabled || !up.Disabled || !tp.Disabled {
		t.Fatalf("disabled 未传播: rg=%v cbg=%v tree=%v tr=%v up=%v tp=%v",
			rg.Disabled, cbg.Disabled, tree.Disabled, tr.Disabled, up.Disabled, tp.Disabled)
	}
	labels := []string{"radio", "checkbox", "transfer-btn-right", "transfer-btn-left",
		"transfer-btn-right-all", "transfer-btn-left-all", "upload-trigger", "time-picker"}
	for _, l := range labels {
		nodes := formAll(c, l)
		if len(nodes) == 0 {
			t.Fatalf("节点 %s 缺失", l)
		}
		for _, n := range nodes {
			if !n.HitSpec().Disabled {
				t.Fatalf("%s 命中节点未标记 Disabled: bounds=%v", l, n.BoundsInRoot())
			}
		}
	}
	// Tree 内部池化 Checkbox 必须整体禁用（label "checkbox" 已覆盖 CheckboxGroup/Tree/Transfer）。
	for _, n := range formAll(c, "checkbox") {
		if !n.HitSpec().Disabled {
			t.Fatalf("池化 Checkbox 未禁用 bounds=%v", n.BoundsInRoot())
		}
	}
}

// antd 下拉类浮层与触发框之间固定 4px 间距（Select/DatePicker/TimePicker/
// Cascader/TreeSelect/Mentions/AutoComplete）。
func TestPopupPlacementFourPixelOffset(t *testing.T) {
	gapOf := func(ar, pl geom.Rect) float32 {
		if pl.Min.Y >= ar.Max.Y-1 {
			return pl.Min.Y - ar.Max.Y
		}
		return ar.Min.Y - pl.Max.Y
	}
	run := func(name string, open func(r *controlRig, ctx *ui.BuildContext) *scene.Node) {
		t.Helper()
		r, host, ctx := overlayRig()
		anchor := open(r, ctx)
		if host.Count() == 0 {
			t.Fatalf("%s: 浮层未打开", name)
		}
		e := host.Entries()[0]
		ar, pl := e.Anchor.Resolve(), e.Placed().Rect
		if d := gapOf(ar, pl); d < 3.5 || d > 4.5 {
			t.Fatalf("%s: 浮层与触发框间距=%.2f 期望 4px (anchor=%v placed=%v)", name, d, ar, pl)
		}
		if absf(pl.Min.X-ar.Min.X) > 1.0 {
			t.Fatalf("%s: 浮层左缘 %.1f 未与触发框左缘 %.1f 对齐", name, pl.Min.X, ar.Min.X)
		}
		_ = anchor
	}
	run("Select", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		sel := NewSelect([]string{"A", "B"})
		n := r.mount(sel)
		sel.show(ctx, n)
		return n
	})
	run("DatePicker", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		d := NewDatePicker()
		n := r.mount(d)
		d.Show(ctx)
		return n
	})
	run("TimePicker", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		tp := NewTimePicker()
		n := r.mount(tp)
		tp.Show(ctx)
		return n
	})
	run("Cascader", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		cs := &Cascader{Width: 184, Placeholder: "", Options: []*CascaderOption{{Value: "a", Label: "A"}}}
		n := r.mount(cs)
		cs.openPanel(ctx, n, theme.Default())
		return n
	})
	run("TreeSelect", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		ts := &TreeSelect{Width: 184, Placeholder: "", Nodes: []TreeNode{{Key: "a", Label: "A"}}}
		n := r.mount(ts)
		ts.openPanel(ctx, n, theme.Default())
		return n
	})
	run("Mentions", func(r *controlRig, ctx *ui.BuildContext) *scene.Node {
		m := NewMentions([]string{"a", "b"})
		n := r.mount(m)
		m.Show(ctx)
		return n
	})
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// antd `.ant-form-item-label` overflow:hidden + nowrap：超长标签裁在列内，
// 不越过标签列压住控件（InputNumber 等长标签）。
func TestFormLabelColumnClipsOverflow(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 4}
	f.WrapperCol = FormCol{Span: 20}
	f.Items = []FormItem{{Name: "x", Label: "A very long label exceeds column", Child: &Input{HitLabel: "clip-in"}}}
	c, _ := newFormContainer(t, f, 600, 160)
	formFrames(c, 3)
	label := formFind(c, "form-label")
	if label == nil {
		t.Fatal("未找到 form-label")
	}
	clipped := false
	for p := label; p != nil; p = p.Parent() {
		if p.Clip() != nil {
			clipped = true
			break
		}
	}
	if !clipped {
		t.Fatal("标签行缺少裁剪（超长标签会越界压到控件列）")
	}
}

// Form.List 增行后外层自动高容器必须同步增高（卡片不增高的组件级回归）。
func TestFormListAddGrowsOuterContainer(t *testing.T) {
	f := NewForm()
	fl := NewFormList("names")
	fl.RenderRow = func(rcx *FormListRenderCtx) ui.Widget {
		in := &Input{Placeholder: "name", Width: 200}
		return &Flex{Children: []ui.Widget{&FormItem{Name: rcx.Field.Name, AutoWidth: true, Child: in}}}
	}
	fl.RenderFooter = func(rcx *FormListRenderCtx) ui.Widget {
		return &Button{Text: "Add"}
	}
	f.Items = []FormItem{{Name: "list", Child: fl}}
	c, _ := newFormContainer(t, f, 400, 600)
	formHeight := func() float32 {
		n := formFind(c, "form")
		if n == nil {
			t.Fatal("未找到 form 根节点")
		}
		return n.BoundsInRoot().H()
	}
	h0 := formHeight()
	fl.Add()
	formFrames(c, 4)
	h1 := formHeight()
	if h1 <= h0 {
		t.Fatalf("Form.List 增行后表单高未增高: %.1f -> %.1f", h0, h1)
	}
}

// assertWithin 断言子树节点 bounds 不超出 root（容差 tol）。用于触发框文本/
// 后缀/拖拽区内嵌内容：布局后不得溢出控件盒（溢出会压到邻列/邻卡片）。
func assertWithin(t *testing.T, root *scene.Node, tol float32, what string) {
	t.Helper()
	rb := root.BoundsInRoot()
	var walk func(n *scene.Node)
	walk = func(n *scene.Node) {
		for _, ch := range n.Children() {
			cb := ch.BoundsInRoot()
			if cb.Min.X < rb.Min.X-tol || cb.Min.Y < rb.Min.Y-tol ||
				cb.Max.X > rb.Max.X+tol || cb.Max.Y > rb.Max.Y+tol {
				t.Fatalf("%s: 子节点 %v/%s 溢出 [%v] root=[%v]", what, ch.Kind(), ch.HitSpec().Label, cb, rb)
			}
			walk(ch)
		}
	}
	walk(root)
}

func TestControlTriggerContentFitsBox(t *testing.T) {
	t.Run("Select 长占位", func(t *testing.T) {
		r := newControlRig()
		sel := &Select{Width: 180, Placeholder: "Please select a very long placeholder text", Items: []SelectOption{{Label: "A", Value: "a"}}}
		r.mount(sel)
		n := formFindNode(r.root, "select")
		if n == nil {
			t.Fatal("未找到 select")
		}
		assertWithin(t, n, 0.6, "Select")
	})
	t.Run("TreeSelect 长占位", func(t *testing.T) {
		r := newControlRig()
		ts := &TreeSelect{Width: 184, Placeholder: "Please select a very long placeholder text", Nodes: []TreeNode{{Key: "a", Label: "A"}}}
		r.mount(ts)
		n := formFindNode(r.root, "tree-select")
		if n == nil {
			t.Fatal("未找到 tree-select")
		}
		assertWithin(t, n, 0.6, "TreeSelect")
	})
	t.Run("TimePicker 长占位", func(t *testing.T) {
		r := newControlRig()
		tp := &TimePicker{Width: 200, Placeholder: "Please select a very long placeholder text"}
		r.mount(tp)
		n := formFindNode(r.root, "time-picker")
		if n == nil {
			t.Fatal("未找到 time-picker")
		}
		assertWithin(t, n, 0.6, "TimePicker")
	})
	t.Run("DatePicker 单值", func(t *testing.T) {
		r := newControlRig()
		d := &DatePicker{Width: 120, Placeholder: "Please select a very long date placeholder", HitLabel: "dp-fit"}
		r.mount(d)
		n := formFindNode(r.root, "dp-fit")
		if n == nil {
			t.Fatal("未找到 dp-fit")
		}
		assertWithin(t, n, 0.6, "DatePicker")
	})
	t.Run("DatePicker 范围[showTime]", func(t *testing.T) {
		r := newControlRig()
		d := &DatePicker{Range: true, ShowTime: true, Width: 360, Placeholder: "", Placeholder2: "", HitLabel: "dpr-fit"}
		r.mount(d)
		n := formFindNode(r.root, "dpr-fit")
		if n == nil {
			t.Fatal("未找到 dpr-fit")
		}
		assertWithin(t, n, 0.6, "DatePicker Range")
	})
}

// Upload Dragger 内容（图标+主行+提示）必须在框内居中，不得因布局前
// Size()=0 手工定位而偏右溢出（validate-other Dragger 曾溢出 97px）。
func TestUploadDraggerContentFitsBox(t *testing.T) {
	r := newControlRig()
	up := NewUpload()
	up.Dragger = true
	up.Width = 320
	up.ButtonText = "Click or drag file to this area to upload"
	up.Hint = "Support for a single or bulk upload."
	r.mount(up)
	n := formFindNode(r.root, "upload-dragger")
	if n == nil {
		t.Fatal("未找到 upload-dragger")
	}
	assertWithin(t, n, 0.6, "Upload Dragger")
}

func formFindNode(root *scene.Node, label string) *scene.Node {
	var out *scene.Node
	root.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}
