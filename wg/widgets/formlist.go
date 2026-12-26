package widgets

// ── FormList（antd Form.List）───────────────────────────────────────
//
// 动态字段行容器：绑定 Form 时行字段注册进 Form store（键 name[i].field），
// 支持 add/remove/move/稳定 Key/initialValue/列表级 rules/ErrorList；
// 独立使用时自持行值并可用 Validate() 校验列表级规则。
//
// 富 render-prop children N/A：wg 以 RowFields/RowLabels 数据驱动默认行。

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// FormListRow 是一行动态字段的数据。Key 跨增删/移动稳定（antd field.key）。
type FormListRow struct {
	Key    int
	Values map[string]any
}

// FormListField 是渲染字段元数据（antd render fields 项）。
type FormListField struct {
	Key   int
	Index int
	Name  string // 行索引字符串（antd field.name）
}

// FormListOps 是 Form.List render-prop 操作集合（antd operation）。
type FormListOps struct {
	Add     func()
	AddWith func(values map[string]any, insertIndex int)
	Remove  func(index int)
	Move    func(from, to int)
}

// FormListRenderCtx 是自定义行/页脚渲染上下文（antd Form.List render 参数等价）。
type FormListRenderCtx struct {
	Index    int
	Count    int
	Row      *FormListRow
	Field    FormListField
	Errors   []string
	Warnings []string
	Ops      FormListOps
}

// FormListRule 是 Form.List 级规则（antd rules: validator/message）。
type FormListRule struct {
	Validator   func(values []map[string]any) string
	Message     string
	WarningOnly bool
}

// FormList 是动态字段行容器。
type FormList struct {
	controlBase
	// Name 列表字段名（字段键前缀，antd Form.List name）。
	Name string
	// RowFields 行内字段名顺序。
	RowFields []string
	// RowLabels 行内字段标签（与 RowFields 一一对应；空=不显示标签）。
	RowLabels []string
	// Rows 当前行数据。
	Rows []*FormListRow
	// InitialValue 列表初始值（每行字段→值；Form.InitialValues 优先级更高）。
	InitialValue []map[string]any
	// Rules 列表级校验规则（antd Form.List rules）。
	Rules []FormListRule
	// RowRules 行字段级规则（field → rules）。
	RowRules map[string][]FormRule
	// AddText/DeleteText 默认 UI 文案。
	AddText    string
	DeleteText string
	// RenderRow 自定义行渲染（antd Form.List render-prop 等价）；nil=默认行。
	// 返回的控件内可用 FormItem（自动绑定当前 Form 上下文）精确控制布局/错误。
	RenderRow func(c *FormListRenderCtx) ui.Widget
	// RenderFooter 自定义页脚（添加按钮/列表级错误等）；nil=默认页脚。
	RenderFooter func(c *FormListRenderCtx) ui.Widget
	// Form 可选显式绑定（空=自动从构建上下文表单读取）。
	Form *Form
	// Errors 最近一次列表级校验错误（Form.List 规则）。
	Errors []string
	// Warnings 最近一次列表级校验警告（WarningOnly 规则）。
	Warnings []string

	nextKey     int
	rowInputs   map[int]map[string]*Input
	deletedTaps []*ui.GestureDetector
	inited      bool
	lastReset   int
	buildSeen   bool
	boundForm   *Form
}

// NewFormList 创建动态字段行容器（初始 0 行；InitialValue 或 Add 提供行）。
func NewFormList(name string, fields ...string) *FormList {
	return &FormList{Name: name, RowFields: fields, AddText: "+ 添加", DeleteText: "删除",
		rowInputs: map[int]map[string]*Input{}}
}

func (l *FormList) ensureState() {
	if l.rowInputs == nil {
		l.rowInputs = map[int]map[string]*Input{}
	}
	if l.AddText == "" {
		l.AddText = "+ 添加"
	}
	if l.DeleteText == "" {
		l.DeleteText = "删除"
	}
}

func (l *FormList) newRow(values map[string]any) *FormListRow {
	l.nextKey++
	row := &FormListRow{Key: l.nextKey, Values: map[string]any{}}
	for _, f := range l.RowFields {
		row.Values[f] = ""
	}
	for k, v := range values {
		row.Values[k] = v
	}
	return row
}

// insertRow 把行插入指定位置（越界追加）；原行顺序不丢。
func (l *FormList) insertRow(row *FormListRow, idx int) {
	if idx < 0 || idx >= len(l.Rows) {
		l.Rows = append(l.Rows, row)
		return
	}
	l.Rows = append(l.Rows, nil)
	copy(l.Rows[idx+1:], l.Rows[idx:])
	l.Rows[idx] = row
}

// removeRowAt 移除第 i 行（调用方保证下标有效）。
func (l *FormList) removeRowAt(i int) {
	l.Rows = append(l.Rows[:i], l.Rows[i+1:]...)
}

// moveRow 把 from 行移动到 to 位置（调用方保证下标有效且 from!=to）。
func (l *FormList) moveRow(from, to int) {
	row := l.Rows[from]
	l.removeRowAt(from)
	l.Rows = append(l.Rows, nil)
	copy(l.Rows[to+1:], l.Rows[to:])
	l.Rows[to] = row
}

// Add 新增一行（antd operation.add()）。
func (l *FormList) Add() {
	l.ensureState()
	if l.RenderRow != nil {
		f := l.currentForm()
		buckets := l.snapshotRenderBuckets(f)
		row := l.newRow(nil)
		buckets[row.Key] = map[string]any{}
		l.insertRow(row, -1)
		l.finishRenderChange(f, buckets)
		return
	}
	l.insertRow(l.newRow(nil), -1)
	l.onRowsChanged()
}

// AddWith 新增一行并设置默认值/插入位置（antd add(defaultValue?, insertIndex?)；
// insertIndex<0 或越界表示追加）。
func (l *FormList) AddWith(values map[string]any, insertIndex int) {
	l.ensureState()
	if l.RenderRow != nil {
		f := l.currentForm()
		buckets := l.snapshotRenderBuckets(f)
		row := l.newRow(values)
		buckets[row.Key] = renderBucketForValues(values)
		l.insertRow(row, insertIndex)
		l.finishRenderChange(f, buckets)
		return
	}
	l.insertRow(l.newRow(values), insertIndex)
	l.onRowsChanged()
}

// Remove 删除第 i 行（antd operation.remove(index)）。
func (l *FormList) Remove(i int) {
	if i < 0 || i >= len(l.Rows) {
		return
	}
	if l.RenderRow != nil {
		f := l.currentForm()
		buckets := l.snapshotRenderBuckets(f)
		delete(buckets, l.Rows[i].Key)
		l.removeRowAt(i)
		l.finishRenderChange(f, buckets)
		return
	}
	delete(l.rowInputs, l.Rows[i].Key)
	l.removeRowAt(i)
	l.onRowsChanged()
}

// RemoveMany 删除多行（antd operation.remove(index[])）。
func (l *FormList) RemoveMany(indices ...int) {
	seen := map[int]bool{}
	var idx []int
	for _, i := range indices {
		if i >= 0 && i < len(l.Rows) && !seen[i] {
			seen[i] = true
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	sort.Sort(sort.Reverse(sort.IntSlice(idx)))
	if l.RenderRow != nil {
		f := l.currentForm()
		buckets := l.snapshotRenderBuckets(f)
		for _, i := range idx {
			delete(buckets, l.Rows[i].Key)
			l.removeRowAt(i)
		}
		l.finishRenderChange(f, buckets)
		return
	}
	for _, i := range idx {
		delete(l.rowInputs, l.Rows[i].Key)
		l.removeRowAt(i)
	}
	l.onRowsChanged()
}

// Move 移动行（antd operation.move(from, to)）。
func (l *FormList) Move(from, to int) {
	if from < 0 || from >= len(l.Rows) || to < 0 || to >= len(l.Rows) || from == to {
		return
	}
	if l.RenderRow != nil {
		f := l.currentForm()
		buckets := l.snapshotRenderBuckets(f)
		l.moveRow(from, to)
		l.finishRenderChange(f, buckets)
		return
	}
	l.moveRow(from, to)
	l.onRowsChanged()
}

// currentForm 返回当前绑定表单（未构建前可为 nil）。
func (l *FormList) currentForm() *Form {
	if l.boundForm != nil {
		return l.boundForm
	}
	return l.Form
}

// renderBucketForValues 把 AddWith 的 values（子字段→值）转换为 store 后缀桶。
// RenderRow 模式下子字段键映射为 ".field"；空键表示行本身（Form.Item name=field.name）。
func renderBucketForValues(values map[string]any) map[string]any {
	b := make(map[string]any, len(values))
	for k, v := range values {
		switch {
		case k == "":
			b[""] = v
		case strings.HasPrefix(k, ".") || strings.HasPrefix(k, "["):
			b[k] = v
		default:
			b["."+k] = v
		}
	}
	return b
}

// snapshotRenderBuckets 把当前表单中列表前缀下的字段按行稳定 Key 归桶。
func (l *FormList) snapshotRenderBuckets(f *Form) map[int]map[string]any {
	out := make(map[int]map[string]any, len(l.Rows))
	prefix := canonFormName(l.Name)
	if f != nil && prefix != "" {
		byIdx := map[int]map[string]any{}
		for key, val := range f.store {
			if !strings.HasPrefix(key, prefix) {
				continue
			}
			idx, suffix, ok := parseFormListKey(prefix, key)
			if !ok {
				continue
			}
			m := byIdx[idx]
			if m == nil {
				m = map[string]any{}
				byIdx[idx] = m
			}
			m[suffix] = val
		}
		for i, row := range l.Rows {
			b := byIdx[i]
			if b == nil {
				b = map[string]any{}
			}
			out[row.Key] = b
		}
		return out
	}
	for _, row := range l.Rows {
		out[row.Key] = map[string]any{}
	}
	return out
}

// parseFormListKey 解析 key = prefix + "[idx]" + suffix（suffix 空 / ".x" / "[k]"）。
func parseFormListKey(prefix, key string) (int, string, bool) {
	rest := key[len(prefix):]
	if len(rest) == 0 || rest[0] != '[' {
		return 0, "", false
	}
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return 0, "", false
	}
	idx, err := strconv.Atoi(rest[1:end])
	if err != nil || idx < 0 {
		return 0, "", false
	}
	suffix := rest[end+1:]
	if suffix != "" && suffix[0] != '.' && suffix[0] != '[' {
		return 0, "", false
	}
	return idx, suffix, true
}

// finishRenderChange 完成 RenderRow 模式结构变更后的 store 重排与脏标。
func (l *FormList) finishRenderChange(f *Form, buckets map[int]map[string]any) {
	if f != nil && l.Name != "" {
		l.reindexRenderRows(f, buckets)
	}
	l.MarkDirty()
}

// reindexRenderRows 按当前行序重排列表前缀下的 store/defaults/fields。
func (l *FormList) reindexRenderRows(f *Form, buckets map[int]map[string]any) {
	prefix := canonFormName(l.Name)
	if f == nil || prefix == "" {
		return
	}
	owned := func(k string) bool { return k != prefix && formNameContains(prefix, k) }
	for k := range f.store {
		if owned(k) {
			delete(f.store, k)
		}
	}
	for k := range f.defaults {
		if owned(k) {
			delete(f.defaults, k)
		}
	}
	for k, ff := range f.fields {
		if !owned(k) {
			continue
		}
		if ff.adapter != nil && ff.adapter.setHook != nil {
			ff.adapter.setHook(nil)
		}
		delete(f.fields, k)
	}
	kept := f.order[:0]
	for _, n := range f.order {
		if f.fields[n] != nil {
			kept = append(kept, n)
		}
	}
	f.order = kept
	for i, row := range l.Rows {
		base := fmt.Sprintf("%s[%d]", prefix, i)
		bucket := buckets[row.Key]
		row.Values = map[string]any{}
		for suffix, val := range bucket {
			key := base + suffix
			f.store[key] = val
			f.defaults[key] = val
			ff := f.ensureField(key)
			ff.inited = true
		}
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

// Len 行数。
func (l *FormList) Len() int { return len(l.Rows) }

// Fields 返回渲染字段元数据（antd render fields）。
func (l *FormList) Fields() []FormListField {
	out := make([]FormListField, len(l.Rows))
	for i, row := range l.Rows {
		out[i] = FormListField{Key: row.Key, Index: i, Name: fmt.Sprintf("%d", i)}
	}
	return out
}

// fieldKey 第 i 行第 field 字段的键（antd name path：Name[i].field）。
func (l *FormList) fieldKey(i int, field string) string {
	return canonFormName(fmt.Sprintf("%s[%d].%s", l.Name, i, field))
}

// Values 汇总所有行字段值（键 = Name[i].field）。
func (l *FormList) Values() map[string]any {
	out := map[string]any{}
	for i, row := range l.Rows {
		for _, f := range l.RowFields {
			key := l.fieldKey(i, f)
			if l.boundForm != nil {
				if v, ok := l.boundForm.store[key]; ok {
					out[key] = v
					continue
				}
			}
			out[key] = row.Values[f]
		}
	}
	return out
}

// Validate 校验列表级规则并更新 Errors/Warnings（独立/手动入口）。
func (l *FormList) Validate() bool {
	l.Errors, l.Warnings = l.validateListRules()
	return len(l.Errors) == 0
}

func (l *FormList) listValues() []map[string]any {
	out := make([]map[string]any, len(l.Rows))
	for i, row := range l.Rows {
		m := make(map[string]any, len(l.RowFields))
		for _, f := range l.RowFields {
			m[f] = row.Values[f]
		}
		out[i] = m
	}
	return out
}

func (l *FormList) validateListRules() (errors, warnings []string) {
	if len(l.Rules) == 0 {
		return nil, nil
	}
	vals := l.listValues()
	for _, r := range l.Rules {
		if r.Validator == nil {
			continue
		}
		msg := r.Validator(vals)
		if msg == "" {
			continue
		}
		if r.WarningOnly {
			warnings = append(warnings, msg)
		} else {
			errors = append(errors, msg)
		}
	}
	return errors, warnings
}

// onRowsChanged 结构变化后同步绑定 Form 的 store/字段并标脏。
func (l *FormList) onRowsChanged() {
	l.MarkDirty()
	if f := l.boundForm; f != nil {
		l.syncRowsToForm(f)
	}
}

// syncRowsToForm 重写列表中所有字段键到 Form store/fields。
func (l *FormList) syncRowsToForm(f *Form) {
	if f == nil || l.Name == "" {
		return
	}
	prefix := canonFormName(l.Name)
	for key := range f.store {
		if key != prefix && formNameContains(prefix, key) {
			delete(f.store, key)
		}
	}
	for key, ff := range f.fields {
		if ff.listOwned && key != prefix && formNameContains(prefix, key) {
			delete(f.fields, key)
			for idx, n := range f.order {
				if n == key {
					f.order = append(f.order[:idx], f.order[idx+1:]...)
					break
				}
			}
		}
	}
	for i, row := range l.Rows {
		for _, fld := range l.RowFields {
			key := l.fieldKey(i, fld)
			val := row.Values[fld]
			if val == nil {
				val = ""
				row.Values[fld] = val
			}
			f.store[key] = val
			ff := f.ensureField(key)
			ff.listOwned = true
			ff.inited = true
		}
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

// inputFor 取行内字段池化 Input（按稳定 rowKey 复用编辑态/焦点）。
func (l *FormList) inputFor(rowKey int, field string) *Input {
	l.ensureState()
	m := l.rowInputs[rowKey]
	if m == nil {
		m = map[string]*Input{}
		l.rowInputs[rowKey] = m
	}
	in := m[field]
	if in == nil {
		in = NewInput("")
		in.Width = 140
		in.HitLabel = "form-list-input"
		m[field] = in
	}
	return in
}

// rowLabel 行字段标签。
func (l *FormList) rowLabel(k int, field string) string {
	if k >= 0 && k < len(l.RowLabels) {
		return l.RowLabels[k]
	}
	return ""
}

func indexOfField(fields []string, f string) int {
	for i, x := range fields {
		if x == f {
			return i
		}
	}
	return -1
}

// bindRowField 在 Form 上下文内绑定行字段并返回池化 Input 与行级错误节点。
func (l *FormList) bindRowField(ctx *ui.BuildContext, f *Form, i int, row *FormListRow, fld string) (*Input, *scene.Node) {
	key := l.fieldKey(i, fld)
	val := f.store[key]
	if val == nil {
		val = ""
	}
	row.Values[fld] = val
	label := l.rowLabel(indexOfField(l.RowFields, fld), fld)
	if label == "" {
		label = fld
	}
	ff := f.ensureField(key)
	ff.listOwned = true
	ff.listSeen = true
	ff.inited = true
	ff.label = label
	var rules []FormRule
	rules = append(rules, l.RowRules[fld]...)
	ff.rules = rules
	ff.trigger = ""
	ff.validateTrigger = nil
	ff.preserve = false

	in := l.inputFor(row.Key, fld)
	s := ""
	if v, ok := val.(string); ok {
		s = v
	} else if val != nil {
		s = fmt.Sprint(val)
	}
	if in.Value != s {
		in.Value = s
		in.MarkDirty()
	}
	ad := newFormAdapter(in, f.stateFor(in))
	applyFormContext(ad, f)
	if ff.adapterKey != in {
		if ff.adapter != nil && ff.adapter.setHook != nil {
			ff.adapter.setHook(nil)
		}
		ff.adapterKey = in
		name := key
		rowRef, fldRef := row, fld
		ad.setHook(func() {
			f.handleControlChange(name)
			rowRef.Values[fldRef] = f.store[name]
		})
	}
	ff.adapter = ad
	formMarkDirty(in)
	st := f.deriveStatus(ff, &FormItem{})
	applyFormStatus(ad, st, false, "", geom.Color{}, false)
	if fn := ad.focus; fn != nil {
		if fnode := fn(); fnode != nil {
			ffRef := ff
			fnode.OnBlur = func() { f.handleControlBlur(ffRef) }
		}
	}
	// 行错误/警告展示（字段级表单错误）
	var errNode *scene.Node
	if len(ff.errors) > 0 || len(ff.warnings) > 0 {
		th := ctx.ThemeOr()
		errCol := scene.Flex(scene.Vertical, 0)
		addLines := func(lines []string, color geom.Color, label string) {
			for _, e := range lines {
				lay := text.LayoutText(e, ui.FontOf(th, th.Font.SizeXS), text.Options{LineHeight: 22.0 / 14.0})
				et := scene.Text(scene.TextSpec{Src: e, Layout: lay, Color: color})
				et.SetHit(scene.HitSpec{Label: label})
				errCol.Add(et)
			}
		}
		addLines(ff.errors, th.Color.Danger, "form-error")
		addLines(ff.warnings, th.Color.Warning, "form-warning")
		errNode = errCol
	}
	return in, errNode
}

// initRowsFromForm 在首次绑定/重置时按 store（Form.initialValues 优先）
// 或 InitialValue/已有 Rows 初始化行。
func (l *FormList) initRowsFromForm(f *Form) {
	prefix := canonFormName(l.Name)
	maxIdx := -1
	for key := range f.store {
		if key == prefix || !formNameContains(prefix, key) {
			continue
		}
		if _, _, ok := parseFormListKey(prefix, key); ok {
			rest := key[len(prefix):]
			end := strings.IndexByte(rest, ']')
			var idx int
			if _, err := fmt.Sscanf(rest[:end+1], "[%d]", &idx); err == nil && idx > maxIdx {
				maxIdx = idx
			}
		}
	}
	if maxIdx >= 0 {
		l.Rows = nil
		l.rowInputs = map[int]map[string]*Input{}
		for idx := 0; idx <= maxIdx; idx++ {
			row := l.newRow(nil)
			for _, fld := range l.RowFields {
				key := l.fieldKey(idx, fld)
				if v, ok := f.store[key]; ok {
					row.Values[fld] = v
				}
			}
			l.Rows = append(l.Rows, row)
		}
		for i, row := range l.Rows {
			for _, fld := range l.RowFields {
				key := l.fieldKey(i, fld)
				if _, ok := f.defaults[key]; !ok {
					f.defaults[key] = row.Values[fld]
				}
			}
		}
		if l.RenderRow != nil {
			for key, val := range f.store {
				if key != prefix && formNameContains(prefix, key) {
					if _, ok := f.defaults[key]; !ok {
						f.defaults[key] = val
					}
				}
			}
		}
		return
	}
	if len(l.Rows) == 0 && len(l.InitialValue) > 0 {
		for _, vals := range l.InitialValue {
			l.Rows = append(l.Rows, l.newRow(vals))
		}
	}
	for i, row := range l.Rows {
		for _, fld := range l.RowFields {
			key := l.fieldKey(i, fld)
			val := row.Values[fld]
			if val == nil {
				val = ""
				row.Values[fld] = val
			}
			f.store[key] = val
			if _, ok := f.defaults[key]; !ok {
				f.defaults[key] = val
			}
		}
	}
}

// Build 实现 ui.Widget。
func (l *FormList) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(l)
	l.ensureState()
	l.buildSeen = true
	th := ctx.ThemeOr()
	f := FormFromContext(ctx)
	if f == nil {
		f = l.Form
	}
	l.boundForm = f
	if f != nil && l.Name != "" {
		f.ensureInit()
		f.initState()
		cname := canonFormName(l.Name)
		f.lists[cname] = l
		if !l.inited || l.lastReset != f.resetGen {
			l.inited = true
			l.lastReset = f.resetGen
			l.initRowsFromForm(f)
		}
	} else if !l.inited {
		l.inited = true
		if len(l.Rows) == 0 && len(l.InitialValue) > 0 {
			for _, vals := range l.InitialValue {
				l.Rows = append(l.Rows, l.newRow(vals))
			}
		}
	}

	if l.RenderRow != nil {
		return l.buildRenderList(ctx, th, f)
	}

	col := scene.Flex(scene.Vertical, th.Space.SM)
	col.SetHit(scene.HitSpec{Label: "form-list"})
	col.SetFillWidth(true)
	l.deletedTaps = l.deletedTaps[:0]

	for i, row := range l.Rows {
		i, row := i, row
		rowNode := scene.Flex(scene.Horizontal, th.Space.SM).SetCrossAlign(scene.CrossCenter)
		var rowErrs []*scene.Node
		for k, fld := range l.RowFields {
			if lbl := l.rowLabel(k, fld); lbl != "" {
				lb := text.LayoutText(lbl, ui.FontOf(th, th.Font.SizeBase), text.Options{})
				lt := scene.Text(scene.TextSpec{Src: lbl, Layout: lb, Color: th.Color.TextMuted})
				rowNode.Add(lt)
			}
			var in *Input
			var errNode *scene.Node
			if f != nil && l.Name != "" {
				in, errNode = l.bindRowField(ctx, f, i, row, fld)
			} else {
				in = l.inputFor(row.Key, fld)
				if v, ok := row.Values[fld]; ok && v != nil {
					s := fmt.Sprint(v)
					if vs, ok := v.(string); ok {
						s = vs
					}
					if in.Value != s {
						in.Value = s
						in.MarkDirty()
					}
				}
				field := fld
				rowRef := row
				in.OnChanged = func(v string) { rowRef.Values[field] = v }
			}
			rowNode.Add(ctx.Build(in))
			if errNode != nil {
				rowErrs = append(rowErrs, errNode)
			}
		}
		del := scene.Text(scene.TextSpec{
			Src: l.DeleteText, Layout: text.LayoutText(l.DeleteText, ui.FontOf(th, th.Font.SizeBase), text.Options{}),
			Color: th.Color.Danger,
		})
		del.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "form-list-remove", Cursor: scene.CursorPointer})
		if ctx.Input != nil {
			idx := i
			g := &ui.GestureDetector{OnTap: func(geom.Point) { l.Remove(idx) }}
			l.deletedTaps = append(l.deletedTaps, g)
			ctx.Input.Set(del, g.Handler())
		}
		rowNode.Add(del)
		rowNode.SetHit(scene.HitSpec{Label: "form-list-row"})
		rowCol := scene.Flex(scene.Vertical, 0)
		rowCol.SetFillWidth(true)
		rowCol.Add(rowNode)
		for _, en := range rowErrs {
			rowCol.Add(en)
		}
		col.Add(rowCol)
	}

	var listErrs, listWarns []string
	if f != nil && l.Name != "" {
		key := canonFormName(l.Name)
		listErrs = f.listErrors[key]
		listWarns = f.listWarnings[key]
	} else {
		listErrs, listWarns = l.Errors, l.Warnings
	}
	if len(listErrs) > 0 || len(listWarns) > 0 {
		col.Add(ctx.Build(FormErrorList{Errors: listErrs, Warnings: listWarns}))
	}

	add := scene.Text(scene.TextSpec{
		Src: l.AddText, Layout: text.LayoutText(l.AddText, ui.FontOf(th, th.Font.SizeBase), text.Options{}),
		Color: th.Color.Primary,
	})
	add.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "form-list-add", Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		g := &ui.GestureDetector{OnTap: func(geom.Point) { l.Add() }}
		ctx.Input.Set(add, g.Handler())
	}
	col.Add(add)
	return col
}

// buildRenderList 渲染自定义行/页脚（antd Form.List render-prop 等价）。
func (l *FormList) buildRenderList(ctx *ui.BuildContext, th *theme.Data, f *Form) *scene.Node {
	_ = th
	col := scene.Flex(scene.Vertical, 0)
	col.SetHit(scene.HitSpec{Label: "form-list"})
	col.SetFillWidth(true)
	l.deletedTaps = l.deletedTaps[:0]

	var listErrs, listWarns []string
	if f != nil && l.Name != "" {
		key := canonFormName(l.Name)
		listErrs = f.listErrors[key]
		listWarns = f.listWarnings[key]
	} else {
		listErrs, listWarns = l.Errors, l.Warnings
	}
	ops := FormListOps{Add: l.Add, AddWith: l.AddWith, Remove: l.Remove, Move: l.Move}
	cctx := ctx
	if f != nil && FormFromContext(ctx) == nil {
		cctx = withFormInherited(ctx, inheritedPair{key: formCtxKey{}, val: f})
	}
	for i, row := range l.Rows {
		rcx := &FormListRenderCtx{
			Index: i, Count: len(l.Rows), Row: row,
			Field:    FormListField{Key: row.Key, Index: i, Name: strconv.Itoa(i)},
			Errors:   listErrs,
			Warnings: listWarns,
			Ops:      ops,
		}
		w := l.RenderRow(rcx)
		if w == nil {
			continue
		}
		if n := cctx.Build(w); n != nil {
			col.Add(n)
		}
	}
	if l.RenderFooter != nil {
		fcx := &FormListRenderCtx{
			Index: -1, Count: len(l.Rows),
			Errors: listErrs, Warnings: listWarns, Ops: ops,
		}
		if w := l.RenderFooter(fcx); w != nil {
			if n := cctx.Build(w); n != nil {
				col.Add(n)
			}
		}
	} else if len(listErrs) > 0 || len(listWarns) > 0 {
		col.Add(cctx.Build(FormErrorList{Errors: listErrs, Warnings: listWarns}))
	}
	return col
}
