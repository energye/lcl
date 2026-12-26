package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

func formTestCtx() *ui.BuildContext { return dataCtx() }

func formFieldsErr(t *testing.T, f *Form, name string) []string {
	t.Helper()
	_, errs := f.ValidateFields()
	for _, e := range errs {
		if canonFormName(e.Name) == canonFormName(name) {
			return e.Errors
		}
	}
	return nil
}

func TestFormRulesCore(t *testing.T) {
	f := NewForm()
	f.Rules("name", FormRule{Required: true, Min: 2, Max: 5})
	f.Rules("email", FormRule{Type: "email"})
	f.Rules("url", FormRule{Type: "url"})
	f.Rules("tel", FormRule{Type: "tel"})
	f.Rules("age", FormRule{Type: "integer", Min: 18, Max: 60})
	f.Rules("code", FormRule{Pattern: `^\d{4}$`, Message: "验证码为 4 位数字"})
	f.Rules("kind", FormRule{Type: "enum", Enum: []any{"a", "b"}})
	f.Rules("color", FormRule{Type: "hex"})
	f.Rules("arr", FormRule{Type: "array", Min: 2, DefaultField: &FormRule{Type: "string", Min: 2}})
	f.Rules("obj", FormRule{Type: "object", Fields: map[string]FormRule{"x": {Type: "number", Min: 1}}})

	f.SetFieldsValue(map[string]any{
		"name": "w", "email": "bad", "url": "notaurl", "tel": "12",
		"age": 16, "code": "12ab", "kind": "c", "color": "#zz", "arr": []any{"ab", "c"},
		"obj": map[string]any{"x": "bad"},
	})
	_, errs := f.ValidateFields()
	by := map[string][]string{}
	for _, e := range errs {
		by[e.Name] = e.Errors
	}
	assertMsg := func(field, want string) {
		t.Helper()
		list := by[field]
		if len(list) == 0 {
			t.Fatalf("%s 无错误，期望 %q（全部=%v）", field, want, by)
		}
		if list[0] != want {
			t.Fatalf("%s 错误 = %q，期望 %q", field, list[0], want)
		}
	}
	assertMsg("name", "name须在2-5字符之间")
	assertMsg("email", "email不是一个有效的email")
	assertMsg("url", "url不是一个有效的url")
	assertMsg("tel", "tel不是一个有效的tel")
	assertMsg("age", "age须在18-60之间")
	assertMsg("code", "验证码为 4 位数字")
	assertMsg("kind", "kind必须是其中一个[a, b]")
	assertMsg("color", "color不是一个有效的hex")
	assertMsg("arr", "arr最少2个字符")
	assertMsg("obj", "obj不是一个有效的number")

	// 合法值全通过。
	f.SetFieldsValue(map[string]any{
		"name": "wang", "email": "name@example.com", "url": "https://example.com",
		"tel": "138-0013-8000", "age": 20, "code": "1234", "kind": "a",
		"color": "#1677FF", "arr": []any{"ab", "cd"}, "obj": map[string]any{"x": 3},
	})
	if vals, errs := f.ValidateFields(); len(errs) != 0 {
		t.Fatalf("合法值应通过，errs=%v vals=%v", errs, vals)
	}
}

func TestFormRulesAdvanced(t *testing.T) {
	// transform 在校验前执行；required 判断变换后值。
	f := NewForm()
	f.Rules("trim", FormRule{Required: true, Transform: func(v any) any {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
		return v
	}})
	f.SetFieldsValue(map[string]any{"trim": "   "})
	if !strings.Contains(strings.Join(formFieldsErr(t, f, "trim"), "|"), "请输入trim") {
		t.Fatalf("transform+required 应失败: %v", formFieldsErr(t, f, "trim"))
	}

	// 自定义模板 + 变量 + 转义。
	f2 := NewForm()
	f2.ValidateMessages = map[string]string{"required": "请填写${label}", "string.min": "${label}至少${min}字"}
	f2.Rules("user", FormRule{Required: true, Min: 3, Message: ""})
	f2.SetFieldsValue(map[string]any{"user": "a"})
	if got := formFieldsErr(t, f2, "user"); len(got) == 0 || got[0] != "user至少3字" {
		t.Fatalf("自定义模板 = %v", got)
	}
	f3 := NewForm()
	f3.Rules("x", FormRule{Required: true, Message: "${label}-\\${label}"})
	if got := formFieldsErr(t, f3, "x"); len(got) == 0 || got[0] != "x-${label}" {
		t.Fatalf("转义模板 = %v", got)
	}

	// 动态规则（RuleRender）。
	f4 := NewForm()
	f4.Rules("mode")
	f4.Rules("confirm", FormRule{Dynamic: func(form *Form) FormRule {
		if form.GetFieldValue("mode") == "strict" {
			return FormRule{Required: true, Message: "严格模式必填"}
		}
		return FormRule{}
	}})
	if len(formFieldsErr(t, f4, "confirm")) != 0 {
		t.Fatal("宽松模式不应报错")
	}
	f4.SetFieldsValue(map[string]any{"mode": "strict"})
	if got := formFieldsErr(t, f4, "confirm"); len(got) == 0 || got[0] != "严格模式必填" {
		t.Fatalf("动态规则应报错: %v", got)
	}

	// warningOnly 不阻塞且进入 Warnings。
	f5 := NewForm()
	f5.Rules("w", FormRule{Required: true, WarningOnly: true, Message: "仅警告"})
	if _, errs := f5.ValidateFields(); len(errs) != 0 {
		t.Fatalf("warningOnly 不应阻塞: %v", errs)
	}
	if f5.GetFieldWarning("w")[0] != "仅警告" {
		t.Fatalf("Warnings=%v", f5.GetFieldWarning("w"))
	}

	// validateFirst：默认收集全部规则错误；true 首错即停。
	f6 := NewForm()
	rules := []FormRule{{Required: true, Message: "A"}, {Min: 2, Message: "B"}}
	e, _ := f6.validateRuleSet("f", "f", "", rules, "onSubmit", false, nil)
	if len(e) != 1 || e[0] != "A" {
		// 空值时 Min 规则跳过（async-validator 语义），换非空值。
		e, _ = f6.validateRuleSet("f", "f", "x", []FormRule{{Pattern: `^\d+$`, Message: "A"}, {Min: 2, Message: "B"}}, "onSubmit", false, nil)
		if len(e) != 2 || e[0] != "A" || e[1] != "B" {
			t.Fatalf("collect all=%v", e)
		}
		e, _ = f6.validateRuleSet("f", "f", "x", []FormRule{{Pattern: `^\d+$`, Message: "A"}, {Min: 2, Message: "B"}}, "onSubmit", true, nil)
		if len(e) != 1 || e[0] != "A" {
			t.Fatalf("validateFirst=%v", e)
		}
	}

	// messageVariables。
	f7 := NewForm()
	f7.Rules("pwd", FormRule{Required: true, Message: "${label}${hint}"})
	f7.fields["pwd"] = f7.ensureField("pwd")
	f7.fields["pwd"].messageVars = map[string]string{"hint": "不能为空"}
	if got := formFieldsErr(t, f7, "pwd"); len(got) == 0 || got[0] != "pwd不能为空" {
		t.Fatalf("messageVariables=%v", got)
	}

	// 规则级 ValidateTrigger 仅在匹配的触发时机执行。
	f8 := NewForm()
	ff := f8.ensureField("t")
	ff.label = "t"
	ff.rules = []FormRule{{Required: true, Message: "req"}, {ValidateTrigger: []string{"onBlur"}, Min: 3, Message: "blurMin"}}
	e, _ = f8.validateRuleSet("t", "t", "", []FormRule{{Required: true, Message: "req"}}, "onChange", false, nil)
	_ = e
	val := "x"
	errs, _ := f8.validateRuleSet("t", "t", val, ff.rules, "onChange", false, nil)
	if len(errs) != 0 {
		t.Fatalf("onChange 不应执行 onBlur 规则: %v", errs)
	}
	errs, _ = f8.validateRuleSet("t", "t", val, ff.rules, "onBlur", false, nil)
	if len(errs) != 1 || errs[0] != "blurMin" {
		t.Fatalf("onBlur 应执行: %v", errs)
	}
}

func TestFormRuleValidateFirstField(t *testing.T) {
	// Item.ValidateFirst=true：两条失败规则只保留首错。
	f := NewForm()
	f.Items = []FormItem{{Name: "f", Label: "F", ValidateFirst: true, Child: NewInput(""),
		Rules: []FormRule{{Pattern: `^\d+$`, Message: "A"}, {Min: 2, Message: "B"}}}}
	f.SetFieldValue("f", "x")
	f.Build(formTestCtx())
	if _, errs := f.ValidateFields(); len(errs) == 0 || len(errs[0].Errors) != 1 || errs[0].Errors[0] != "A" {
		t.Fatalf("validateFirst errs=%v", errs)
	}
	// 默认 false：收集两条。
	f2 := NewForm()
	f2.Items = []FormItem{{Name: "f", Label: "F", Child: NewInput(""),
		Rules: []FormRule{{Pattern: `^\d+$`, Message: "A"}, {Min: 2, Message: "B"}}}}
	f2.SetFieldValue("f", "x")
	f2.Build(formTestCtx())
	if _, errs := f2.ValidateFields(); len(errs) == 0 || len(errs[0].Errors) != 2 {
		t.Fatalf("collect-all errs=%v", errs)
	}
}

func TestFormValuesNamePathAndControlledFields(t *testing.T) {
	f := NewForm()
	f.SetFieldsValue(map[string]any{
		"users": []map[string]any{{"name": "张三"}, {"name": "李四"}},
		"meta":  map[string]any{"age": 18},
	})
	if got := f.GetFieldValue("users.0.name"); got != "张三" {
		t.Fatalf("name path get = %v", got)
	}
	if got := f.GetFieldValue("users[1].name"); got != "李四" {
		t.Fatalf("name path get = %v", got)
	}
	if got := f.GetFieldValue("meta.age"); got == nil {
		t.Fatal("嵌套 map 平铺取值失败")
	}
	f.SetFieldValue("users[0].name", "王五")
	if got := f.GetFieldValue("users.0.name"); got != "王五" {
		t.Fatalf("set nested = %v", got)
	}
	if got := f.GetAllFieldsValue()["users[1].name"]; got != "李四" {
		t.Fatalf("getAll=%v", got)
	}

	// 受控 Fields：Build 叠加值/元数据。
	f2 := NewForm()
	f2.Items = []FormItem{{Name: "x", Label: "X", Child: NewInput("")}}
	f2.Fields = []FieldData{{Name: "x", Value: "locked", Errors: []string{"外部错误"}, Touched: true}}
	f2.Build(formTestCtx())
	if f2.GetFieldValue("x") != "locked" || f2.GetFieldError("x")[0] != "外部错误" {
		t.Fatalf("controlled fields 未生效: val=%v err=%v", f2.GetFieldValue("x"), f2.GetFieldError("x"))
	}
	f2.Fields = []FieldData{{Name: "x", Value: "next"}}
	f2.Build(formTestCtx())
	if f2.GetFieldValue("x") != "next" || len(f2.GetFieldError("x")) != 0 {
		t.Fatalf("controlled fields 未更新: %v / %v", f2.GetFieldValue("x"), f2.GetFieldError("x"))
	}
}

func TestFormPreserveAndPrune(t *testing.T) {
	f := NewForm()
	ctx := formTestCtx()
	f.Items = []FormItem{{Name: "keep", Label: "K", Child: NewInput("")}, {Name: "drop", Label: "D", Preserve: boolPtr(false), Child: NewInput("")}}
	f.SetFieldsValue(map[string]any{"keep": "v1", "drop": "v2"})
	f.Build(ctx)
	f.Items = nil
	f.Build(ctx)
	if f.GetFieldValue("keep") != "v1" {
		t.Fatalf("preserve 默认 true 应保留值，got %v", f.GetFieldValue("keep"))
	}
	if f.GetFieldValue("drop") != nil {
		t.Fatalf("preserve=false 应清值，got %v", f.GetFieldValue("drop"))
	}
	if len(f.GetFieldsValue()) != 0 {
		t.Fatalf("已移除字段不应在 GetFieldsValue 中: %v", f.GetFieldsValue())
	}
}

func TestFormInitialValuesAndReset(t *testing.T) {
	f := NewForm()
	f.InitialValues = map[string]any{"a": "initA", "b": map[string]any{"c": "initC"}}
	f.Items = []FormItem{
		{Name: "a", Label: "A", Child: NewInput("")},
		{Name: "b.c", Label: "C", Child: NewInput("")},
		{Name: "d", Label: "D", InitialValue: "initD", Child: NewInput("")},
	}
	f.Build(formTestCtx())
	if f.GetFieldValue("a") != "initA" || f.GetFieldValue("b.c") != "initC" || f.GetFieldValue("d") != "initD" {
		t.Fatalf("initial values=%v", f.GetFieldsValue())
	}
	f.SetFieldsValue(map[string]any{"a": "changed", "d": "changedD"})
	f.ResetFields()
	if f.GetFieldValue("a") != "initA" || f.GetFieldValue("d") != "initD" {
		t.Fatalf("reset values=%v", f.GetFieldsValue())
	}
}

type formHost struct {
	f   *Form
	w   float32
	box *scene.Node
}

func (h *formHost) Build(ctx *ui.BuildContext) *scene.Node {
	n := ctx.Build(h.f)
	box := scene.Box(scene.BoxSpec{})
	box.SetWidth(h.w)
	box.Add(n)
	h.box = box
	return box
}

func newFormContainer(t *testing.T, f *Form, w, hgt float32) (*wg.Container, *formHost) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(int(w), int(hgt))
	host := &formHost{f: f, w: w}
	c.MountWidget(host)
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	return c, host
}

func formFind(c *wg.Container, label string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil && n.HitSpec().Label == label {
			out = n
		}
		return out == nil
	})
	return out
}

func formAll(c *wg.Container, label string) []*scene.Node {
	var out []*scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == label {
			out = append(out, n)
		}
		return true
	})
	return out
}

func formFindText(c *wg.Container, src string) *scene.Node {
	var out *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if out == nil {
			if sp := n.Text(); sp != nil && sp.Src == src {
				out = n
			}
		}
		return out == nil
	})
	return out
}

func formNear(got, want, tol float32) bool {
	d := got - want
	return d <= tol && d >= -tol
}

func TestFormInputBindingCallbacks(t *testing.T) {
	f := NewForm()
	f.Items = []FormItem{{Name: "username", Label: "用户名", Rules: []FormRule{{Required: true, Min: 2, Message: "太短"}}, Child: NewInput("")}}
	var valChanges, fieldChanges int
	var lastChanged map[string]any
	f.OnValuesChange = func(changed, all map[string]any) {
		valChanges++
		lastChanged = changed
	}
	f.OnFieldsChange = func(changed, all []FieldData) { fieldChanges++ }
	in := f.Items[0].Child.(*Input)
	f.Build(formTestCtx())
	// 真实编辑器路径：键入触发 Input.OnChanged → Form 收集/校验。
	in.Editor().SetValue(input.EditingValue{Text: "w"})
	if f.GetFieldValue("username") != "w" {
		t.Fatalf("值未同步: %v", f.GetFieldValue("username"))
	}
	if valChanges == 0 || lastChanged["username"] != "w" {
		t.Fatalf("onValuesChange=%d changed=%v", valChanges, lastChanged)
	}
	if got := f.GetFieldError("username"); len(got) == 0 || got[0] != "太短" {
		t.Fatalf("change 触发校验失败: %v", got)
	}
	if fieldChanges == 0 {
		t.Fatal("onFieldsChange 未触发")
	}
	in.Editor().SetValue(input.EditingValue{Text: "wg"})
	if got := f.GetFieldError("username"); len(got) != 0 {
		t.Fatalf("修正后应清错: %v", got)
	}
	// Submit 成功/失败回调。
	var finished map[string]any
	var failed FormErrorInfo
	f.OnFinish = func(values map[string]any) { finished = values }
	f.OnFinishFailed = func(info FormErrorInfo) { failed = info }
	f.Submit()
	if finished == nil || finished["username"] != "wg" {
		t.Fatalf("onFinish=%v", finished)
	}
	in.Editor().SetValue(input.EditingValue{Text: ""})
	finished = nil
	failed = FormErrorInfo{}
	f.Submit()
	if len(failed.ErrorFields) == 0 {
		t.Fatalf("onFinishFailed=%v", failed)
	}
	// ResetFields 回到初始空态（antd: 未设初始值时值为 undefined）。
	f.ResetFields()
	if v := f.GetFieldValue("username"); v != nil && v != "" {
		t.Fatalf("reset 后 val=%v", v)
	}
	if len(f.GetFieldError("username")) != 0 {
		t.Fatalf("reset 后 err=%v", f.GetFieldError("username"))
	}
	if in.Value != "" {
		t.Fatalf("reset 后控件值=%q", in.Value)
	}
}

func TestFormValidateFieldsConfig(t *testing.T) {
	f := NewForm()
	f.Items = []FormItem{
		{Name: "a", Label: "A", Rules: []FormRule{{Required: true, Message: "A必填"}}, Child: NewInput("")},
		{Name: "list[0].b", Label: "B", Rules: []FormRule{{Required: true, Message: "B必填"}}, Child: NewInput("")},
	}
	f.Build(formTestCtx())
	// validateOnly：返回错误但不更新 Errors/字段状态。
	_, errs := f.ValidateFieldsConfig(FormValidateConfig{Names: []string{"a"}, ValidateOnly: true})
	if len(errs) != 1 || errs[0].Name != "a" {
		t.Fatalf("validateOnly errs=%v", errs)
	}
	if len(f.GetFieldError("a")) != 0 || f.Errors["a"] != "" {
		t.Fatal("validateOnly 不应更新错误状态")
	}
	// 非递归：只校验精确字段。
	_, errs = f.ValidateFieldsConfig(FormValidateConfig{Names: []string{"list"}})
	if len(errs) != 0 {
		t.Fatalf("非递归不应校验子路径: %v", errs)
	}
	// 递归：包含 list[0].b。
	_, errs = f.ValidateFieldsConfig(FormValidateConfig{Names: []string{"list"}, Recursive: true})
	if len(errs) != 1 || canonFormName(errs[0].Name) != "list[0].b" {
		t.Fatalf("递归校验: %v", errs)
	}
	// dirty：仅校验 touched/validated。
	_, errs = f.ValidateFieldsConfig(FormValidateConfig{Dirty: true})
	if len(errs) != 1 || canonFormName(errs[0].Name) != "list[0].b" {
		t.Fatalf("dirty 校验: %v", errs)
	}
}

func TestFormToggleAndSelectBinding(t *testing.T) {
	f := NewForm()
	cb := NewCheckbox("同意", false)
	sw := NewSwitch(false)
	sel := NewSelect([]string{"北京", "上海"})
	cbTR := true
	f.Items = []FormItem{
		{Name: "agree", Label: "同意", ValuePropName: "checked", Required: &cbTR, Child: cb},
		{Name: "on", Label: "开关", ValuePropName: "checked", Child: sw},
		{Name: "city", Label: "城市", Child: sel},
	}
	f.InitialValues = map[string]any{"agree": true, "on": true, "city": "上海"}
	f.Build(formTestCtx())
	if !cb.Checked || !sw.On || sel.Selected != 1 {
		t.Fatalf("初始值未回填: cb=%v sw=%v sel=%d", cb.Checked, sw.On, sel.Selected)
	}
	// 用户路径回调：Checkbox/Select/Switch。
	cb.Checked = false
	cb.formNotifyChange()
	if f.GetFieldValue("agree") != false {
		t.Fatalf("checkbox change=%v", f.GetFieldValue("agree"))
	}
	sw.On = false
	sw.formNotifyChange()
	if f.GetFieldValue("on") != false {
		t.Fatalf("switch change=%v", f.GetFieldValue("on"))
	}
	sel.SetSelected(0)
	if f.GetFieldValue("city") != "北京" {
		t.Fatalf("select change=%v", f.GetFieldValue("city"))
	}
	// setFieldsValue 回填控件。
	f.SetFieldsValue(map[string]any{"agree": true, "on": true, "city": "上海"})
	f.Build(formTestCtx())
	if !cb.Checked || !sw.On || sel.Selected != 1 {
		t.Fatalf("setFieldsValue 回填失败: cb=%v sw=%v sel=%d", cb.Checked, sw.On, sel.Selected)
	}
}

func TestFormListAddedBound(t *testing.T) {
	f := NewForm()
	l := NewFormList("contacts", "name", "phone")
	l.RowLabels = []string{"姓名", "电话"}
	l.RowRules = map[string][]FormRule{"name": {{Required: true, Message: "姓名必填"}}}
	l.Rules = []FormListRule{{Validator: func(values []map[string]any) string {
		if len(values) < 2 {
			return "至少两行"
		}
		return ""
	}}}
	l.Add()
	f.Items = []FormItem{{Name: "", Child: l}}
	f.Build(formTestCtx())
	if f.GetFieldValue("contacts[0].name") != "" {
		t.Fatalf("列表字段未注册: %v", f.GetFieldsValue())
	}
	if _, errs := f.ValidateFields(); len(errs) < 1 {
		t.Fatal("应报列表错误")
	}
	foundName, foundList := false, false
	for _, e := range f.GetFieldsError() {
		if e.Name == "contacts[0].name" && len(e.Errors) > 0 && e.Errors[0] == "姓名必填" {
			foundName = true
		}
	}
	for _, e := range f.listErrors {
		if len(e) > 0 && e[0] == "至少两行" {
			foundList = true
		}
	}
	if !foundName || !foundList {
		t.Fatalf("列表规则/行规则错误缺失: fields=%v list=%v", f.GetFieldsError(), f.listErrors)
	}
	// 增删/移动同步键值与键。
	l.AddWith(map[string]any{"name": "李四", "phone": "2"}, 0)
	if l.Len() != 2 {
		t.Fatalf("AddWith 行数=%d", l.Len())
	}
	if f.GetFieldValue("contacts[0].name") != "李四" {
		t.Fatalf("AddWith 插入后 store=%v", f.GetFieldsValue())
	}
	l.Move(0, 1)
	if f.GetFieldValue("contacts[1].name") != "李四" {
		t.Fatalf("Move 后 store=%v", f.GetFieldsValue())
	}
	f.SetFieldsValue(map[string]any{"contacts[0].name": "张三", "contacts[1].name": "李四"})
	if _, errs := f.ValidateFields(); len(errs) != 0 {
		t.Fatalf("两行齐备应通过: %v", errs)
	}
	l.Remove(1)
	if f.GetFieldValue("contacts[1].name") != nil {
		t.Fatalf("Remove 后字段残留: %v", f.GetFieldsValue())
	}
	if _, errs := f.ValidateFields(); len(errs) == 0 {
		t.Fatal("删除一行后列表规则应再次失败")
	}
}

func TestFormFeedbackAndDisabledSizeVariant(t *testing.T) {
	f := NewForm()
	in := NewInput("")
	sz := ui.SizeLarge
	f.Size = &sz
	f.Disabled = true
	f.Variant = InputFilled
	f.Items = []FormItem{{Name: "x", Label: "X", ValidateStatus: FormValidateError, HasFeedback: true, Child: in}}
	f.Build(formTestCtx())
	if !in.Disabled {
		t.Fatal("Form.disabled 未传播")
	}
	if in.Size != ui.SizeLarge || in.Height != 40 {
		t.Fatalf("Form.size 未传播: size=%v h=%v", in.Size, in.Height)
	}
	if in.Variant != InputFilled {
		t.Fatalf("Form.variant 未传播: %v", in.Variant)
	}
	if in.Status != InputStatusError {
		t.Fatalf("validateStatus 未传播: %v", in.Status)
	}
	// 取消禁用可恢复。
	f.Disabled = false
	f.Build(formTestCtx())
	if in.Disabled {
		t.Fatal("取消 Form.disabled 后未恢复")
	}
}

func TestFormLayoutGeometryHeadless(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 6}
	f.WrapperCol = FormCol{Span: 12, Offset: 2}
	in := NewInput("")
	f.Items = []FormItem{
		{Name: "a", Label: "Name", Child: in},
		{Name: "b", Label: "Other", LabelCol: FormCol{Span: 4, Offset: 1}, WrapperCol: FormCol{Span: 10, Offset: 1}, Child: NewInput("")},
	}
	c, _ := newFormContainer(t, f, 600, 400)
	items := formAll(c, "form-item")
	if len(items) != 2 {
		t.Fatalf("items=%d", len(items))
	}
	row0 := items[0].Children()[0]
	// row0: labelCol + wrapperOffset spacer + ctrlCol
	if len(row0.Children()) != 3 {
		t.Fatalf("row0 children=%d want 3", len(row0.Children()))
	}
	labelCol := row0.Children()[0]
	spacer0 := row0.Children()[1]
	ctrlCol := row0.Children()[2]
	if !formNear(labelCol.BoundsInRoot().W(), 600*6.0/24.0, 1) {
		t.Fatalf("labelCol span6 w=%v want 150", labelCol.BoundsInRoot().W())
	}
	if !formNear(spacer0.BoundsInRoot().W(), 600*2.0/24.0, 1) {
		t.Fatalf("wrapper offset2 w=%v want 50", spacer0.BoundsInRoot().W())
	}
	if !formNear(ctrlCol.BoundsInRoot().W(), 600*12.0/24.0, 1) {
		t.Fatalf("ctrlCol span12 w=%v want 300", ctrlCol.BoundsInRoot().W())
	}
	// 第二项：label offset + label + wrapper offset + control。
	row1 := items[1].Children()[0]
	if len(row1.Children()) != 4 {
		t.Fatalf("row1 children=%d want 4(offset+label+offset+control)", len(row1.Children()))
	}
	if !formNear(row1.Children()[1].BoundsInRoot().W(), 600*4.0/24.0, 1) {
		t.Fatalf("item labelCol span4 w=%v want 100", row1.Children()[1].BoundsInRoot().W())
	}
	if !formNear(row1.Children()[3].BoundsInRoot().W(), 600*10.0/24.0, 1) {
		t.Fatalf("item wrapperCol span10 w=%v want 250", row1.Children()[3].BoundsInRoot().W())
	}
	_ = labelCol
	_ = ctrlCol
}

func TestFormVerticalAndNarrowLayout(t *testing.T) {
	// vertical：标签在上、控件在下；标签高度 auto(22)+padding 8；无可见冒号。
	f := NewForm()
	f.Layout = FormVertical
	f.Items = []FormItem{{Name: "a", Label: "Name", Child: NewInput("")}}
	c, _ := newFormContainer(t, f, 400, 300)
	item := formFind(c, "form-item")
	if item == nil {
		t.Fatal("no form-item")
	}
	row := item.Children()[0]
	if len(row.Children()) != 2 {
		t.Fatalf("vertical row children=%d", len(row.Children()))
	}
	label, ctrl := row.Children()[0], row.Children()[1]
	if label.BoundsInRoot().Max.Y > ctrl.BoundsInRoot().Min.Y+0.5 {
		t.Fatalf("vertical 标签应在控件上方: label=%v ctrl=%v", label.BoundsInRoot(), ctrl.BoundsInRoot())
	}
	if !formNear(ctrl.BoundsInRoot().W(), 400, 1) {
		t.Fatalf("vertical 控件宽应 100%%: %v", ctrl.BoundsInRoot().W())
	}
	if label.BoundsInRoot().H() < 28 || label.BoundsInRoot().H() > 40 {
		t.Fatalf("vertical label 高=%v 期望约 30", label.BoundsInRoot().H())
	}
	// narrow（≤575）：horizontal 自动纵向堆叠。
	f2 := NewForm()
	f2.LabelCol = FormCol{Span: 6}
	f2.WrapperCol = FormCol{Span: 18}
	f2.Items = []FormItem{{Name: "a", Label: "Name", Child: NewInput("")}}
	c2, _ := newFormContainer(t, f2, 500, 300)
	item2 := formFind(c2, "form-item")
	row2 := item2.Children()[0]
	label2, ctrl2 := row2.Children()[0], row2.Children()[1]
	if !formNear(label2.BoundsInRoot().W(), 500, 1) || !formNear(ctrl2.BoundsInRoot().W(), 500, 1) {
		t.Fatalf("narrow 应整行堆叠: label=%v ctrl=%v", label2.BoundsInRoot(), ctrl2.BoundsInRoot())
	}
	if ctrl2.BoundsInRoot().Min.Y < label2.BoundsInRoot().Max.Y-1 {
		t.Fatalf("narrow 控件应在标签下方: label=%v ctrl=%v", label2.BoundsInRoot(), ctrl2.BoundsInRoot())
	}
}

func TestFormHelpExtraLayoutAndHidden(t *testing.T) {
	f := NewForm()
	f.Items = []FormItem{
		{Name: "a", Label: "A", Child: NewInput("")},
		{Name: "b", Label: "B", Help: "提示文字", Child: NewInput("")},
		{Name: "c", Label: "C", Extra: "额外文字", Child: NewInput("")},
		{Name: "h", Label: "H", Hidden: true, Child: NewInput("")},
	}
	c, _ := newFormContainer(t, f, 600, 500)
	items := formAll(c, "form-item")
	if len(items) != 3 {
		t.Fatalf("hidden 不应渲染，items=%d", len(items))
	}
	y0 := items[0].BoundsInRoot().Min.Y
	y1 := items[1].BoundsInRoot().Min.Y
	if !formNear(y1-y0, 56, 1.5) { // item0 高 32 + 间距 24
		t.Fatalf("item0→item1 步进=%v 期望 56", y1-y0)
	}
	if formFind(c, "form-help") == nil {
		t.Fatal("help 文本缺失")
	}
	if formFind(c, "form-extra") == nil {
		t.Fatal("extra 文本缺失")
	}
	// help 行高 24：item1 高 = 32+24；无底部 margin，下一项紧跟。
	h1 := items[1].BoundsInRoot().H()
	if !formNear(h1, 56, 1.5) {
		t.Fatalf("help item 高=%v 期望 56", h1)
	}
	y2 := items[2].BoundsInRoot().Min.Y
	if !formNear(y2-(items[1].BoundsInRoot().Min.Y+h1), 0, 1.5) {
		t.Fatalf("help 后项应紧贴（margin 折叠）: gap=%v", y2-(items[1].BoundsInRoot().Min.Y+h1))
	}
	// hidden 字段仍注册：初始值/校验生效。
	if f.GetFieldValue("h") != nil {
		t.Fatalf("hidden 字段应注册: %v", f.GetFieldsValue())
	}
}

func TestFormLabelMarksAndAlign(t *testing.T) {
	f := NewForm()
	f.LabelCol = FormCol{Span: 8}
	f.LabelAlign = FormLabelStart
	f.Items = []FormItem{
		{Name: "r", Label: "Req", Required: boolPtr(true), Child: NewInput("")},
		{Name: "o", Label: "Opt", Child: NewInput("")},
	}
	c, _ := newFormContainer(t, f, 480, 300)
	// start 对齐：label 文本靠左（star 后紧跟文本）；end 对齐标签右靠。
	req := formAll(c, "form-item")[0]
	labelRow := req.Children()[0].Children()[0].Children()[0]
	if labelRow.BoundsInRoot().Min.X > 10 {
		t.Fatalf("labelAlign start 应靠左: %v", labelRow.BoundsInRoot().Min.X)
	}
	// requiredMark optional：必填不显示星，非必填显示（可选）。
	f.RequiredMark = FormRequiredMarkOptional
	c2, _ := newFormContainer(t, f, 480, 300)
	if n := formFindText(c2, "*"); n != nil {
		t.Fatal("optional 模式必填不应显示星")
	}
	if n := formFindText(c2, "（可选）"); n == nil {
		t.Fatal("optional 模式非必填应显示（可选）")
	}
	// requiredMark false：星隐藏。
	f.RequiredMark = FormRequiredMarkHidden
	c3, _ := newFormContainer(t, f, 480, 300)
	if n := formFindText(c3, "*"); n != nil {
		t.Fatal("hidden 模式不应显示星")
	}
	// 函数式 requiredMark。
	f.RequiredMarkFunc = func(label string, required bool) ui.Widget {
		return &Label{Text: "[" + label + "]"}
	}
	c4, _ := newFormContainer(t, f, 480, 300)
	if n := formFindText(c4, "[Req]"); n == nil {
		t.Fatal("requiredMark 函数未生效")
	}
}

func TestFormInlineAndFillWidth(t *testing.T) {
	f := NewForm()
	in := NewInput("")
	f.Items = []FormItem{{Name: "a", Label: "A", Child: in}, {Name: "b", Label: "B", Child: NewInput("")}}
	c, _ := newFormContainer(t, f, 700, 200)
	// 填充宽：Input 默认 200 → control 列宽（≈700 - label宽）。
	items := formAll(c, "form-item")
	if len(items) != 2 {
		t.Fatalf("items=%d", len(items))
	}
	// 第一项 control col 宽 = 700 - label自然宽；Input 宽应跟随。
	ctrl := items[0].Children()[0].Children()[1]
	if in.Width <= 200 || !formNear(in.Width, ctrl.BoundsInRoot().W(), 2) {
		t.Fatalf("fill width: input=%v ctrl=%v", in.Width, ctrl.BoundsInRoot().W())
	}
	// inline：一行排列、无整行宽。
	f2 := NewForm()
	f2.Layout = FormInline
	f2.Items = []FormItem{{Name: "a", Label: "A", Child: NewInput("")}, {Name: "b", Label: "B", Child: NewInput("")}}
	c2, _ := newFormContainer(t, f2, 700, 200)
	it2 := formAll(c2, "form-item")
	if len(it2) != 2 {
		t.Fatalf("inline items=%d", len(it2))
	}
	if it2[1].BoundsInRoot().Min.X <= it2[0].BoundsInRoot().Max.X {
		t.Fatalf("inline 应同行: %v / %v", it2[0].BoundsInRoot(), it2[1].BoundsInRoot())
	}
}

func TestFormScrollToFieldAndFocus(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(400, 200)
	f := NewForm()
	f.ScrollToFirstError = true
	f.ScrollToFirstErrorFocus = true
	f.Items = []FormItem{{Name: "a", Label: "A", Rules: []FormRule{{Required: true, Message: "请输入A"}}, Child: NewInput("")}}
	// 表单放在 Scroll 中，前面垫高让字段超出视口。
	sc := &Scroll{Axis: scene.Vertical, Width: 400, Height: 200}
	sc.Child = Column{Children: []ui.Widget{Spacer{Width: 10, Height: 300}, f}}
	c.MountWidget(sc)
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	sc.ScrollTo(0)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	f.Submit()
	if sc.Offset <= 0 {
		t.Fatalf("scrollToFirstError 未滚动: offset=%v", sc.Offset)
	}
	// focus 选项：焦点落到 Input。
	in := f.Items[0].Child.(*Input)
	if in.focus == nil || !in.focus.Focused() {
		t.Fatalf("scrollToFirstError focus 未聚焦输入框")
	}
	// ScrollToField 显式调用。
	sc.ScrollTo(0)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	f.ScrollToField("a", false)
	if sc.Offset <= 0 {
		t.Fatalf("ScrollToField 未滚动: offset=%v", sc.Offset)
	}
}

func TestFormProviderAndContextHooks(t *testing.T) {
	var changes []string
	var finished string
	prov := &FormProvider{
		OnFormChange: func(name string, info FormProviderChangeInfo) {
			changes = append(changes, name)
			if info.Forms[name] == nil || len(info.ChangedFields) == 0 {
				t.Errorf("provider change info 缺字段/表单: %+v", info)
			}
		},
		OnFormFinish: func(name string, info FormProviderFinishInfo) {
			finished = name
			if info.Values["x"] != "ok" {
				t.Errorf("provider finish values=%v", info.Values)
			}
		},
	}
	f1 := NewForm()
	f1.Name = "form1"
	in := NewInput("")
	f1.Items = []FormItem{{Name: "x", Label: "X", Child: in}}
	prov.Children = []ui.Widget{f1}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(400, 200)
	c.MountWidget(prov)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	// 上下文 hook：在 Form.Item 内可读 Form/状态（布局项子控件探针）。
	var gotForm *Form
	var gotStatus FormItemStatus
	probe := &formCtxProbe{onBuild: func(ctx *ui.BuildContext) {
		gotForm = FormFromContext(ctx)
		gotStatus = FormItemStatusOf(ctx)
	}}
	f1.Items = []FormItem{
		{Name: "x", Label: "X", Child: in},
		{Name: "", ValidateStatus: FormValidateError, Child: probe},
	}
	f1.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if gotForm != f1 {
		t.Fatal("FormFromContext 未取到当前表单")
	}
	if gotStatus.Status != FormValidateError {
		t.Fatalf("ItemStatus=%+v", gotStatus)
	}
	in.Editor().SetValue(input.EditingValue{Text: "ok"})
	if len(changes) == 0 || changes[0] != "form1" {
		t.Fatalf("OnFormChange 未触发: %v", changes)
	}
	f1.Submit()
	if finished != "form1" {
		t.Fatal("OnFormFinish 未触发")
	}
}

type formCtxProbe struct {
	onBuild func(ctx *ui.BuildContext)
}

func (p *formCtxProbe) Build(ctx *ui.BuildContext) *scene.Node {
	if p.onBuild != nil {
		p.onBuild(ctx)
	}
	return (&Input{}).Build(ctx)
}

func TestFormTimingAndDependencies(t *testing.T) {
	// validateTrigger=onBlur：change 不校验，blur 校验。
	f := NewForm()
	f.ValidateTrigger = []string{"onBlur"}
	in := NewInput("")
	f.Items = []FormItem{{Name: "a", Label: "A", Rules: []FormRule{{Required: true, Message: "必填"}}, Child: in}}
	f.Build(formTestCtx())
	in.Editor().SetValue(input.EditingValue{Text: ""})
	if len(f.GetFieldError("a")) != 0 {
		t.Fatal("onBlur 触发时 change 不应校验")
	}
	if in.focus == nil {
		t.Fatal("Input focus 节点缺失")
	}
	in.focus.OnBlur()
	if len(f.GetFieldError("a")) == 0 {
		t.Fatal("blur 应触发校验")
	}

	// dependencies：依赖字段变化触发本字段校验。
	f2 := NewForm()
	a := NewInput("")
	b := NewInput("")
	f2.Items = []FormItem{
		{Name: "a", Label: "A", Child: a},
		{Name: "b", Label: "B", Dependencies: []string{"a"}, Rules: []FormRule{{
			Validator: func(rule FormRule, value any) string {
				if f2.GetFieldValue("a") != value {
					return "B必须等于A"
				}
				return ""
			},
		}}, Child: b},
	}
	f2.InitialValues = map[string]any{"a": "1", "b": "2"}
	f2.Build(formTestCtx())
	if len(f2.GetFieldError("b")) != 0 {
		t.Fatalf("初始不校验: %v", f2.GetFieldError("b"))
	}
	a.Editor().SetValue(input.EditingValue{Text: "3"})
	if got := f2.GetFieldError("b"); len(got) == 0 || got[0] != "B必须等于A" {
		t.Fatalf("dependencies 未触发重校验: %v", got)
	}

	// Trigger=onBlur：值在失焦时才收集。
	f3 := NewForm()
	tr := NewInput("")
	f3.Items = []FormItem{{Name: "q", Label: "Q", Trigger: "onBlur", Child: tr}}
	f3.Build(formTestCtx())
	tr.Editor().SetValue(input.EditingValue{Text: "abc"})
	if f3.GetFieldValue("q") != nil {
		t.Fatalf("Trigger=onBlur 不应在 change 收集: %v", f3.GetFieldValue("q"))
	}
	tr.focus.OnBlur()
	if f3.GetFieldValue("q") != "abc" {
		t.Fatalf("blur 后应收集: %v", f3.GetFieldValue("q"))
	}

	// ValidateDebounce：延迟窗口内不更新错误，到点后校验。
	f4 := NewForm()
	f4.InitialValues = map[string]any{"d": "a"}
	db := NewInput("")
	f4.Items = []FormItem{{Name: "d", Label: "D", ValidateDebounce: 40, Rules: []FormRule{{Required: true, Message: "必填"}}, Child: db}}
	f4.Build(formTestCtx())
	db.Editor().SetValue(input.EditingValue{Text: ""})
	if len(f4.GetFieldError("d")) != 0 {
		t.Fatal("防抖窗口内不应立即校验")
	}
	if !f4.IsFieldValidating("d") {
		t.Fatal("防抖中 validating 应为 true")
	}
	time.Sleep(90 * time.Millisecond)
	if len(f4.GetFieldError("d")) == 0 {
		t.Fatal("防抖到期应校验")
	}
}

func TestFormClearOnDestroy(t *testing.T) {
	f := NewForm()
	f.ClearOnDestroy = true
	f.InitialValues = map[string]any{"x": "v"}
	f.Items = []FormItem{{Name: "x", Label: "X", Child: NewInput("")}}
	host := &formHost{f: f, w: 400}
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(400, 200)
	wrap := &formReplaceHost{first: host, second: &boxProbe{w: 10, h: 10}}
	c.MountWidget(wrap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if f.GetFieldValue("x") != "v" {
		t.Fatalf("init=%v", f.GetFieldValue("x"))
	}
	wrap.secondActive = true
	wrap.MarkDirty()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if f.GetFieldValue("x") != nil {
		t.Fatalf("ClearOnDestroy 未清理值: %v", f.GetFieldsValue())
	}
}

type formReplaceHost struct {
	ui.Base
	first        *formHost
	second       ui.Widget
	secondActive bool
}

func (w *formReplaceHost) Build(ctx *ui.BuildContext) *scene.Node {
	if w.secondActive {
		return ctx.Build(w.second)
	}
	return ctx.Build(w.first)
}

func TestFormRuleTypeNumberAndLen(t *testing.T) {
	f := NewForm()
	f.Rules("n", FormRule{Type: "number", Min: 1, Max: 5})
	f.Rules("i", FormRule{Type: "integer"})
	f.Rules("s", FormRule{Len: 3})
	f.Rules("a", FormRule{Type: "array", Max: 2})
	f.SetFieldsValue(map[string]any{"n": 3.5, "i": 3.0, "s": "abc", "a": []any{1}})
	if _, errs := f.ValidateFields(); len(errs) != 0 {
		t.Fatalf("合法数值/长度应通过: %v", errs)
	}
	f.SetFieldsValue(map[string]any{"n": 6, "i": 3.5, "s": "abcd", "a": []any{1, 2, 3}})
	_, errs := f.ValidateFields()
	by := map[string]string{}
	for _, e := range errs {
		by[e.Name] = e.Errors[0]
	}
	if by["n"] != "n须在1-5之间" || by["i"] != "i不是一个有效的integer" || by["s"] != "s须为3个字符" || by["a"] != "最多2个a" {
		t.Fatalf("数值/长度错误=%v", by)
	}
}

var _ = float32(0)
var _ = geom.Pt
var _ = time.Second
