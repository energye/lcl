package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// ── Form 上下文 / Hooks 等价 / Provider / ErrorList ──────────────────

type formCtxKey struct{}
type formItemCtxKey struct{}
type formProviderCtxKey struct{}

type inheritedPair struct {
	key any
	val any
}

// withFormInherited 克隆 BuildContext 并本地包装 Inherited（不污染容器全局）。
func withFormInherited(ctx *ui.BuildContext, pairs ...inheritedPair) *ui.BuildContext {
	if ctx == nil {
		return nil
	}
	c := *ctx
	prev := ctx.Inherited
	c.Inherited = func(k any) any {
		for _, p := range pairs {
			if p.key == k {
				return p.val
			}
		}
		if prev != nil {
			return prev(k)
		}
		return nil
	}
	return &c
}

// FormItemStatus 是表单项校验状态上下文（antd Form.Item.useStatus 的 wg 等价）。
type FormItemStatus struct {
	Status   FormValidateStatus
	Errors   []string
	Warnings []string
}

// FormFromContext 返回当前构建上下文所属 Form（antd useFormInstance 等价）。
func FormFromContext(ctx *ui.BuildContext) *Form {
	if ctx == nil || ctx.Inherited == nil {
		return nil
	}
	f, _ := ctx.Inherited(formCtxKey{}).(*Form)
	return f
}

// FormItemStatusOf 返回当前 Form.Item 校验状态（antd Form.Item.useStatus 等价）。
func FormItemStatusOf(ctx *ui.BuildContext) FormItemStatus {
	if ctx == nil || ctx.Inherited == nil {
		return FormItemStatus{}
	}
	st, _ := ctx.Inherited(formItemCtxKey{}).(FormItemStatus)
	return FormItemStatus{Status: st.Status, Errors: cloneAnySlice(st.Errors), Warnings: cloneAnySlice(st.Warnings)}
}

// FormWatch 是 antd Form.useWatch 的 wg 等价：读取上下文 Form 的字段值。
// preserve=true 时也返回尚未注册但 store 中存在的值。
func FormWatch(ctx *ui.BuildContext, name string, preserve ...bool) any {
	f := FormFromContext(ctx)
	if f == nil {
		return nil
	}
	p := len(preserve) > 0 && preserve[0]
	key := canonFormName(name)
	if !p {
		if f.fields[key] == nil {
			return nil
		}
	}
	return f.store[key]
}

// FormWatchOn 读取指定 Form 实例的字段值（antd useWatch({form,preserve})）。
func FormWatchOn(f *Form, name string, preserve bool) any {
	if f == nil {
		return nil
	}
	f.ensureInit()
	key := canonFormName(name)
	if !preserve && f.fields[key] == nil {
		return nil
	}
	return f.store[key]
}

// ── Form.Provider（antd Form.Provider）─────────────────────────────

// FormProviderChangeInfo 是 onFormChange 载荷。
type FormProviderChangeInfo struct {
	ChangedFields []FieldData
	Forms         map[string]*Form
}

// FormProviderFinishInfo 是 onFormFinish 载荷。
type FormProviderFinishInfo struct {
	Values map[string]any
	Forms  map[string]*Form
}

// FormProvider 提供多表单联动（antd Form.Provider）。
//
// wg 无 DOM fragment：单个 Child 透明返回；多个 Children 以纵向 Flex 排列
//（仅布局壳，不绘制额外装饰）。
type FormProvider struct {
	Children     []ui.Widget
	OnFormChange func(formName string, info FormProviderChangeInfo)
	OnFormFinish func(formName string, info FormProviderFinishInfo)

	state *formProviderState
}

type formProviderState struct {
	owner *FormProvider
	forms map[string]*Form
}

func (p *FormProvider) ensureState() *formProviderState {
	if p.state == nil {
		p.state = &formProviderState{owner: p, forms: map[string]*Form{}}
	}
	p.state.owner = p
	if p.state.forms == nil {
		p.state.forms = map[string]*Form{}
	}
	return p.state
}

func (s *formProviderState) snapshot() map[string]*Form {
	out := make(map[string]*Form, len(s.forms))
	for k, v := range s.forms {
		out[k] = v
	}
	return out
}

func (s *formProviderState) register(f *Form) {
	if s == nil || f == nil {
		return
	}
	if s.forms == nil {
		s.forms = map[string]*Form{}
	}
	s.forms[f.Name] = f
}

func (s *formProviderState) unregister(name string, f *Form) {
	if s == nil {
		return
	}
	if cur := s.forms[name]; cur == f {
		delete(s.forms, name)
	}
}

func (s *formProviderState) formChange(name string, changed []FieldData) {
	if s == nil || s.owner == nil || s.owner.OnFormChange == nil {
		return
	}
	s.owner.OnFormChange(name, FormProviderChangeInfo{ChangedFields: changed, Forms: s.snapshot()})
}

func (s *formProviderState) formFinish(name string, values map[string]any) {
	if s == nil || s.owner == nil || s.owner.OnFormFinish == nil {
		return
	}
	s.owner.OnFormFinish(name, FormProviderFinishInfo{Values: values, Forms: s.snapshot()})
}

// NewFormProvider 创建多表单联动容器。
func NewFormProvider(children ...ui.Widget) *FormProvider {
	return &FormProvider{Children: children}
}

// Build 实现 ui.Widget。
func (p *FormProvider) Build(ctx *ui.BuildContext) *scene.Node {
	st := p.ensureState()
	cctx := withFormInherited(ctx, inheritedPair{key: formProviderCtxKey{}, val: st})
	if len(p.Children) == 1 {
		if n := cctx.Build(p.Children[0]); n != nil {
			return n
		}
		return scene.Empty()
	}
	col := scene.Flex(scene.Vertical, 0)
	col.SetFillWidth(true)
	for _, ch := range p.Children {
		if ch == nil {
			continue
		}
		if n := cctx.Build(ch); n != nil {
			col.Add(n)
		}
	}
	return col
}

// ── Form.ErrorList（antd Form.ErrorList）───────────────────────────

// FormErrorList 展示列表级错误/警告（配合 Form.List rules 使用）。
type FormErrorList struct {
	Errors   []string
	Warnings []string
	// HitLabel 自定义锚（空 = form-list-error）。
	HitLabel string
}

// Build 实现 ui.Widget。
func (e FormErrorList) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	label := e.HitLabel
	if label == "" {
		label = "form-list-error"
	}
	col := scene.Flex(scene.Vertical, 0)
	col.SetHit(scene.HitSpec{Label: label})
	add := func(msgs []string, color geom.Color, hit string) {
		for _, msg := range msgs {
			if msg == "" {
				continue
			}
			layout := text.LayoutText(msg, ui.FontOf(th, th.Font.SizeBase), text.Options{LineHeight: 22.0 / 14.0})
			t := scene.Text(scene.TextSpec{Src: msg, Layout: layout, Color: color})
			t.SetHit(scene.HitSpec{Label: hit})
			col.Add(t)
		}
	}
	add(e.Errors, th.Color.Danger, label)
	add(e.Warnings, th.Color.Warning, "form-list-warning")
	return col
}
