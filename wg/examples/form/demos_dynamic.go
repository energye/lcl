package main

import (
	"fmt"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── dynamic-form-item 动态增删表单项 ──────────────────────────────────

var (
	dynItemForm   = widgets.NewForm()
	dynItemList   = widgets.NewFormList("names")
	dynItemInputs = map[int]*widgets.Input{}
	dynItemAdd    = &widgets.Button{Text: "Add field", Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: "dyn-item-add"}
	dynItemAddHead = &widgets.Button{Text: "Add field at head", Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: "dyn-item-add-head"}
	dynItemSubmit = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "dyn-item-submit"}
	dynItemStat   = doc.NewStatusLabel("dyn-item-status", "填写后提交")
)

func init() {
	dynItemForm.Name = "dynamic_form_item"
	dynItemForm.WrapperCol = widgets.FormCol{Span: 20, Offset: 4}
	dynItemForm.Items = []widgets.FormItem{
		{WrapperCol: widgets.FormCol{Span: 24}, Child: dynItemList},
		{Child: dynItemSubmit},
	}
	dynItemList.Rules = []widgets.FormListRule{{
		Validator: func(rows []map[string]any) string {
			if len(rows) < 2 {
				return "At least 2 passengers"
			}
			return ""
		},
	}}
	dynItemList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		in := dynItemInputs[row.Key]
		if in == nil {
			in = &widgets.Input{Placeholder: "passenger name", Width: 300, HitLabel: "dyn-item-input"}
			dynItemInputs[row.Key] = in
		}
		items := []ui.Widget{
			labelCell(func() string {
				if i == 0 {
					return "Passengers:"
				}
				return ""
			}(), 100),
			&widgets.FormItem{
				Name: fmt.Sprintf("names[%d]", i), AutoWidth: true, ReserveHelp: true,
				ValidateTrigger: []string{"onChange", "onBlur"},
				Rules:           []widgets.FormRule{{Required: true, Whitespace: true, Message: "Please input passenger's name or delete this field."}},
				Child:           in,
			},
		}
		if rcx.Count > 1 {
			idx := i
			items = append(items, topPadWidget{top: 4, child: &iconButton{Icon: "minus-circle", Size: 24,
				Hit: "dyn-item-remove", OnTap: func() { dynItemList.Remove(idx) }}})
		}
		rowUI := &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignFlexStart, Children: items}
		return rowUI
	}
	dynItemList.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		col := vbox(8,
			&widthBox{width: 300, child: dynItemAdd},
			&widthBox{width: 300, child: dynItemAddHead},
		)
		if len(rcx.Errors) > 0 || len(rcx.Warnings) > 0 {
			col.Children = append(col.Children, widgets.FormErrorList{Errors: rcx.Errors, Warnings: rcx.Warnings})
		}
		return col
	}
	dynItemForm.OnFinish = func(values map[string]any) {
		statusJSON(dynItemStat, "Received values of form:", values)
	}
	dynItemForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		dynItemStat.SetText("Failed:" + compactJSON(info.Values))
	}
	dynItemAdd.OnClick = func() { dynItemList.Add() }
	dynItemAddHead.OnClick = func() {
		dynItemList.AddWith(map[string]any{"": "The head item"}, 0)
	}
	dynItemSubmit.OnClick = func() { dynItemForm.Submit() }
}

// ── dynamic-form-items 动态增删行（嵌套字段）──────────────────────────

var (
	dynItemsForm   = widgets.NewForm()
	dynItemsList   = widgets.NewFormList("users")
	dynItemsInputs = map[string]*widgets.Input{}
	dynItemsAdd    = &widgets.Button{Text: "Add field", Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: "dyn-items-add"}
	dynItemsSubmit = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "dyn-items-submit"}
	dynItemsStat   = doc.NewStatusLabel("dyn-items-status", "填写后提交")
)

func listInput(pool map[string]*widgets.Input, key, placeholder, hit string, w float32) *widgets.Input {
	in := pool[key]
	if in == nil {
		in = &widgets.Input{Placeholder: placeholder, Width: w, HitLabel: hit}
		pool[key] = in
	}
	return in
}

func init() {
	dynItemsForm.Name = "dynamic_form_nest_item"
	dynItemsForm.Items = []widgets.FormItem{
		{Child: dynItemsList},
		{Child: dynItemsSubmit},
	}
	dynItemsList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		first := listInput(dynItemsInputs, fmt.Sprintf("%d|first", row.Key), "First Name", "dyn-items-first", 160)
		last := listInput(dynItemsInputs, fmt.Sprintf("%d|last", row.Key), "Last Name", "dyn-items-last", 160)
		items := []ui.Widget{
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].first", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true, Message: "Missing first name"}}, Child: first},
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].last", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true, Message: "Missing last name"}}, Child: last},
			topPadWidget{top: 4, child: &iconButton{Icon: "minus-circle", Size: 24,
				Hit: "dyn-items-remove", OnTap: func() { dynItemsList.Remove(i) }}},
		}
		return withMB(8, &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignFlexStart, Children: items})
	}
	dynItemsList.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		return dynItemsAdd
	}
	dynItemsForm.OnFinish = func(values map[string]any) {
		statusJSON(dynItemsStat, "Received values of form:", values)
	}
	dynItemsForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		dynItemsStat.SetText("Failed:" + compactJSON(info.Values))
	}
	dynItemsAdd.OnClick = func() { dynItemsList.Add() }
	dynItemsSubmit.OnClick = func() { dynItemsForm.Submit() }
}

// ── dynamic-form-items-no-style 嵌套 noStyle 动态表单 ───────────────────

var (
	noStyleForm   = widgets.NewForm()
	noStyleList   = widgets.NewFormList("users")
	noStyleInputs = map[string]*widgets.Input{}
	noStyleAdd    = &widgets.Button{Text: "Add field", Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: "no-style-add"}
	noStyleSubmit = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "no-style-submit"}
	noStyleStat   = doc.NewStatusLabel("no-style-status", "填写后提交")
)

func init() {
	noStyleForm.Name = "dynamic_form_no_style"
	noStyleForm.Items = []widgets.FormItem{
		{Label: "Users", Child: noStyleList},
		{Child: noStyleSubmit},
	}
	noStyleList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		last := listInput(noStyleInputs, fmt.Sprintf("%d|last", row.Key), "Last Name", "no-style-last", 160)
		first := listInput(noStyleInputs, fmt.Sprintf("%d|first", row.Key), "First Name", "no-style-first", 160)
		items := []ui.Widget{
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].lastName", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true}}, Child: last},
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].firstName", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true}}, Child: first},
			topPadWidget{top: 4, child: &iconButton{Icon: "minus-circle", Size: 24,
				Hit: "no-style-remove", OnTap: func() { noStyleList.Remove(i) }}},
		}
		return withMB(16, &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignFlexStart, Children: items})
	}
	noStyleList.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget { return noStyleAdd }
	noStyleForm.OnFinish = func(values map[string]any) {
		statusJSON(noStyleStat, "Received values of form:", values)
	}
	noStyleForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		noStyleStat.SetText("Failed:" + compactJSON(info.Values))
	}
	noStyleAdd.OnClick = func() { noStyleList.Add() }
	noStyleSubmit.OnClick = func() { noStyleForm.Submit() }
}

// ── dynamic-form-items-complex 嵌套 Form.List ──────────────────────────

var (
	complexForm   = widgets.NewForm()
	complexList   = widgets.NewFormList("items")
	complexSubs   = map[int]*widgets.FormList{}
	complexInputs = map[string]*widgets.Input{}
)

type complexJSONView struct{}

func (complexJSONView) Build(ctx *ui.BuildContext) *scene.Node {
	flat := complexForm.GetFieldsValue()
	var root any = nestedValues(flat)
	m, _ := root.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	// Form.List 存在空行时补齐数组长度（与 antd getFieldsValue 一致）
	items, _ := m["items"].([]any)
	for len(items) < complexList.Len() {
		items = append(items, map[string]any{})
	}
	if complexList.Len() > 0 || len(items) > 0 {
		m["items"] = items
	}
	p := &preJSON{Text: prettyJSON(m), Label: "complex-json"}
	return p.Build(ctx)
}

func complexSubList(outer *widgets.FormListRow, outerIdx int) *widgets.FormList {
	l := complexSubs[outer.Key]
	if l == nil {
		l = widgets.NewFormList("")
		l.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
			j, row := rcx.Index, rcx.Row
			// 动态读取外层列表当前索引，保证外层增删后字段路径仍正确。
			outerName := l.Name
			first := listInput(complexInputs, fmt.Sprintf("%s|%d|first", outerName, row.Key), "first", "complex-first", 140)
			second := listInput(complexInputs, fmt.Sprintf("%s|%d|second", outerName, row.Key), "second", "complex-second", 140)
			items := []ui.Widget{
				&widgets.FormItem{Name: fmt.Sprintf("%s[%d].first", outerName, j), AutoWidth: true, ReserveHelp: true, Child: first},
				&widgets.FormItem{Name: fmt.Sprintf("%s[%d].second", outerName, j), AutoWidth: true, ReserveHelp: true, Child: second},
				&iconButton{Icon: "close", Size: 14, Hit: "complex-sub-close", OnTap: func() { l.Remove(j) }},
			}
			return withMB(16, &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignFlexStart, Children: items})
		}
		l.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget {
			return &widgets.Button{Text: "+ Add Sub Item", Type: widgets.TypeDashed, Block: true,
				HitLabel: "complex-add-sub", OnClick: func() { l.Add() }}
		}
		complexSubs[outer.Key] = l
	}
	l.Name = fmt.Sprintf("%s[%d].list", complexList.Name, outerIdx)
	return l
}

func init() {
	complexForm.Name = "dynamic_form_complex"
	complexForm.LabelCol = widgets.FormCol{Span: 6}
	complexForm.WrapperCol = widgets.FormCol{Span: 18}
	complexForm.Items = []widgets.FormItem{
		{WrapperCol: widgets.FormCol{Span: 24}, Child: complexList},
	}
	complexList.InitialValue = []map[string]any{{}}
	complexList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		nameIn := listInput(complexInputs, fmt.Sprintf("item|%d|name", row.Key), "", "complex-name-input", 200)
		sub := complexSubList(row, i)
		title := hboxBetween(
			widgets.Label{Text: fmt.Sprintf("Item %d", i+1)},
			&iconButton{Icon: "close", Size: 14, Hit: "complex-close", OnTap: func() { complexList.Remove(i) }},
		)
		content := vbox(0,
			&widgets.FormItem{Name: fmt.Sprintf("items[%d].name", i), Label: "Name", Child: nameIn},
			&widgets.FormItem{Label: "List", Child: sub},
		)
		card := &widgets.Card{Title: title, Content: content,
			Padding: geom.InLTRB(12, 8, 12, 12)}
		return withMB(16, card)
	}
	complexList.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		addBtn := &widgets.Button{Text: "+ Add Item", Type: widgets.TypeDashed, Block: true,
			HitLabel: "complex-add-item", OnClick: func() { complexList.Add() }}
		return vbox(16, addBtn, complexJSONView{})
	}
}

// ── dynamic-form-items-drag-sorting 拖拽排序 ───────────────────────────

var (
	dragForm       = widgets.NewForm()
	dragList       = widgets.NewFormList("users")
	dragInputs     = map[string]*widgets.Input{}
	dragAdd        = &widgets.Button{Text: "Add field", Type: widgets.TypeDashed, Block: true,
		Icon: &widgets.Icon{Name: "plus", Size: 12}, HitLabel: "drag-add"}
	dragSubmit     = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "drag-submit"}
	dragStat       = doc.NewStatusLabel("drag-status", "填写后提交")
	dragFromIndex  = -1
	dragStartY     = float32(0)
	dragMoved      = false
	dragRowStride  = float32(64)
)

type dragHandleWidget struct {
	Index int
	Hit   string
}

func (h *dragHandleWidget) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	box := scene.Box(scene.BoxSpec{}).SetSize2(24, 24)
	ic := ctx.Build(&widgets.Icon{Name: "holder", Size: 14, Color: th.Color.Text})
	if ic != nil {
		ic.SetPositionKeepSize(true)
		ic.SetStackPosition(geom.Pt(5, 5))
		box.Add(ic)
	}
	box.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: h.Hit, Cursor: scene.CursorMove})
	if ctx.Input != nil {
		from := h.Index
		ctx.Input.Set(box, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			switch ev.Kind {
			case input.PointerDown:
				dragFromIndex = from
				dragStartY = ev.PosRoot.Y
				dragMoved = false
				return true
			case input.PointerMove:
				if dragFromIndex >= 0 {
					if d := ev.PosRoot.Y - dragStartY; d > 3 || d < -3 {
						dragMoved = true
					}
					return true
				}
			case input.PointerUp:
				if dragFromIndex >= 0 {
					fromIdx := dragFromIndex
					moved := dragMoved
					delta := ev.PosRoot.Y - dragStartY
					dragFromIndex = -1
					if moved {
						step := float32(dragRowStride)
						to := fromIdx + int(delta/step+map[bool]float32{true: 0.5, false: -0.5}[delta >= 0])
						if to < 0 {
							to = 0
						}
						if to >= dragList.Len() {
							to = dragList.Len() - 1
						}
						if to != fromIdx {
							dragList.Move(fromIdx, to)
						}
					}
					return true
				}
			case input.PointerCancel:
				dragFromIndex = -1
			}
			return false
		}})
	}
	return box
}

func init() {
	dragForm.Name = "dynamic_form_draggable_item"
	dragForm.Items = []widgets.FormItem{
		{Child: dragList},
		{Child: dragSubmit},
	}
	dragList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		first := listInput(dragInputs, fmt.Sprintf("%d|first", row.Key), "First Name", "drag-first", 160)
		last := listInput(dragInputs, fmt.Sprintf("%d|last", row.Key), "Last Name", "drag-last", 160)
		items := []ui.Widget{
			topPadWidget{top: 4, child: &dragHandleWidget{Index: i, Hit: "drag-handle"}},
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].first", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true, Message: "Missing first name"}}, Child: first},
			&widgets.FormItem{Name: fmt.Sprintf("users[%d].last", i), AutoWidth: true, ReserveHelp: true,
				Rules: []widgets.FormRule{{Required: true, Message: "Missing last name"}}, Child: last},
			topPadWidget{top: 4, child: &iconButton{Icon: "minus-circle", Size: 24,
				Hit: "drag-remove", OnTap: func() { dragList.Remove(i) }}},
		}
		return withMB(8, &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignFlexStart, Children: items})
	}
	dragList.RenderFooter = func(rcx *widgets.FormListRenderCtx) ui.Widget { return dragAdd }
	dragForm.OnFinish = func(values map[string]any) {
		statusJSON(dragStat, "Received values of form:", values)
	}
	dragForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		dragStat.SetText("Failed:" + compactJSON(info.Values))
	}
	dragAdd.OnClick = func() { dragList.Add() }
	dragSubmit.OnClick = func() { dragForm.Submit() }
}

// ── ref-item 表单 ref 聚焦 ─────────────────────────────────────────────

var (
	refForm    = widgets.NewForm()
	refList    = widgets.NewFormList("list")
	refInputs  = map[int]*widgets.Input{}
	refTestIn  = &widgets.Input{HitLabel: "ref-test"}
	refCtx     *ui.BuildContext
	refFocusA  = &widgets.Button{Text: "Focus Form.Item", HitLabel: "ref-focus-item"}
	refFocusB  = &widgets.Button{Text: "Focus Form.List", HitLabel: "ref-focus-list"}
	refStat    = doc.NewStatusLabel("ref-status", "")
)

func focusFormInput(name string) {
	inst := refForm.GetFieldInstance(name)
	in, ok := inst.(*widgets.Input)
	if !ok || in == nil {
		refStat.SetText("no instance: " + name)
		return
	}
	if refCtx != nil && refCtx.Focus != nil {
		refCtx.Focus.Focus(in.FocusNode())
	}
	in.MarkDirty()
	refStat.SetText("focused: " + name)
}

func init() {
	refForm.InitialValues = map[string]any{"list": []any{"light"}}
	refForm.Items = []widgets.FormItem{
		{Name: "test", Label: "test", Child: refTestIn},
		{Child: refList},
		{Child: hbox(8, refFocusA, refFocusB)},
	}
	refList.InitialValue = []map[string]any{{"": "light"}}
	refList.RenderRow = func(rcx *widgets.FormListRenderCtx) ui.Widget {
		i, row := rcx.Index, rcx.Row
		in := listInput(refInputsFor(), fmt.Sprintf("%d", row.Key), "", "ref-list-input", 200)
		initVal := row.Values[""]
		return &widgets.FormItem{Name: fmt.Sprintf("list[%d]", i), InitialValue: initVal, Child: in}
	}
	refFocusA.OnClick = func() { focusFormInput("test") }
	refFocusB.OnClick = func() { focusFormInput("list[0]") }
}

func refInputsFor() map[string]*widgets.Input {
	if refRefPool == nil {
		refRefPool = map[string]*widgets.Input{}
	}
	return refRefPool
}

var refRefPool map[string]*widgets.Input
