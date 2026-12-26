package widgets

import (
	"math"
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Form 渲染 / 布局 / 字段绑定准备 ────────────────────────────────

// formSubMeta 收集本项子树内 noStyle Form.Item 的校验错误（antd
// onSubItemMetaChange：noStyle 子项不渲染自己的帮助行，错误上交给父项显示）。
type formSubMeta struct {
	errors   []string
	warnings []string
}

// formItemEnv 是项构建环境。
type formItemEnv struct {
	status        FormValidateStatus
	errors        []string
	warnings      []string
	hasFeedback   bool
	feedbackIcon  string
	feedbackColor geom.Color
	feedbackSpin  bool
	adapter       *formAdapter
	field         *formField
}

// formLayoutFill 记录无字段（布局型）表单项的填充控件：antd Form.Item 内
// 控件默认宽度跟随 control 列（无 name 的静态/校验示例同样生效）。
type formLayoutFill struct {
	ad  *formAdapter
	col *scene.Node
}

func formSizeHeight(s ui.Size) float32 {
	switch s {
	case ui.SizeSmall:
		return 24
	case ui.SizeLarge:
		return 40
	}
	return 32
}

func fStyle(f *Form) *FormStyle {
	if f == nil {
		return nil
	}
	return f.Style
}

func (f *Form) effSize() ui.Size {
	if f != nil && f.Size != nil {
		return *f.Size
	}
	return ui.SizeMedium
}

func formColIsZero(c FormCol) bool {
	return c.Span == 0 && c.Offset == 0 && c.Flex == "" && c.Xs == nil && c.Sm == nil && c.Md == nil &&
		c.Lg == nil && c.Xl == nil && c.Xxl == nil && c.Xxxl == nil
}

// parseFormFlex 解析 antd flex 简写（"110px" / "1" / "auto"）。
func parseFormFlex(s string) (style scene.FlexItemStyle, fixedW float32, ok bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return style, 0, false
	}
	if strings.HasSuffix(s, "px") {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 32); err == nil && v > 0 {
			return scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPx, BasisValue: float32(v)}, float32(v), true
		}
		return style, 0, false
	}
	switch s {
	case "auto":
		return scene.FlexItemStyle{Grow: 0, Shrink: 1, Basis: scene.FlexBasisAuto}, 0, true
	case "none":
		return scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisAuto}, 0, true
	}
	if v, err := strconv.ParseFloat(s, 32); err == nil {
		return scene.FlexItemStyle{Grow: float32(v), Shrink: float32(v), Basis: scene.FlexBasisPx, BasisValue: 0}, 0, true
	}
	return style, 0, false
}

func formColHasXs(c FormCol) bool {
	return c.Xs != nil && (c.Xs.Span > 0 || c.Xs.Offset > 0)
}

// Build 实现 ui.Widget。
func (f *Form) Build(ctx *ui.BuildContext) *scene.Node {
	f.ensureInit()
	f.initState()
	ctx.BindState(f)
	f.lastFocus = ctx.Focus
	f.setPostUI(ctx.PostUI)
	f.Base.SetOnDetach(f.onDetached)

	// Provider 上下文
	f.provider = nil
	if ctx.Inherited != nil {
		if ps, ok := ctx.Inherited(formProviderCtxKey{}).(*formProviderState); ok && ps != nil {
			f.provider = ps
			if f.Name != "" {
				ps.register(f)
			}
		}
	}
	// 受控 fields 叠加
	if f.Fields != nil {
		f.applyControlledFields(f.Fields)
	}

	th := ctx.ThemeOr()
	vp := ctx.ViewportSize()
	vw := vp.W
	if vw <= 0 {
		vw = 1024
	}

	// 本轮 Build 见到的字段（用于 preserve 剪枝）
	seen := map[string]bool{}
	f.buildSeen = map[string]bool{}
	f.layoutFills = f.layoutFills[:0]
	for _, l := range f.lists {
		if l != nil {
			l.buildSeen = false
			l.MarkDirty()
		}
	}
	for _, ff := range f.fields {
		if ff.listOwned {
			ff.listSeen = false
		}
	}

	var root *scene.Node
	inlineForm := f.Layout == FormInline
	if inlineForm {
		root = scene.Wrap(scene.Horizontal, 0, 0)
	} else {
		root = scene.Flex(scene.Vertical, 0)
	}
	root.SetFillWidth(true)
	root.SetHit(scene.HitSpec{Label: "form"})
	if st := f.Style; st != nil {
		var spec scene.BoxSpec
		styled := false
		if st.Fill != (geom.Color{}) {
			spec.Fill = scene.Solid(st.Fill)
			styled = true
		}
		if st.Border != (geom.Color{}) {
			bw := st.BorderWidth
			if bw <= 0 {
				bw = 1
			}
			spec.Border = scene.Stroke(st.Border, bw)
			styled = true
		}
		if st.Radius > 0 {
			spec.Radius = st.Radius
			styled = true
		}
		if st.Shadow != nil {
			spec.Shadow = st.Shadow
			styled = true
		}
		if styled {
			root.SetBox(spec)
		}
		if st.Padding != (geom.Insets{}) {
			root.SetPadding(st.Padding)
		}
		if st.MarginTop > 0 {
			root.SetMargin(geom.InLTRB(0, st.MarginTop, 0, 0))
		}
	}

	for i := range f.Items {
		it := &f.Items[i]
		key := canonFormName(it.Name)
		if it.Hidden {
			// 隐藏字段仍注册/收集/校验，但不产出节点。
			if key != "" {
				seen[key] = true
				f.prepareField(ctx, it, key)
			}
			continue
		}
		if it.Name != "" {
			seen[key] = true
		}
		ff, env := f.prepareItemBuild(ctx, it, key)
		env.field = ff
		if ff != nil {
			ff.hasFeedback = it.HasFeedback
		}
		// 子构建上下文：Form + Item 状态（useFormInstance/useStatus 等价）
		cctx := withFormInherited(ctx,
			inheritedPair{key: formCtxKey{}, val: f},
			inheritedPair{key: formItemCtxKey{}, val: FormItemStatus{Status: env.status, Errors: env.errors, Warnings: env.warnings}},
		)
		node := buildFormItemNode(cctx, f, it, env, vw, th)
		if node == nil {
			continue
		}
		if ff != nil {
			ff.itemNode = node
		}
		root.Add(node)
	}

	// Form.List 本轮未构建的注销
	for name, l := range f.lists {
		if l == nil || !l.buildSeen {
			delete(f.lists, name)
			delete(f.listErrors, name)
		}
	}
	// 未在本轮出现在 Items/List 的字段：preserve 语义剪枝
	for name, ff := range f.fields {
		if seen[name] || f.buildSeen[name] {
			continue
		}
		if ff.listOwned {
			if ff.listSeen {
				continue
			}
			delete(f.fields, name)
			delete(f.store, name)
			for idx, n := range f.order {
				if n == name {
					f.order = append(f.order[:idx], f.order[idx+1:]...)
					break
				}
			}
			continue
		}
		f.stopDebounce(ff)
		if !ff.preserve {
			delete(f.store, name)
		}
		delete(f.fields, name)
		for idx, n := range f.order {
			if n == name {
				f.order = append(f.order[:idx], f.order[idx+1:]...)
				break
			}
		}
	}

	if ctx.AfterLayout != nil {
		ctx.AfterLayout(f, f.afterLayout)
	}
	return root
}

// applyControlledFields 将 Form.Fields 受控字段叠加进 store/meta。
func (f *Form) applyControlledFields(fields []FieldData) {
	for _, fd := range fields {
		key := canonFormName(fd.Name)
		if key == "" {
			continue
		}
		ff := f.ensureField(key)
		if fd.Value != nil {
			f.store[key] = fd.Value
		}
		ff.errors = cloneAnySlice(fd.Errors)
		ff.warnings = cloneAnySlice(fd.Warnings)
		ff.touched = fd.Touched
		ff.validated = fd.Validated
		ff.validating = fd.Validating
	}
	f.syncLegacyMaps()
}

// prepareField 为隐藏字段注册配置（不构建节点）。
func (f *Form) prepareField(ctx *ui.BuildContext, it *FormItem, key string) *formField {
	ff, _ := f.prepareItemBuild(ctx, it, key)
	return ff
}

// prepareItemBuild 绑定字段/适配器/上下文，返回字段记录与布局环境。
func (f *Form) prepareItemBuild(ctx *ui.BuildContext, it *FormItem, key string) (*formField, formItemEnv) {
	env := formItemEnv{}
	var ff *formField
	ad := f.adapterForChild(it.Child)
	if key != "" {
		if f.buildSeen != nil {
			f.buildSeen[key] = true
		}
		ff = f.ensureField(key)
		// 初始值（Form.initialValues 优先）
		if !ff.inited {
			ff.inited = true
			if _, ok := f.store[key]; !ok && it.InitialValue != nil {
				f.store[key] = it.InitialValue
			}
			if _, ok := f.defaults[key]; !ok && it.InitialValue != nil {
				f.defaults[key] = it.InitialValue
			}
		}
		ff.label = it.Label
		ff.rules = append([]FormRule(nil), it.Rules...)
		ff.trigger = it.Trigger
		ff.validateTrigger = cloneAnySlice(it.ValidateTrigger)
		ff.validateFirst = it.ValidateFirst
		ff.validateDebounce = it.ValidateDebounce
		ff.preserve = f.preserveOf(it)
		ff.messageVars = it.MessageVariables
		ff.normalize = it.Normalize
		ff.getValueFromEvt = it.GetValueFromEvent
		ff.getValueProps = it.GetValueProps
		ff.hasFeedback = it.HasFeedback
		ff.feedbackIcons = it.FeedbackIcons
		ff.help = it.Help

		vpName := it.ValuePropName
		if vpName == "" {
			vpName = "value"
		}
		ff.valuePropName = vpName
		bound := false
		if ad != nil && ad.hasValue {
			if ad.isBool {
				bound = vpName == "checked"
			} else {
				bound = vpName == "value"
			}
		}
		if bound && ad != nil {
			if ff.adapterKey != it.Child {
				// 旧控件解绑钩子
				if ff.adapter != nil {
					if ff.adapter.setHook != nil {
						ff.adapter.setHook(nil)
					}
				}
				ff.adapterKey = it.Child
				if ad.setHook != nil {
					name := key
					ad.setHook(func() { f.handleControlChange(name) })
				}
			}
			ff.adapter = ad
			// store → 控件
			f.applyValueToControl(ff, f.store[key])
		} else {
			if ff.adapter != nil && ff.adapter.setHook != nil {
				ff.adapter.setHook(nil)
			}
			ff.adapter = nil
			ff.adapterKey = nil
		}
	}
	// 上下文传播（布局型也生效）
	applyFormContext(ad, f)

	// 推导校验状态
	st := FormValidateStatus(0)
	var errs, warns []string
	if ff != nil {
		errs, warns = ff.errors, ff.warnings
		st = f.deriveStatus(ff, it)
		if it.ValidateStatus != FormValidateNone {
			st = it.ValidateStatus
		}
		env.errors, env.warnings = errs, warns
	} else if it.ValidateStatus != FormValidateNone {
		st = it.ValidateStatus
	}
	env.status = st
	env.hasFeedback = it.HasFeedback
	env.adapter = ad
	icon, color, spin, ok := f.feedbackSpec(ctx.ThemeOr(), it, st, errs, warns)
	if ok {
		env.feedbackIcon, env.feedbackColor, env.feedbackSpin = icon, color, spin
	}
	applyFormStatus(ad, st, it.HasFeedback, icon, color, spin)
	// 上下文/状态应用后标脏子控件：Slot 复用同实例时仍触发当帧重建
	// （FormWatch/useStatus 与 status/disabled/size 视觉跟随）。
	if it.Child != nil {
		formMarkDirty(it.Child)
	}
	return ff, env
}

// adapterForChild 构建控件适配器（使用 Form 级基线状态）。
func (f *Form) adapterForChild(child ui.Widget) *formAdapter {
	if child == nil {
		return nil
	}
	st := f.stateFor(child)
	if st == nil {
		return nil
	}
	return newFormAdapter(child, st)
}

func (f *Form) preserveOf(it *FormItem) bool {
	if it.Preserve != nil {
		return *it.Preserve
	}
	if f.Preserve != nil {
		return *f.Preserve
	}
	return true
}

func (f *Form) deriveStatus(ff *formField, it *FormItem) FormValidateStatus {
	if it.ValidateStatus != FormValidateNone {
		return it.ValidateStatus
	}
	if ff.validating {
		return FormValidateValidating
	}
	if len(ff.errors) > 0 {
		return FormValidateError
	}
	if len(ff.warnings) > 0 {
		return FormValidateWarning
	}
	if ff.touched || (it.HasFeedback && ff.validated) {
		return FormValidateSuccess
	}
	return FormValidateNone
}

// feedbackSpec 返回反馈图标与颜色（antd 默认图标表/自定义回调）。
func (f *Form) feedbackSpec(th *theme.Data, it *FormItem, st FormValidateStatus, errs, warns []string) (icon string, color geom.Color, spin bool, ok bool) {
	if st == FormValidateNone {
		return "", geom.Color{}, false, false
	}
	if th == nil {
		th = theme.Default()
	}
	if it != nil && it.FeedbackIcons != nil {
		icon = it.FeedbackIcons(st, errs, warns)
	} else if f != nil && f.FeedbackIcons != nil {
		icon = f.FeedbackIcons(st, errs, warns)
	}
	if icon == "" {
		switch st {
		case FormValidateSuccess:
			icon = "check-circle"
		case FormValidateWarning:
			icon = "warning-circle"
		case FormValidateError:
			icon = "close-circle"
		case FormValidateValidating:
			icon = "loading"
			spin = true
		}
	}
	switch st {
	case FormValidateSuccess:
		color = th.Color.Success
	case FormValidateWarning:
		color = th.Color.Warning
	case FormValidateError:
		color = th.Color.Danger
	case FormValidateValidating:
		color = th.Color.Primary
	}
	return icon, color, spin, icon != ""
}

// afterLayout 在布局落定后把 control 列实测宽回填给填充型控件（一次重建）。
// inline 布局不填充（保留控件固有宽，见 applyFormContext）。
func (f *Form) afterLayout() {
	if f.Layout == FormInline {
		return
	}
	need := false
	applyFill := func(ad *formAdapter, col *scene.Node) bool {
		if ad == nil || col == nil || ad.state == nil || !ad.fillable || !ad.state.fillEligible || ad.setWidth == nil {
			return false
		}
		w := col.ContentSize().W
		if w <= 0 {
			return false
		}
		if math.Abs(float64(w-ad.state.fillWidth)) > 0.5 {
			ad.state.fillWidth = w
			ad.setWidth(w)
			return true
		}
		return false
	}
	for _, ff := range f.fields {
		if ff == nil || ff.adapter == nil || ff.colNode == nil {
			continue
		}
		if applyFill(ff.adapter, ff.colNode) {
			need = true
		}
	}
	for _, lf := range f.layoutFills {
		if applyFill(lf.ad, lf.col) {
			need = true
		}
	}
	if need {
		f.MarkDirty()
	}
}

// FormItem.Build 实现 ui.Widget（独立使用，不绑定 Form）。
func (f FormItem) Build(ctx *ui.BuildContext) *scene.Node {
	it := f
	// 嵌套在 Form 上下文中的 Form.Item（Form.List 自定义行等）动态绑定字段。
	if form := FormFromContext(ctx); form != nil {
		return form.buildNestedItem(ctx, &it)
	}
	if it.Hidden {
		return scene.Empty()
	}
	if it.NoStyle {
		if it.Child == nil {
			return scene.Empty()
		}
		return ctx.Build(it.Child)
	}
	vp := ctx.ViewportSize()
	vw := vp.W
	if vw <= 0 {
		vw = 1024
	}
	st := it.ValidateStatus
	env := formItemEnv{status: st, hasFeedback: it.HasFeedback}
	ad := newFormAdapter(it.Child, &formCtrlState{})
	env.adapter = ad
	fake := &Form{}
	fake.initState()
	fake.Layout = FormHorizontal
	if st != FormValidateNone {
		icon, color, spin, ok := fake.feedbackSpec(ctx.ThemeOr(), &it, st, nil, nil)
		if ok {
			env.feedbackIcon, env.feedbackColor, env.feedbackSpin = icon, color, spin
		}
	}
	cctx := withFormInherited(ctx, inheritedPair{key: formItemCtxKey{}, val: FormItemStatus{Status: st}})
	return buildFormItemNode(cctx, nil, &it, env, vw, ctx.ThemeOr())
}

// buildNestedItem 在已有 Form 上下文中构建动态嵌套 Form.Item。
func (f *Form) buildNestedItem(ctx *ui.BuildContext, it *FormItem) *scene.Node {
	f.ensureInit()
	f.initState()
	vp := ctx.ViewportSize()
	vw := vp.W
	if vw <= 0 {
		vw = 1024
	}
	key := canonFormName(it.Name)
	if key != "" {
		if f.buildSeen != nil {
			f.buildSeen[key] = true
		}
	}
	ff, env := f.prepareItemBuild(ctx, it, key)
	env.field = ff
	if ff != nil {
		ff.hasFeedback = it.HasFeedback
	}
	if it.Hidden {
		return scene.Empty()
	}
	cctx := withFormInherited(ctx,
		inheritedPair{key: formItemCtxKey{}, val: FormItemStatus{Status: env.status, Errors: env.errors, Warnings: env.warnings}},
	)
	if it.NoStyle {
		if len(env.errors) > 0 || len(env.warnings) > 0 {
			if n := len(f.subMetaStack); n > 0 {
				top := f.subMetaStack[n-1]
				top.errors = append(top.errors, env.errors...)
				top.warnings = append(top.warnings, env.warnings...)
			}
		}
		if it.Child == nil {
			return scene.Empty()
		}
		return cctx.Build(it.Child)
	}
	node := buildFormItemNode(cctx, f, it, env, vw, ctx.ThemeOr())
	if ff != nil && node != nil {
		ff.itemNode = node
	}
	return node
}

// buildFormItemNode 构建表单项节点（Form.Build 与独立 FormItem 共用）。
func buildFormItemNode(ctx *ui.BuildContext, f *Form, it *FormItem, env formItemEnv, vw float32, th *theme.Data) *scene.Node {
	if it.NoStyle {
		if it.Child == nil {
			return scene.Empty()
		}
		return ctx.Build(it.Child)
	}
	size := ui.SizeMedium
	if f != nil {
		size = f.effSize()
	}
	ctrlH := formSizeHeight(size)

	// 布局解析
	formLayout := FormHorizontal
	if f != nil {
		formLayout = f.Layout
	}
	layout := formLayout
	switch it.Layout {
	case FormItemLayoutHorizontal:
		layout = FormHorizontal
	case FormItemLayoutVertical:
		layout = FormVertical
	}
	vertical := layout == FormVertical
	inline := layout == FormInline
	narrow := !vertical && !inline && vw <= 575

	labelCol := it.LabelCol
	if f != nil && formColIsZero(labelCol) {
		labelCol = f.LabelCol
	}
	wrapperCol := it.WrapperCol
	if f != nil && formColIsZero(wrapperCol) {
		wrapperCol = f.WrapperCol
	}
	if it.AutoWidth {
		// 行内自适宽项按内容收缩：不继承 Form 列配置（offset/span）。
		labelCol = FormCol{}
		wrapperCol = FormCol{}
	}
	lFlex, lFixedW, lFlexOK := parseFormFlex(labelCol.Flex)
	wFlex, _, wFlexOK := parseFormFlex(wrapperCol.Flex)
	lSpan, lOff := resolveFormCol(labelCol, vw)
	wSpan, wOff := resolveFormCol(wrapperCol, vw)
	labelHasXs := formColHasXs(labelCol)
	wrapperHasXs := formColHasXs(wrapperCol)
	// antd label={null}：未显式设列时 wrapperCol 继承 labelCol 的 span 作为 offset
	if it.LabelNull && f != nil && !vertical && !inline &&
		formColIsZero(it.LabelCol) && formColIsZero(it.WrapperCol) && wOff == 0 {
		if fs, _ := resolveFormCol(f.LabelCol, vw); fs > 0 && fs < 24 {
			wOff = fs
		}
	}

	// 冒号/对齐在 buildFormLabel 内按 Form/Item 覆盖解析
	colon := true
	if f != nil && f.Colon != nil {
		colon = *f.Colon
	}
	if it.Colon != nil {
		colon = *it.Colon
	}
	if vertical || narrow {
		colon = false
	}

	// 构建子控件（带 Form/Item 上下文）
	var childNode *scene.Node
	if it.Child != nil {
		var sub *formSubMeta
		if f != nil {
			sub = &formSubMeta{}
			f.subMetaStack = append(f.subMetaStack, sub)
		}
		childNode = ctx.Build(it.Child)
		if f != nil && sub != nil {
			if n := len(f.subMetaStack); n > 0 && f.subMetaStack[n-1] == sub {
				f.subMetaStack = f.subMetaStack[:n-1]
			}
			if len(sub.errors) > 0 {
				env.errors = append(env.errors, sub.errors...)
				if env.status == FormValidateNone {
					env.status = FormValidateError
				}
			}
			if len(sub.warnings) > 0 {
				env.warnings = append(env.warnings, sub.warnings...)
				if env.status == FormValidateNone {
					env.status = FormValidateWarning
				}
			}
		}
	}
	// 聚焦节点与失焦钩子（构建后 focus node 已由控件 attach 建立）
	if env.field != nil && env.adapter != nil && env.adapter.focus != nil && f != nil {
		if fn := env.adapter.focus(); fn != nil {
			ff := env.field
			fn.OnBlur = func() { f.handleControlBlur(ff) }
		}
	}

	// ── 标签 ──
	var labelColNode *scene.Node
	labelText := it.Label
	required := itemRequired(f, it, nil)
	if labelText != "" || it.LabelWidget != nil {
		labelColNode = buildFormLabel(ctx, f, it, th, labelCol, required, colon, vertical, narrow, labelHasXs, lSpan, lOff, lFixedW, vw, env.adapter, ctrlH)
		if lFlexOK {
			labelColNode.SetFlexItemStyle(lFlex)
		}
	}

	// ── 控制列 ──
	ctrlInput := scene.Flex(scene.Horizontal, 4).SetCrossAlign(scene.CrossCenter)
	ctrlInput.SetMinSize(0, ctrlH)
	if childNode != nil {
		ctrlInput.Add(childNode)
	}
	// 反馈图标由各控件在自己的后缀区渲染（FormItemInputContext.feedbackIcon
	// 语义；Input/Select/DatePicker 等），FormItem 不追加兄弟节点——否则图标
	// 排在控件右侧撑出控制列（validate-static 右侧越界 18px）。

	// additional：explain（help/errors/warnings）+ extra
	hasHelp := it.Help != "" || len(env.errors) > 0 || len(env.warnings) > 0
	reserveHelp := it.ReserveHelp && !inline
	var addCol *scene.Node
	if hasHelp || reserveHelp || it.Extra != "" {
		explainW := float32(0)
		if inline || reserveHelp {
			// inline 为绝对定位覆盖层；ReserveHelp 恒定槽位：宽度约束到控件宽，
			// 错误出现/消失不改变行高/行宽。
			explainW = formControlWidth(env, childNode)
		}
		addCol = scene.Flex(scene.Vertical, 0)
		if explainW > 0 {
			addCol.SetWidth(explainW)
		}
		if hasHelp {
			explain := buildFormExplain(ctx, th, it.Help, env.errors, env.warnings, env.status, explainW)
			addCol.Add(explain)
		} else if reserveHelp {
			slot := scene.Flex(scene.Vertical, 0)
			slot.SetMinSize(0, 24)
			addCol.Add(slot)
		}
		if it.Extra != "" {
			lay := text.LayoutText(it.Extra, ui.FontOf(th, th.Font.SizeBase), text.Options{LineHeight: 22.0 / 14.0, MaxWidth: explainW})
			et := scene.Text(scene.TextSpec{Src: it.Extra, Layout: lay, Color: th.Color.TextDescription, MaxWidth: explainW})
			et.SetHit(scene.HitSpec{Label: "form-extra"})
			eb := scene.Flex(scene.Vertical, 0)
			eb.SetMinSize(0, 24)
			eb.Add(et)
			addCol.Add(eb)
		}
	}

	var ctrlCol *scene.Node
	if inline {
		// Stack 跳过定位子尺寸：addCol 叠在控件下方绘制，但不撑高行。
		ctrlCol = scene.Stack(ctrlInput)
		ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisAuto})
		if addCol != nil {
			addCol.SetPositionKeepSize(true)
			addCol.SetStackPosition(geom.Pt(0, ctrlH))
			ctrlCol.Add(addCol)
		}
	} else {
		ctrlCol = scene.Flex(scene.Vertical, 0).SetCrossAlign(scene.CrossStretch)
		// 控制列宽度样式
		if !vertical {
			if it.AutoWidth {
				ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisAuto})
			} else if wFlexOK {
				ctrlCol.SetFlexItemStyle(wFlex)
			} else if narrow {
				if wrapperHasXs {
					if wSpan > 0 {
						ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: float32(wSpan) / 24})
					} else {
						ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 1, Shrink: 1, Basis: scene.FlexBasisPx, BasisValue: 0})
					}
				} else {
					ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: 1})
				}
			} else if wSpan > 0 {
				ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: float32(wSpan) / 24})
			} else {
				ctrlCol.SetFlexItemStyle(scene.FlexItemStyle{Grow: 1, Shrink: 1, Basis: scene.FlexBasisPx, BasisValue: 0})
			}
		}
		ctrlCol.Add(ctrlInput)
		if addCol != nil {
			ctrlCol.Add(addCol)
		}
		if st := fStyle(f); st != nil && st.ContentPaddingStart > 0 {
			ctrlCol.SetPadding(geom.InLTRB(st.ContentPaddingStart, 0, 0, 0))
		}
	}

	// ── 行 ──
	var row *scene.Node
	if vertical {
		row = scene.Flex(scene.Vertical, 0).SetCrossAlign(scene.CrossStretch)
		if !it.AutoWidth {
			row.SetFillWidth(true)
		}
	} else if inline {
		row = scene.Flex(scene.Horizontal, 0)
	} else {
		row = scene.Wrap(scene.Horizontal, 0, 0).SetCrossAlign(scene.CrossStretch)
		if !it.AutoWidth {
			row.SetFillWidth(true)
		}
	}
	row.SetCSSFlexContainer(true)
	// label 侧（offset + col）：仅 LabelWidget（label 文本为空）也要入行。
	if (labelText != "" || it.LabelWidget != nil) && labelColNode != nil {
		if !vertical && !inline && lOff > 0 {
			row.Add(formOffsetSpacer(lOff))
		}
		row.Add(labelColNode)
	}
	// control 侧（offset + col）
	if !vertical && !inline && wOff > 0 {
		row.Add(formOffsetSpacer(wOff))
	}
	row.Add(ctrlCol)

	itemNode := scene.Flex(scene.Vertical, 0)
	if !inline && !it.AutoWidth {
		itemNode.SetFillWidth(true)
	}
	itemNode.Add(row)
	itemNode.SetHit(scene.HitSpec{Label: "form-item"})
	itemMB := float32(24)
	inlineMB := float32(0)
	if st := fStyle(f); st != nil {
		if st.ItemMarginBottom > 0 {
			itemMB = st.ItemMarginBottom
		}
		inlineMB = st.InlineItemMarginBottom
	}
	if inline {
		itemNode.SetMargin(geom.InLTRB(0, 0, 16, inlineMB))
	} else if hasHelp || reserveHelp {
		// antd margin-offset / ReserveHelp：底部 24 被内容或恒定槽位吃掉
		itemNode.SetMargin(geom.InLTRB(0, 0, 0, 0))
	} else {
		itemNode.SetMargin(geom.InLTRB(0, 0, 0, itemMB))
	}
	// 回填字段节点（无字段的布局型项登记填充控件，afterLayout 统一回填宽）。
	if env.field != nil {
		env.field.colNode = ctrlCol
		if ctx.Scroll != nil {
			env.field.scrollScope = ctx.Scroll
			env.field.scopeOK = true
		} else {
			env.field.scopeOK = false
		}
	} else if f != nil && env.adapter != nil {
		f.layoutFills = append(f.layoutFills, formLayoutFill{ad: env.adapter, col: ctrlCol})
	}
	return itemNode
}

// rulesForRequired 辅助（env 未直接携带规则时回退 item 自身规则）。

func itemRequired(f *Form, it *FormItem, extra []FormRule) bool {
	if it.Required != nil {
		return *it.Required
	}
	check := func(r FormRule) bool {
		if r.Dynamic != nil && f != nil {
			r = r.Dynamic(f)
		}
		return r.Required && !r.WarningOnly
	}
	for _, r := range it.Rules {
		if check(r) {
			return true
		}
	}
	if f != nil {
		for _, r := range f.rules[canonFormName(it.Name)] {
			if check(r) {
				return true
			}
		}
	}
	for _, r := range extra {
		if check(r) {
			return true
		}
	}
	return false
}

func formOffsetSpacer(off int) *scene.Node {
	sp := scene.Box(scene.BoxSpec{})
	sp.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: float32(off) / 24})
	return sp
}

// formControlWidth 估算控件固有宽（inline 错误覆盖层的换行宽度）。
func formControlWidth(env formItemEnv, childNode *scene.Node) float32 {
	if env.adapter != nil && env.adapter.getWidth != nil {
		if w := env.adapter.getWidth(); w > 0 {
			return w
		}
	}
	if childNode != nil {
		if w := childNode.Bounds().W(); w > 0 {
			return w
		}
		for _, ch := range childNode.Children() {
			if w := ch.Bounds().W(); w > 180 {
				return w
			}
		}
	}
	return 183
}

func buildFormExplain(ctx *ui.BuildContext, th *theme.Data, help string, errs, warns []string, st FormValidateStatus, maxW float32) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	col.SetMinSize(0, 24)
	addLine := func(msg string, color geom.Color, label string) {
		lay := text.LayoutText(msg, ui.FontOf(th, th.Font.SizeBase), text.Options{LineHeight: 22.0 / 14.0, MaxWidth: maxW})
		t := scene.Text(scene.TextSpec{Src: msg, Layout: lay, Color: color, MaxWidth: maxW})
		t.SetHit(scene.HitSpec{Label: label})
		col.Add(t)
	}
	if help != "" {
		color := th.Color.TextDescription
		switch st {
		case FormValidateError:
			color = th.Color.Danger
		case FormValidateWarning:
			color = th.Color.Warning
		}
		addLine(help, color, "form-help")
	} else {
		for _, e := range errs {
			addLine(e, th.Color.Danger, "form-error")
		}
		for _, w := range warns {
			addLine(w, th.Color.Warning, "form-warning")
		}
	}
	return col
}

func buildFormLabel(ctx *ui.BuildContext, f *Form, it *FormItem, th *theme.Data, labelCol FormCol,
	required, colon, vertical, narrow, labelHasXs bool, span, off int, fixedW, vw float32,
	adapter *formAdapter, ctrlH float32) *scene.Node {
	labelText := it.Label
	// 冒号启用时剥离尾部重复冒号（antd FormItemLabel）
	if colon && strings.TrimSpace(labelText) != "" {
		labelText = strings.TrimRight(labelText, " \t")
		labelText = strings.TrimSuffix(strings.TrimSuffix(labelText, ":"), "：")
	}
	alignStart := vertical || narrow
	if !alignStart {
		align := FormLabelEnd
		if f != nil {
			align = f.LabelAlign
		}
		if it.LabelAlign != nil {
			align = *it.LabelAlign
		}
		alignStart = align == FormLabelStart
	}
	// requiredMark 模式
	mode := FormRequiredMarkDefault
	var markFn func(string, bool) ui.Widget
	if f != nil {
		mode = f.RequiredMark
		markFn = f.RequiredMarkFunc
	}
	labelColor := th.Color.Text
	fontSize := th.Font.SizeBase
	if st := fStyle(f); st != nil && st.LabelFontSize > 0 {
		fontSize = st.LabelFontSize
	}
	font := text.DefaultFont(fontSize)
	if st := fStyle(f); st != nil {
		if st.LabelColor != (geom.Color{}) {
			labelColor = st.LabelColor
		}
		if st.LabelWeight > 0 {
			font = font.WithWeight(st.LabelWeight)
		}
	}
	lineMul := float32(22.0 / 14.0)

	// labelWrap 估算可用文本宽
	var maxTextW float32
	wrap := f != nil && f.LabelWrap
	if wrap {
		formW := vw - 144
		if formW < 200 {
			formW = 200
		}
		colW := formW
		if fixedW > 0 {
			colW = fixedW
		} else if span > 0 {
			colW = formW * float32(span) / 24
		} else if narrow && !labelHasXs {
			colW = formW
		} else {
			colW = 0 // 自然宽不换行
		}
		if colW > 0 {
			overhead := float32(0)
			if required && mode == FormRequiredMarkDefault && markFn == nil {
				overhead += 14
			}
			if mode == FormRequiredMarkOptional && !required {
				overhead += 48
			}
			if it.Tooltip != nil || (f != nil && f.Tooltip != nil) {
				overhead += 18
			}
			overhead += 14
			maxTextW = colW - overhead
			if maxTextW < 20 {
				maxTextW = 0
			}
		}
	}

	// 构造标签内容
	labelRow := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossCenter)
	labelRow.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "form-label", Cursor: scene.CursorArrow})
	if ctx != nil && ctx.Input != nil && adapter != nil && adapter.focus != nil {
		focusMgr := ctx.Focus
		ctx.Input.Set(labelRow, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if !ev.Down() || focusMgr == nil {
				return false
			}
			if fn := adapter.focus(); fn != nil {
				focusMgr.Focus(fn)
			}
			return true
		}})
	}

	addStar := func() {
		starCol := th.Color.Danger
		if st := fStyle(f); st != nil && st.RequiredMarkCol != (geom.Color{}) {
			starCol = st.RequiredMarkCol
		}
		lay := text.LayoutText("*", font, text.Options{LineHeight: 1})
		stn := scene.Text(scene.TextSpec{Src: "*", Layout: lay, Color: starCol})
		stn.SetMargin(geom.InLTRB(0, 0, 4, 0))
		labelRow.Add(stn)
	}
	labelWidgetAdded := false
	if markFn != nil {
		// 函数式替换 label 内容，星号隐藏（antd markType=optional）
		if w := markFn(labelText, required); w != nil {
			if n := ctx.Build(w); n != nil {
				labelRow.Add(n)
			}
			labelWidgetAdded = true
		}
	}
	if !labelWidgetAdded {
		starShown := false
		switch mode {
		case FormRequiredMarkDefault:
			starShown = required
		case FormRequiredMarkHidden:
			starShown = false
		case FormRequiredMarkOptional:
			starShown = false
		}
		if starShown {
			addStar()
		}
		if it.LabelWidget != nil {
			if wn := ctx.Build(it.LabelWidget); wn != nil {
				labelRow.Add(wn)
			}
		} else {
			opts := text.Options{LineHeight: lineMul}
			if wrap && maxTextW > 0 {
				opts.MaxWidth = maxTextW
			}
			ll := text.LayoutText(labelText, font, opts)
			lt := scene.Text(scene.TextSpec{Src: labelText, Layout: ll, Color: labelColor})
			labelRow.Add(lt)
		}
		if mode == FormRequiredMarkOptional && !required {
			ol := text.LayoutText("（可选）", font, text.Options{LineHeight: lineMul})
			ot := scene.Text(scene.TextSpec{Src: "（可选）", Layout: ol, Color: th.Color.TextDescription})
			ot.SetMargin(geom.InLTRB(4, 0, 0, 0))
			labelRow.Add(ot)
		}
	}
	// tooltip（item 覆盖 Form；Title 非空才渲染）
	tip := effectiveFormTooltip(f, it)
	if tip != nil && tip.Title != "" {
		iconName := tip.Icon
		if iconName == "" {
			iconName = "question-circle"
		}
		var iw ui.Widget = &Tooltip{Text: tip.Title, Placement: tip.Placement, Color: tip.Color, Child: &Icon{Name: iconName, Size: 14, Color: th.Color.TextDescription}}
		if tn := ctx.Build(iw); tn != nil {
			tn.SetHitLabel("form-tooltip")
			tn.SetMargin(geom.InLTRB(4, 0, 0, 0))
			labelRow.Add(tn)
		}
	}
	// 冒号：启用显示 ":"，关闭/vertical 用 NBSP 占位（antd \a0 仍占宽）
	colonText := ":"
	if vertical || !colon {
		colonText = "\u00a0"
	}
	colonStart, colonEnd := float32(2), float32(8)
	if st := fStyle(f); st != nil {
		if st.ColonMarginStart > 0 {
			colonStart = st.ColonMarginStart
		}
		if st.ColonMarginEnd > 0 {
			colonEnd = st.ColonMarginEnd
		}
	}
	cl := text.LayoutText(colonText, font, text.Options{LineHeight: lineMul})
	ct := scene.Text(scene.TextSpec{Src: colonText, Layout: cl, Color: labelColor})
	ct.SetMargin(geom.InLTRB(colonStart, 0, colonEnd, 0))
	labelRow.Add(ct)

	// 标签列容器
	labelColNode := scene.Flex(scene.Horizontal, 0).SetCrossAlign(scene.CrossStart)
	if alignStart {
		labelColNode.SetMainAlign(scene.MainStart)
	} else {
		labelColNode.SetMainAlign(scene.MainEnd)
	}
	if vertical || narrow {
		labelColNode.SetPadding(geom.InLTRB(0, 0, 0, 8))
	}
	labelRowH := ctrlH
	if st := fStyle(f); st != nil && st.LabelHeight > 0 {
		labelRowH = st.LabelHeight
	}
	if vertical || narrow {
		labelRowH = 0 // vertical/narrow 标签高度 auto（实测 22）
	}
	if wrap && maxTextW > 0 {
		labelRowH = 0
	}
	if labelRowH > 0 {
		labelRow.SetHeight(labelRowH)
	}
	labelColNode.Add(labelRow)
	if !wrap {
		// antd `.ant-form-item-label`：flex none + overflow hidden + nowrap。
		// 标签超过列宽时裁剪而不越界压到控件列（InputNumber 等长标签）。
		labelColNode.SetClip(&scene.ClipSpec{})
	}

	// 列宽样式
	if !vertical && !inlineLabelMode(f) {
		if narrow {
			if labelHasXs {
				if span > 0 {
					labelColNode.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: float32(span) / 24})
				} else {
					labelColNode.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 1, Basis: scene.FlexBasisAuto})
				}
			} else {
				labelColNode.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: 1})
			}
		} else if span > 0 {
			labelColNode.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 0, Basis: scene.FlexBasisPercent, BasisValue: float32(span) / 24})
		} else {
			labelColNode.SetFlexItemStyle(scene.FlexItemStyle{Grow: 0, Shrink: 1, Basis: scene.FlexBasisAuto})
		}
	}
	return labelColNode
}

// inlineLabelMode 判断 Form 是否 inline（label 不设百分比列）。
func inlineLabelMode(f *Form) bool {
	if f == nil {
		return false
	}
	return f.Layout == FormInline
}

func effectiveFormTooltip(f *Form, it *FormItem) *FormTooltip {
	var base *FormTooltip
	if f != nil {
		base = f.Tooltip
	}
	if it.Tooltip == nil {
		return base
	}
	if base == nil {
		return it.Tooltip
	}
	merged := *base
	if it.Tooltip.Title != "" {
		merged.Title = it.Tooltip.Title
	}
	if it.Tooltip.Icon != "" {
		merged.Icon = it.Tooltip.Icon
	}
	if it.Tooltip.Placement != 0 {
		merged.Placement = it.Tooltip.Placement
	}
	if it.Tooltip.Color != (geom.Color{}) {
		merged.Color = it.Tooltip.Color
	}
	return &merged
}
