package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func methodsDemos() []demoDef {
	showIcon := true
	return []demoDef{
		{
			title: "custom-feedback-icons · 自定义反馈图标",
			note:  "Form.FeedbackIcons 与表单项 FeedbackIcons 覆盖状态图标（error 用 close-square-fill / alert-fill），Mentions 反馈成功态 + allowClear",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, cfForm, cfStat)
			},
		},
		{
			title: "customized-form-controls · 自定义表单控件",
			note:  "自定义 priceInput 实现 FormFieldControl：number+currency 组合值经 Validator 校验大于 0，提交输出嵌套 JSON",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, priceForm, priceStat)
			},
		},
		{
			title: "dynamic-rule · 动态规则",
			note:  "Checkbox 控制 Nickname 的 Dynamic 规则；勾选后即时 ValidateFields(\"nickname\")，Check 输出校验结果",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, drForm, drStat)
			},
		},
		{
			title: "form-dependencies · 表单联动",
			note:  "Confirm Password Dependencies=[password] 校验一致；NoStyle 预览仅在 password2 变化时刷新",
			build: func(w float32) ui.Widget {
				return formCol(w, 600,
					&widgets.Alert{Type: widgets.AlertInfo, ShowIcon: &showIcon,
						Message: "Try modify `Password2` and then modify `Password`"},
					fdForm)
			},
		},
		{
			title: "useWatch · 字段监听",
			note:  "OnValuesChange 仅监听 name：Name 变化实时刷新 Name Value / Custom Value 两行输出，Age 变化不触发",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, uwForm, uwView)
			},
		},
		{
			title: "global-state · 全局状态",
			note:  "受控 Fields：OnFieldsChange 回写字段表（touched/validating/errors/value/name 数组）并刷新下方 JSON 列表",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, gsForm, gsView)
			},
		},
		{
			title: "nest-messages · 嵌套值",
			note:  "user.name/user.email/user.age 嵌套字段 + ValidateMessages 模板（${label}/${min}/${max}），提交输出嵌套 JSON",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, nmForm, nmStat)
			},
		},
		{
			title: "getValueProps-normalize · 值转换",
			note:  "GetValueProps 把毫秒时间戳转为 time.Time 交给 DatePicker，Normalize 回写毫秒字符串，提交输出 Success JSON",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, gvpForm, gvpStat)
			},
		},
		{
			title: "form-item-path · 字段路径",
			note:  "user.name.firstName / user.name.lastName / user.age 路径名，提交输出嵌套 JSON",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, fipForm, fipStat)
			},
		},
	}
}

// ── custom-feedback-icons ──────────────────────────────────────────────

var (
	cfForm = widgets.NewForm()
	cfIn1  = formInput("", "cf-input1", 0)
	cfIn2  = formInput("", "cf-input2", 0)
	cfMent = &widgets.Mentions{Options: []string{"mention1", "mention2"}, AllowClear: true, Width: 300, Placeholder: ""}
	cfBtn  = &widgets.Button{Text: "Submit", HitLabel: "cf-submit"}
	cfStat = doc.NewStatusLabel("cf-status", "")
)

func init() {
	cfForm.Name = "custom-feedback-icons"
	cfForm.FeedbackIcons = func(status widgets.FormValidateStatus, errors, warnings []string) string {
		if status == widgets.FormValidateError {
			return "close-square-fill"
		}
		return ""
	}
	rules := []widgets.FormRule{{Required: true, Type: "email"}, {Min: 10}}
	cfForm.Items = []widgets.FormItem{
		{Name: "custom-feedback-test-item", Label: "Test", Rules: rules, HasFeedback: true, Child: cfIn1},
		{Name: "custom-feedback-test-item2", Label: "Test", Rules: rules, HasFeedback: true,
			FeedbackIcons: func(status widgets.FormValidateStatus, errors, warnings []string) string {
				if status == widgets.FormValidateError {
					return "alert-fill"
				}
				return ""
			}, Child: cfIn2},
		{Name: "custom-feedback-test-item3", Label: "Test", HasFeedback: true,
			ValidateStatus: widgets.FormValidateSuccess, InitialValue: "@mention1", Child: cfMent},
		{Child: cfBtn},
	}
	cfBtn.OnClick = func() { cfForm.Submit() }
	cfForm.OnFinish = func(values map[string]any) { cfStat.SetText("Data Saved!") }
}

// ── customized-form-controls ───────────────────────────────────────────

type priceInput struct {
	num  *widgets.Input
	cur  *widgets.Select
	hook func()
}

func newPriceInput() *priceInput {
	p := &priceInput{
		num: &widgets.Input{Width: 100, HitLabel: "price-number"},
		cur: &widgets.Select{Items: []widgets.SelectOption{{Label: "RMB", Value: "rmb"}, {Label: "Dollar", Value: "dollar"}}, Width: 90, Selected: 0, Placeholder: ""},
	}
	p.num.OnChanged = func(string) {
		if p.hook != nil {
			p.hook()
		}
	}
	p.cur.OnChange = func(int) {
		if p.hook != nil {
			p.hook()
		}
	}
	return p
}

func (p *priceInput) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(hbox(8, p.num, p.cur))
}

func (p *priceInput) FormFieldValue() any {
	n := 0.0
	if s := strings.TrimSpace(p.num.Value); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			n = f
		}
	}
	cur := "rmb"
	if p.cur.Selected >= 0 && p.cur.Selected < len(p.cur.Items) {
		cur = p.cur.OptionValue(p.cur.Selected)
	}
	return map[string]any{"number": n, "currency": cur}
}

func (p *priceInput) SetFormFieldValue(v any) {
	m, _ := v.(map[string]any)
	if m == nil {
		if ms, ok := v.(map[string]string); ok {
			m = map[string]any{}
			for k, x := range ms {
				m[k] = x
			}
		}
	}
	if m != nil {
		if nv, ok := m["number"]; ok && nv != nil {
			switch x := nv.(type) {
			case float64:
				p.num.Value = strconv.FormatFloat(x, 'f', -1, 64)
			case float32:
				p.num.Value = strconv.FormatFloat(float64(x), 'f', -1, 32)
			case int:
				p.num.Value = strconv.Itoa(x)
			case string:
				p.num.Value = x
			}
		}
		if cv, ok := m["currency"]; ok {
			p.cur.Selected = 0
			if fmt.Sprint(cv) == "dollar" {
				p.cur.Selected = 1
			}
		}
	}
	p.num.MarkDirty()
	p.cur.MarkDirty()
}

func (p *priceInput) SetFormFieldChangeHook(fn func()) { p.hook = fn }

var (
	priceForm  = widgets.NewForm()
	priceIn    = newPriceInput()
	priceBtn   = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "price-submit"}
	priceStat  = doc.NewStatusLabel("price-status", "")
	priceVal   = 0.0
)

func init() {
	_ = priceVal
	priceForm.Name = "customized_form_controls"
	priceForm.Layout = widgets.FormInline
	priceForm.Items = []widgets.FormItem{
		{Name: "price", Label: "Price", InitialValue: map[string]any{"number": 0, "currency": "rmb"},
			Rules: []widgets.FormRule{{Validator: func(rule widgets.FormRule, value any) string {
				m, _ := value.(map[string]any)
				if m != nil {
					if f, ok := m["number"].(float64); ok && f > 0 {
						return ""
					}
				}
				return "Price must be greater than zero!"
			}}}, Child: priceIn},
		{Child: priceBtn},
	}
	priceBtn.OnClick = func() { priceForm.Submit() }
	priceForm.OnFinish = func(values map[string]any) {
		statusJSON(priceStat, "Received values from form:", values)
	}
	priceForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		priceStat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── dynamic-rule ───────────────────────────────────────────────────────

var (
	drForm        = widgets.NewForm()
	drUser        = formInput("Please input your name", "dr-username", 0)
	drNick        = formInput("Please input your nickname", "dr-nickname", 0)
	drCheck       = &widgets.Checkbox{Label: "Nickname is required", HitLabel: "dr-check"}
	drBtn         = &widgets.Button{Text: "Check", Type: widgets.TypePrimary, HitLabel: "dr-check-btn"}
	drStat        = doc.NewStatusLabel("dr-status", "")
	drNickNeedReq = false
)

func init() {
	drForm.Name = "dynamic_rule"
	drForm.LabelCol = widgets.FormCol{Span: 4}
	drForm.WrapperCol = widgets.FormCol{Span: 8}
	drForm.Items = []widgets.FormItem{
		{Name: "username", Label: "Name", Rules: []widgets.FormRule{{Required: true, Message: "Please input your name"}}, Child: drUser},
		{Name: "nickname", Label: "Nickname", Rules: []widgets.FormRule{{
			Message: "Please input your nickname",
			Dynamic: func(form *widgets.Form) widgets.FormRule {
				return widgets.FormRule{Required: drNickNeedReq, Message: "Please input your nickname"}
			},
		}}, Child: drNick},
		{LabelCol: widgets.FormCol{Span: 4}, WrapperCol: widgets.FormCol{Span: 8, Offset: 4}, Child: drCheck},
		{LabelCol: widgets.FormCol{Span: 4}, WrapperCol: widgets.FormCol{Span: 8, Offset: 4}, Child: drBtn},
	}
	drCheck.OnChange = func(on bool) {
		drNickNeedReq = on
		drForm.ValidateFields("nickname")
		drForm.MarkDirty()
	}
	drBtn.OnClick = func() {
		values, errs := drForm.ValidateFields()
		if len(errs) == 0 {
			drStat.SetText("Success:" + compactJSON(nestedValues(values)))
		} else {
			var parts []string
			for _, e := range errs {
				parts = append(parts, e.Name+": "+strings.Join(e.Errors, ","))
			}
			drStat.SetText("Failed:" + strings.Join(parts, "; "))
		}
	}
}

// ── form-dependencies ──────────────────────────────────────────────────

var (
	fdForm    = widgets.NewForm()
	fdPass    = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "fd-password"}
	fdPass2   = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "fd-password2"}
	fdJSON    = "{}"
	fdPreview = newStateWidget(func() ui.Widget {
		return &preJSON{Text: fdJSON, Label: "fd-json"}
	})
)

func init() {
	fdForm.Name = "dependenciesDemo"
	fdForm.Layout = widgets.FormVertical
	fdForm.Items = []widgets.FormItem{
		{Name: "password", Label: "Password", Rules: []widgets.FormRule{{Required: true}}, Child: fdPass},
		{Name: "password2", Label: "Confirm Password", Dependencies: []string{"password"},
			Rules: []widgets.FormRule{
				{Required: true},
				{Validator: func(rule widgets.FormRule, value any) string {
					if value == nil || fmt.Sprint(value) == "" {
						return ""
					}
					if p := fdForm.GetFieldValue("password"); fmt.Sprint(value) != fmt.Sprint(p) {
						return "The new password that you entered do not match!"
					}
					return ""
				}},
			}, Child: fdPass2},
		{NoStyle: true, Dependencies: []string{"password2"}, Child: fdPreview},
	}
	fdForm.OnValuesChange = func(changed, all map[string]any) {
		if _, ok := changed["password2"]; ok {
			fdJSON = prettyJSON(nestedValues(all))
			fdPreview.Refresh()
		}
	}
}

// ── useWatch ───────────────────────────────────────────────────────────

var (
	uwForm = widgets.NewForm()
	uwName = &widgets.Input{HitLabel: "uw-name"}
	uwAge  = widgets.NewInputNumber(0, 200, 0)
	uwView = newStateWidget(func() ui.Widget {
		return vbox(0,
			&preJSON{Text: useWatchName, Label: "uw-name-line"},
			&preJSON{Text: useWatchCustom, Label: "uw-custom-line"},
		)
	})
	useWatchName   = "Name Value: "
	useWatchCustom = "Custom Value: "
)

func init() {
	uwAge.Width = 160
	uwForm.Layout = widgets.FormVertical
	uwForm.Items = []widgets.FormItem{
		{Name: "name", Label: "Name (Watch to trigger rerender)", Child: uwName},
		{Name: "age", Label: "Age (Not Watch)", Child: uwAge},
	}
	uwForm.OnValuesChange = func(changed, all map[string]any) {
		if v, ok := changed["name"]; ok {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			useWatchName = "Name Value: " + s
			useWatchCustom = "Custom Value: name: " + s
			uwView.Refresh()
		}
	}
}

// ── global-state ───────────────────────────────────────────────────────

var (
	gsForm   = widgets.NewForm()
	gsUser   = &widgets.Input{HitLabel: "gs-username"}
	gsEmail  = &widgets.Input{HitLabel: "gs-email"}
	gsFields = []widgets.FieldData{
		{Name: "username", Value: "Ant Design"},
		{Name: "profile.email", Value: "antd@example.com"},
	}
	gsView = newStateWidget(func() ui.Widget {
		items := make([]map[string]any, 0, len(gsFields))
		for _, fd := range gsFields {
			nm := splitFormKey(fd.Name)
			arr := make([]any, len(nm))
			for i, s := range nm {
				if idx, err := strconv.Atoi(s); err == nil {
					arr[i] = idx
				} else {
					arr[i] = s
				}
			}
			errs := fd.Errors
			if errs == nil {
				errs = []string{}
			}
			items = append(items, map[string]any{
				"name": arr, "value": fd.Value, "touched": fd.Touched,
				"validating": fd.Validating, "errors": errs,
			})
		}
		text := "[]"
		if items != nil {
			text = prettyJSON(items)
		}
		return topPadWidget{top: 24, child: &widthBox{width: 440, child: &preJSON{Text: text, Label: "gs-json"}}}
	})
)

func init() {
	gsForm.Name = "global_state"
	gsForm.Layout = widgets.FormInline
	gsForm.Fields = gsFields
	gsForm.Items = []widgets.FormItem{
		{Name: "username", Label: "Username", Rules: []widgets.FormRule{{Required: true, Message: "Username is required!"}}, Child: gsUser},
		{Name: "profile.email", Label: "Email", Child: gsEmail},
	}
	gsForm.OnFieldsChange = func(changed, all []widgets.FieldData) {
		gsFields = all
		gsForm.Fields = all
		gsView.Refresh()
	}
}

// ── nest-messages ──────────────────────────────────────────────────────

var (
	nmForm = widgets.NewForm()
	nmName = &widgets.Input{HitLabel: "nm-name"}
	nmMail = &widgets.Input{HitLabel: "nm-email"}
	nmAge  = widgets.NewInputNumber(-1e9, 1e9, 0)
	nmWeb  = &widgets.Input{HitLabel: "nm-website"}
	nmIntro = &widgets.Input{Multiline: true, Height: 80, HitLabel: "nm-intro"}
	nmBtn  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "nm-submit"}
	nmStat = doc.NewStatusLabel("nm-status", "")
)

func init() {
	nmAge.Width = 120
	nmForm.Name = "nest-messages"
	nmForm.LabelCol = widgets.FormCol{Span: 8}
	nmForm.WrapperCol = widgets.FormCol{Span: 16}
	nmForm.ValidateMessages = map[string]string{
		"required":      "${label} is required!",
		"types.email":   "${label} is not a valid email!",
		"types.number":  "${label} is not a valid number!",
		"number.range":  "${label} must be between ${min} and ${max}",
	}
	nmForm.Items = []widgets.FormItem{
		{Name: "user.name", Label: "Name", Rules: []widgets.FormRule{{Required: true}}, Child: nmName},
		{Name: "user.email", Label: "Email", Rules: []widgets.FormRule{{Type: "email"}}, Child: nmMail},
		{Name: "user.age", Label: "Age", Rules: []widgets.FormRule{{Type: "number", Min: 0, Max: 99, MinSet: true, MaxSet: true}}, Child: nmAge},
		{Name: "user.website", Label: "Website", Child: nmWeb},
		{Name: "user.introduction", Label: "Introduction", Child: nmIntro},
		{LabelNull: true, Child: nmBtn},
	}
	nmBtn.OnClick = func() { nmForm.Submit() }
	nmForm.OnFinish = func(values map[string]any) { nmStat.SetText(compactJSON(nestedValues(values))) }
	nmForm.OnFinishFailed = func(info widgets.FormErrorInfo) { nmStat.SetText("Failed") }
}

// ── getValueProps-normalize ────────────────────────────────────────────

const dateTimestamp = int64(1704067200000)

var (
	gvpForm  = widgets.NewForm()
	gvpDate  = &widgets.DatePicker{Width: 200}
	gvpBtn   = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "gvp-submit"}
	gvpStat  = doc.NewStatusLabel("gvp-status", "")
)

func init() {
	gvpForm.Name = "getValueProps"
	gvpForm.LabelCol = widgets.FormCol{Span: 8}
	gvpForm.WrapperCol = widgets.FormCol{Span: 16}
	gvpForm.InitialValues = map[string]any{"date": dateTimestamp}
	gvpForm.Items = []widgets.FormItem{
		{Name: "date", Label: "Date", Rules: []widgets.FormRule{{Required: true}},
			GetValueProps: func(value any) any {
				if value == nil || fmt.Sprint(value) == "" {
					return time.Time{}
				}
				var ms int64
				switch x := value.(type) {
				case int64:
					ms = x
				case int:
					ms = int64(x)
				case float64:
					ms = int64(x)
				case string:
					if f, err := strconv.ParseFloat(x, 64); err == nil {
						ms = int64(f)
					}
				}
				if ms == 0 {
					return time.Time{}
				}
				return time.UnixMilli(ms)
			},
			Normalize: func(value, prevValue any, prevValues map[string]any) any {
				t, ok := value.(time.Time)
				if !ok || t.IsZero() {
					return nil
				}
				return strconv.FormatInt(t.UnixMilli(), 10)
			},
			Child: gvpDate},
		{LabelNull: true, Child: gvpBtn},
	}
	gvpBtn.OnClick = func() { gvpForm.Submit() }
	gvpForm.OnFinish = func(values map[string]any) { gvpStat.SetText("Success:" + compactJSON(nestedValues(values))) }
}

// ── form-item-path ─────────────────────────────────────────────────────

var (
	fipForm = widgets.NewForm()
	fipFirst = &widgets.Input{HitLabel: "fip-first"}
	fipLast  = &widgets.Input{HitLabel: "fip-last"}
	fipAge   = &widgets.Input{HitLabel: "fip-age"}
	fipBtn   = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "fip-submit"}
	fipStat  = doc.NewStatusLabel("fip-status", "")
)

func init() {
	fipForm.Name = "form_item_path"
	fipForm.Layout = widgets.FormVertical
	fipForm.Items = []widgets.FormItem{
		{Name: "user.name.firstName", Label: "First Name", Child: fipFirst},
		{Name: "user.name.lastName", Label: "Last Name", Child: fipLast},
		{Name: "user.age", Label: "Age", Child: fipAge},
		{Child: fipBtn},
	}
	fipBtn.OnClick = func() { fipForm.Submit() }
	fipForm.OnFinish = func(values map[string]any) { fipStat.SetText(compactJSON(nestedValues(values))) }
}
