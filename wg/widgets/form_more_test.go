package widgets

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func TestFormValueTransforms(t *testing.T) {
	// Normalize：键入值先变换再入 store，并回写控件。
	f := NewForm()
	in := NewInput("")
	f.Items = []FormItem{{
		Name:  "code",
		Label: "Code",
		Normalize: func(value, prevValue any, prevValues map[string]any) any {
			s, _ := value.(string)
			return strings.ToUpper(strings.TrimSpace(s))
		},
		Child: in,
	}}
	f.Build(formTestCtx())
	in.Editor().SetValue(input.EditingValue{Text: " ab "})
	if got := f.GetFieldValue("code"); got != "AB" {
		t.Fatalf("Normalize store=%v want AB", got)
	}
	if in.Value != "AB" {
		t.Fatalf("Normalize 回写控件=%q want AB", in.Value)
	}

	// GetValueFromEvent：控件原始值 → 字段值。
	f2 := NewForm()
	in2 := NewInput("")
	f2.Items = []FormItem{{
		Name:  "tag",
		Label: "Tag",
		GetValueFromEvent: func(raw any) any {
			return "raw:" + fmt.Sprint(raw)
		},
		Child: in2,
	}}
	f2.Build(formTestCtx())
	in2.Editor().SetValue(input.EditingValue{Text: "hello"})
	if got := f2.GetFieldValue("tag"); got != "raw:hello" {
		t.Fatalf("GetValueFromEvent=%v want raw:hello", got)
	}

	// GetValueProps：store 值 → 控件显示值。
	f3 := NewForm()
	in3 := NewInput("")
	f3.InitialValues = map[string]any{"p": "v"}
	f3.Items = []FormItem{{
		Name:  "p",
		Label: "P",
		GetValueProps: func(value any) any {
			return fmt.Sprint(value) + "!"
		},
		Child: in3,
	}}
	f3.Build(formTestCtx())
	if in3.Value != "v!" {
		t.Fatalf("GetValueProps 控件=%q want v!", in3.Value)
	}
}

type formWatchProbe struct {
	ui.Base
	onBuild func(ctx *ui.BuildContext)
}

func (p *formWatchProbe) Build(ctx *ui.BuildContext) *scene.Node {
	if p.onBuild != nil {
		p.onBuild(ctx)
	}
	return scene.Empty()
}

func TestFormWatchAndHooks(t *testing.T) {
	f := NewForm()
	in := NewInput("")
	var gotWatch, gotPreserve any
	var gotForm *Form
	probe := &formWatchProbe{onBuild: func(ctx *ui.BuildContext) {
		gotWatch = FormWatch(ctx, "x")
		gotPreserve = FormWatch(ctx, "ghost", true)
		gotForm = FormFromContext(ctx)
	}}
	f.Items = []FormItem{
		{Name: "x", Label: "X", Child: in},
		{Name: "", Child: probe},
	}
	f.store["ghost"] = "g"
	c, _ := newFormContainer(t, f, 600, 300)
	if gotForm != f || gotWatch != nil || gotPreserve != "g" {
		t.Fatalf("hooks build: form=%v watch=%v preserve=%v", gotForm, gotWatch, gotPreserve)
	}
	f.SetFieldsValue(map[string]any{"x": "v"})
	f.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if gotWatch != "v" {
		t.Fatalf("FormWatch=%v want v", gotWatch)
	}
	if got := FormWatchOn(f, "x", false); got != "v" {
		t.Fatalf("FormWatchOn=%v", got)
	}
	if got := FormWatchOn(f, "ghost", true); got != "g" {
		t.Fatalf("FormWatchOn preserve=%v", got)
	}
	if got := FormWatchOn(f, "ghost", false); got != nil {
		t.Fatalf("FormWatchOn 非 preserve 不应返回未注册字段: %v", got)
	}
	if UseForm() == nil {
		t.Fatal("UseForm 应返回实例")
	}
}

func TestFormNoStyleTooltipAndLabelFocus(t *testing.T) {
	// noStyle：不渲染 label/包装，仅保留字段绑定与校验。
	f := NewForm()
	in := NewInput("")
	f.Items = []FormItem{{
		Name: "a", NoStyle: true, Rules: []FormRule{{Required: true, Message: "必填"}}, Child: in,
	}}
	c, _ := newFormContainer(t, f, 400, 200)
	if formFind(c, "form-item") != nil || formFind(c, "form-label") != nil {
		t.Fatal("noStyle 不应渲染表单项包装")
	}
	if _, errs := f.ValidateFields(); len(errs) == 0 || errs[0].Errors[0] != "必填" {
		t.Fatalf("noStyle 校验未保留: %v", errs)
	}

	// tooltip + 标签点击聚焦。
	f2 := NewForm()
	in2 := NewInput("")
	f2.Tooltip = &FormTooltip{Title: "全局提示"}
	f2.Items = []FormItem{{
		Name: "b", Label: "姓名", Tooltip: &FormTooltip{Title: "请输入姓名"}, Child: in2,
	}}
	c2, _ := newFormContainer(t, f2, 600, 200)
	tipNode := formFind(c2, "form-tooltip")
	if tipNode == nil {
		t.Fatal("标签 tooltip 节点缺失")
	}
	// 裸图标 tooltip 需可悬停并真正弹出提示（不能被 form-label 整行抢走命中）。
	tp := tipNode.BoundsInRoot().Center()
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: tp, PosRoot: tp, Time: time.Now()})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if ents := c2.Overlay().Entries(); len(ents) == 0 {
		t.Fatal("悬停标签 tooltip 图标应弹出提示浮层")
	}
	// 移开指针关闭提示，避免干扰后续标签点击聚焦。
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse, Pos: geom.Pt(0, 0), PosRoot: geom.Pt(0, 0), Time: time.Now()})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	label := formFind(c2, "form-label")
	if label == nil {
		t.Fatal("form-label 缺失")
	}
	center := label.BoundsInRoot().Center()
	now := time.Now()
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: center, PosRoot: center, Time: now})
	c2.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: center, PosRoot: center, Time: now.Add(10 * time.Millisecond)})
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if in2.focus == nil || !in2.focus.Focused() {
		t.Fatal("点击标签应聚焦控件")
	}
}

func TestFormFeedbackAndUnderlined(t *testing.T) {
	f := NewForm()
	in := NewInput("")
	sel := NewSelect([]string{"A", "B"})
	f.Items = []FormItem{
		{Name: "ok", Label: "Ok", ValidateStatus: FormValidateSuccess, HasFeedback: true, Child: in},
		{Name: "bad", Label: "Bad", ValidateStatus: FormValidateError, HasFeedback: true, Child: sel},
	}
	c, _ := newFormContainer(t, f, 600, 300)
	if got := formAll(c, "form-feedback"); len(got) != 2 {
		t.Fatalf("hasFeedback 图标数=%d want 2", len(got))
	}

	// underlined：圆角 0、外盒无描边、底部 1px 线节点。
	u := &Input{Variant: InputUnderlined, Width: 200, Height: 32}
	un := u.Build(formTestCtx())
	if un == nil || un.Box() == nil {
		t.Fatal("underlined Input 未构建")
	}
	if un.Box().Radius != 0 || un.Box().Border.Style != 0 {
		t.Fatalf("underlined 外盒 radius=%v border=%v", un.Box().Radius, un.Box().Border.Style)
	}
	if len(un.Children()) == 0 {
		t.Fatal("underlined 底部线缺失")
	}
	// Form.Variant 传播。
	f2 := NewForm()
	uin := NewInput("")
	f2.Variant = InputUnderlined
	f2.Items = []FormItem{{Name: "u", Label: "U", Child: uin}}
	newFormContainer(t, f2, 600, 200)
	if uin.Variant != InputUnderlined {
		t.Fatalf("Form.Variant 未传播: %v", uin.Variant)
	}
	// InputNumber 状态传播。
	f3 := NewForm()
	num := NewInputNumber(0, 10, 1)
	f3.Items = []FormItem{{Name: "n", Label: "N", ValidateStatus: FormValidateError, Child: num}}
	newFormContainer(t, f3, 600, 200)
	if num.Status != InputStatusError {
		t.Fatalf("InputNumber status=%v want error", num.Status)
	}
}

func TestFormResponsiveColColonAndItemLayout(t *testing.T) {
	c := FormCol{Span: 6, Offset: 1, Xs: &FormCol{Span: 12}, Md: &FormCol{Span: 8, Offset: 2}}
	if span, off := resolveFormCol(c, 500); span != 12 || off != 1 {
		t.Fatalf("xs resolve = %d/%d want 12/1", span, off)
	}
	if span, off := resolveFormCol(c, 800); span != 8 || off != 2 {
		t.Fatalf("md resolve = %d/%d want 8/2", span, off)
	}

	colonFalse := false
	f := NewForm()
	f.Colon = &colonFalse
	f.Items = []FormItem{{Name: "a", Label: "Name:", Child: NewInput("")}}
	c1, _ := newFormContainer(t, f, 800, 200)
	if formFindText(c1, "Name:") == nil {
		t.Fatal("colon=false 不应剥离标签尾部冒号")
	}
	if formFindText(c1, "\u00a0") == nil {
		t.Fatal("colon=false 应以 NBSP 占位")
	}

	// 默认 colon=true：剥离尾部冒号并渲染 ":"。
	f2 := NewForm()
	f2.Items = []FormItem{{Name: "a", Label: "Name:", Child: NewInput("")}}
	c2, _ := newFormContainer(t, f2, 800, 200)
	if formFindText(c2, "Name") == nil || formFindText(c2, "Name:") != nil {
		t.Fatal("colon=true 应剥离标签尾部冒号")
	}
	if formFindText(c2, ":") == nil {
		t.Fatal("colon=true 应渲染冒号")
	}

	// 单项 Layout 覆盖 Form：horizontal 表单里单项 vertical 时标签在上。
	f3 := NewForm()
	f3.Items = []FormItem{{
		Name: "v", Label: "V", Layout: FormItemLayoutVertical, Child: NewInput(""),
	}}
	c3, _ := newFormContainer(t, f3, 800, 300)
	item := formFind(c3, "form-item")
	if item == nil {
		t.Fatal("form-item 缺失")
	}
	row := item.Children()[0]
	labelCol, ctrlCol := row.Children()[0], row.Children()[1]
	if labelCol.BoundsInRoot().Max.Y > ctrlCol.BoundsInRoot().Min.Y+1 {
		t.Fatalf("单项 vertical 应上下排列: label=%v ctrl=%v", labelCol.BoundsInRoot(), ctrlCol.BoundsInRoot())
	}
}

func TestFormListWarningsAndBoundEdit(t *testing.T) {
	f := NewForm()
	l := NewFormList("items", "name")
	l.RowRules = map[string][]FormRule{"name": {{Required: true, Message: "行必填"}}}
	l.Rules = []FormListRule{{
		Validator:   func(vals []map[string]any) string { return "列表提示" },
		WarningOnly: true,
	}}
	f.InitialValues = map[string]any{"items": []map[string]any{{"name": "a"}, {"name": "b"}}}
	f.Items = []FormItem{{Name: "", Child: l}}
	c, _ := newFormContainer(t, f, 600, 400)
	if l.Len() != 2 {
		t.Fatalf("初始行数=%d want 2", l.Len())
	}
	in := l.rowInputs[l.Rows[0].Key]["name"]
	if in == nil {
		t.Fatal("行输入框池缺失")
	}
	in.Editor().SetValue(input.EditingValue{Text: "z"})
	if got := f.GetFieldValue("items[0].name"); got != "z" {
		t.Fatalf("列表字段编辑同步=%v want z", got)
	}
	if got := l.Values()["items[0].name"]; got != "z" {
		t.Fatalf("列表 Values 未同步=%v want z", got)
	}
	if _, errs := f.ValidateFields(); len(errs) != 0 {
		t.Fatalf("warningOnly 列表规则不应阻塞: %v", errs)
	}
	if len(l.Warnings) == 0 || l.Warnings[0] != "列表提示" {
		t.Fatalf("列表警告=%v", l.Warnings)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if formFind(c, "form-list-warning") == nil {
		t.Fatal("列表警告节点未渲染")
	}
	in.Editor().SetValue(input.EditingValue{Text: ""})
	if _, errs := f.ValidateFields(); len(errs) == 0 {
		t.Fatal("行必填应报错")
	}
	if got := f.GetFieldError("items[0].name"); len(got) == 0 || got[0] != "行必填" {
		t.Fatalf("行字段错误=%v", got)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if formFind(c, "form-error") == nil {
		t.Fatal("行错误节点未渲染")
	}
}

func TestFormSetFieldsAndResetNamed(t *testing.T) {
	f := NewForm()
	f.Items = []FormItem{
		{Name: "a", Label: "A", Child: NewInput("")},
		{Name: "b", Label: "B", Child: NewInput("")},
	}
	f.Build(formTestCtx())
	f.SetFieldsValue(map[string]any{"a": "1", "b": "2"})
	var changed []string
	f.OnFieldsChange = func(cf, all []FieldData) {
		for _, d := range cf {
			changed = append(changed, d.Name)
		}
	}
	f.SetFields(FieldData{Name: "a", Value: "9", Errors: []string{"e"}, Touched: true})
	if f.GetFieldValue("a") != "9" {
		t.Fatalf("SetFields 值=%v", f.GetFieldValue("a"))
	}
	if got := f.GetFieldError("a"); len(got) != 1 || got[0] != "e" {
		t.Fatalf("SetFields 错误=%v", got)
	}
	if len(changed) != 1 || changed[0] != "a" {
		t.Fatalf("SetFields onFieldsChange=%v", changed)
	}
	f.ResetFields("a")
	if f.GetFieldValue("a") != nil || f.GetFieldValue("b") != "2" {
		t.Fatalf("按名重置后 a=%v b=%v", f.GetFieldValue("a"), f.GetFieldValue("b"))
	}
}

func TestFormLabelWrapAndValuePropNameDefault(t *testing.T) {
	f := NewForm()
	f.LabelWrap = true
	f.LabelCol = FormCol{Span: 4}
	f.Items = []FormItem{{Name: "a", Label: "这是一个很长的标签名称", Child: NewInput("")}}
	c, _ := newFormContainer(t, f, 600, 300)
	labelRow := formFind(c, "form-label")
	if labelRow == nil {
		t.Fatal("form-label 缺失")
	}
	if h := labelRow.BoundsInRoot().H(); h <= 40 {
		t.Fatalf("labelWrap 应换行增高: h=%v", h)
	}

	// 默认 valuePropName=value：布尔控件不参与取值/回填（antd FAQ 语义）。
	f2 := NewForm()
	cb := NewCheckbox("同意", false)
	f2.InitialValues = map[string]any{"agree": true}
	f2.Items = []FormItem{{Name: "agree", Label: "同意", Child: cb}}
	f2.Build(formTestCtx())
	if cb.Checked {
		t.Fatal("未设 ValuePropName=checked 的 Checkbox 不应被回填")
	}
	if f2.GetFieldValue("agree") != true {
		t.Fatalf("未绑定时 store 初始值应保持: %v", f2.GetFieldValue("agree"))
	}
}

func TestFormValidateStatusRendersOnInput(t *testing.T) {
	f := NewForm()
	in := &Input{Value: "错误值", HitLabel: "state-error"}
	f.Items = []FormItem{{
		Name: "err", Label: "错误", ValidateStatus: FormValidateError, HasFeedback: true,
		Help: "错误说明文字", Extra: "额外提示文字", Child: in,
	}}
	c, _ := newFormContainer(t, f, 904, 300)
	if in.Status != InputStatusError {
		t.Fatalf("Input.Status=%v want error", in.Status)
	}
	n := formFind(c, "state-error")
	if n == nil || n.Box() == nil {
		t.Fatal("state-error 节点缺失")
	}
	if n.Box().Border.Style == 0 {
		t.Fatalf("错误态输入框缺边框: %+v", n.Box())
	}
	// 校验失败驱动的状态（无 ValidateStatus 覆盖）。
	f2 := NewForm()
	in2 := &Input{HitLabel: "err2"}
	f2.Items = []FormItem{{
		Name: "x", Label: "X", Rules: []FormRule{{Required: true, Message: "必填"}}, Child: in2,
	}}
	c2, _ := newFormContainer(t, f2, 600, 200)
	f2.ValidateFields()
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if in2.Status != InputStatusError {
		t.Fatalf("校验失败后 Input.Status=%v want error", in2.Status)
	}
}

func TestFormControlledSyncNoSpuriousValidate(t *testing.T) {
	f := NewForm()
	in := NewInput("")
	f.Items = []FormItem{{
		Name: "x", Label: "X", Rules: []FormRule{{Required: true, Message: "必填"}}, Child: in,
	}}
	c, _ := newFormContainer(t, f, 600, 200)
	f.Submit()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if formFindText(c, "必填") == nil {
		t.Fatal("空提交应显示必填错误")
	}
	var changes int
	f.OnValuesChange = func(changed, all map[string]any) { changes++ }
	// ResetFields 回填控件不得触发用户变更回调或重新校验。
	f.ResetFields()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(f.GetFieldError("x")) != 0 || formFind(c, "form-error") != nil {
		t.Fatalf("ResetFields 后错误复现: %v", f.GetFieldError("x"))
	}
	if changes != 0 {
		t.Fatalf("ResetFields 触发 OnValuesChange %d 次", changes)
	}
	// 有值后 SetFieldsValue 回填空串同样不得重新校验。
	in.Editor().SetValue(input.EditingValue{Text: "abc"})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	changes = 0
	f.SetFieldsValue(map[string]any{"x": ""})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(f.GetFieldError("x")) != 0 || formFind(c, "form-error") != nil {
		t.Fatalf("SetFieldsValue 后错误复现: %v", f.GetFieldError("x"))
	}
	if changes != 0 {
		t.Fatalf("SetFieldsValue 触发 OnValuesChange %d 次", changes)
	}
}

func TestFormAdapterBindingsRemainingControls(t *testing.T) {
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	t1 := time.Date(2026, 1, 2, 8, 30, 0, 0, time.Local)
	cpStr := func(s []string) []string { return append([]string(nil), s...) }
	run := func(name string, ctrl ui.Widget, vpn string, initVal any, read func() any, change func(), want, setVal any) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			f := NewForm()
			f.Items = []FormItem{{Name: "v", Label: "V", ValuePropName: vpn, Child: ctrl}}
			if initVal != nil {
				f.InitialValues = map[string]any{"v": initVal}
			}
			f.Build(formTestCtx())
			if got := f.GetFieldValue("v"); !reflect.DeepEqual(got, read()) {
				t.Fatalf("初始 store=%#v 控件=%#v", got, read())
			}
			change()
			ctrl.(interface{ formNotifyChange() }).formNotifyChange()
			if got := f.GetFieldValue("v"); !reflect.DeepEqual(got, want) {
				t.Fatalf("变更 store=%#v want %#v", got, want)
			}
			f.SetFieldsValue(map[string]any{"v": setVal})
			if got := f.GetFieldValue("v"); !reflect.DeepEqual(got, setVal) {
				t.Fatalf("SetFieldsValue store=%#v want %#v", got, setVal)
			}
			if got := read(); !reflect.DeepEqual(got, setVal) {
				t.Fatalf("SetFieldsValue 回填控件=%#v want %#v", got, setVal)
			}
		})
	}

	num := NewInputNumber(0, 10, 0)
	run("InputNumber", num, "", float32(3), func() any { return num.Value },
		func() { num.Value = 5 }, float32(5), float32(7))

	sl := NewSlider(0, 10, 1)
	run("Slider", sl, "", float32(4), func() any { return sl.Value },
		func() { sl.Value = 6 }, float32(6), float32(8))

	rt := NewRate()
	run("Rate", rt, "", float32(3), func() any { return rt.Value },
		func() { rt.Value = 4 }, float32(4), float32(5))

	dp := NewDatePicker()
	run("DatePicker", dp, "", t0, func() any { return dp.Value },
		func() { dp.Value = t0.Add(24 * time.Hour) }, t0.Add(24*time.Hour), t0.Add(48*time.Hour))

	tp := NewTimePicker()
	run("TimePicker", tp, "", t1, func() any { return tp.Value },
		func() { tp.Value = t1.Add(time.Hour) }, t1.Add(time.Hour), t1.Add(2*time.Hour))

	cas := NewCascader()
	run("Cascader", cas, "", []string{"a", "b"}, func() any { return cpStr(cas.Value) },
		func() { cas.Value = []string{"x"} }, []string{"x"}, []string{"c", "d"})

	ts := NewTreeSelect(nil)
	run("TreeSelect", ts, "", "a", func() any { return ts.Value },
		func() { ts.Value = "b" }, "b", "c")

	mn := NewMentions([]string{"a"})
	run("Mentions", mn, "", "hi", func() any { return mn.Value },
		func() { mn.Value = "yo" }, "yo", "zz")

	tr := NewTransfer([]TransferItem{{Key: "a", Title: "A"}})
	run("Transfer", tr, "", []string{"a"}, func() any { return cpStr(tr.TargetKeys) },
		func() { tr.TargetKeys = []string{"b"} }, []string{"b"}, []string{"c"})

	up := NewUpload()
	upInit := []UploadFile{{UID: "1", Name: "one"}}
	upRead := func() any { return append([]UploadFile(nil), up.Files...) }
	run("Upload", up, "", upInit, upRead,
		func() { up.Files = []UploadFile{{UID: "2", Name: "two"}} },
		[]UploadFile{{UID: "2", Name: "two"}}, []UploadFile{{UID: "3", Name: "three"}})

	cp := NewColorPicker()
	run("ColorPicker", cp, "", "#1677FF", func() any { return cp.Value },
		func() { cp.Value = "#FF0000" }, "#FF0000", "#00FF00")

	rd := NewRadio("R", false)
	run("Radio", rd, "checked", true, func() any { return rd.Checked },
		func() { rd.Checked = false }, false, true)
}

type customFormField struct {
	ui.Base
	val   string
	hook  func()
	focus *input.FocusNode
}

func (c *customFormField) Build(ctx *ui.BuildContext) *scene.Node {
	n := scene.Box(scene.BoxSpec{})
	n.SetHit(scene.HitSpec{Label: "custom-field"})
	return n
}
func (c *customFormField) FormFieldValue() any              { return c.val }
func (c *customFormField) SetFormFieldValue(v any)          { c.val = fmt.Sprint(v); c.MarkDirty() }
func (c *customFormField) SetFormFieldChangeHook(fn func()) { c.hook = fn }
func (c *customFormField) FormFieldFocus() *input.FocusNode {
	if c.focus == nil {
		c.focus = input.NewFocusNode(true)
	}
	return c.focus
}

func TestFormCustomControlAdapter(t *testing.T) {
	f := NewForm()
	cf := &customFormField{}
	f.Items = []FormItem{
		{Name: "c", Label: "C", Rules: []FormRule{{Required: true, Message: "必填"}}, Child: cf},
	}
	c, _ := newFormContainer(t, f, 500, 200)
	f.Submit()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(f.GetFieldError("c")) == 0 || formFindText(c, "必填") == nil {
		t.Fatalf("自定义控件必填未生效: %v", f.GetFieldError("c"))
	}
	if cf.hook == nil {
		t.Fatal("自定义控件未注入变更钩子")
	}
	cf.val = "hi"
	cf.hook()
	if got := f.GetFieldValue("c"); got != "hi" {
		t.Fatalf("自定义控件值未同步: %v", got)
	}
	if len(f.GetFieldError("c")) != 0 {
		t.Fatalf("自定义控件变更后错误未清除: %v", f.GetFieldError("c"))
	}
	f.SetFieldsValue(map[string]any{"c": "next"})
	if cf.val != "next" {
		t.Fatalf("SetFieldsValue 未回填自定义控件: %q", cf.val)
	}
}

func TestFormButtonContextPropagation(t *testing.T) {
	f := NewForm()
	b := NewButton("提交")
	small := ui.SizeSmall
	f.Size = &small
	f.Disabled = true
	f.Items = []FormItem{{Name: "", Child: b}}
	f.Build(formTestCtx())
	if b.Size != ui.SizeSmall || !b.Disabled {
		t.Fatalf("Button size=%v disabled=%v want small,true", b.Size, b.Disabled)
	}
	large := ui.SizeLarge
	f.Size = &large
	f.Disabled = false
	f.Build(formTestCtx())
	if b.Size != ui.SizeLarge || b.Disabled {
		t.Fatalf("Button size=%v disabled=%v want large,false", b.Size, b.Disabled)
	}
	// 显式 small/large 保留（不被 Form.size 覆盖）。
	b2 := NewButton("保留")
	b2.Size = ui.SizeSmall
	f2 := NewForm()
	f2.Size = &large
	f2.Items = []FormItem{{Name: "", Child: b2}}
	f2.Build(formTestCtx())
	if b2.Size != ui.SizeSmall {
		t.Fatalf("显式 small 被覆盖: %v", b2.Size)
	}
	// 默认 medium（NewButton）随 Form.size。
	b3 := NewButton("默认")
	f3 := NewForm()
	f3.Size = &large
	f3.Items = []FormItem{{Name: "", Child: b3}}
	f3.Build(formTestCtx())
	if b3.Size != ui.SizeLarge {
		t.Fatalf("默认 Button 未随 Form.size: %v", b3.Size)
	}
}
