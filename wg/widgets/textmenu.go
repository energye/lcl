package widgets

import (
	"fmt"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TextMenuItem 是文本输入右键菜单项（Enabled=false 置灰且不可点）。
type TextMenuItem struct {
	Key     string
	Label   string
	Enabled bool
	Action  func()
}

// textContextMenu 是输入控件（Input/TextArea）共用的右键菜单。
//
// 定位于**光标点**（overlay.PointAnchor）：右键先按点击落点更新光标，
// 再在根坐标处弹出面板；项启用态由可编辑/选区/剪贴板事实决定
// （剪切/粘贴看可编辑，剪切/复制看选区，粘贴另看剪贴板）。
type textContextMenu struct {
	handle   overlay.Handle
	rows     []*textMenuRow
	hover    int
	ctx      *ui.BuildContext
	panelCtx *ui.BuildContext
}

type textMenuRow struct {
	label   string
	enabled bool
	action  func()
}

// Open 在根坐标 p 处打开菜单（已打开时先关旧的）。
func (m *textContextMenu) Open(ctx *ui.BuildContext, p geom.Point, items []TextMenuItem) {
	if ctx == nil || ctx.Overlay == nil || len(items) == 0 {
		return
	}
	if m.handle != 0 {
		ctx.Overlay.Close(m.handle)
		m.handle = 0
	}
	m.rows = m.rows[:0]
	for _, it := range items {
		m.rows = append(m.rows, &textMenuRow{label: it.Label, enabled: it.Enabled, action: it.Action})
	}
	m.hover = -1
	m.ctx = ctx
	m.panelCtx = nil
	m.handle = ctx.Overlay.Show(overlay.Entry{
		Band:      theme.BandPopup,
		Anchor:    overlay.PointAnchor(p),
		Placement: overlay.PlacementBottomStart,
		Size:      geom.Size{W: textMenuWidth, H: 0},
		Dismiss:   overlay.DismissOutsideClick | overlay.DismissEsc,
		Tag:       "text-menu",
		OnClose: func() {
			m.handle = 0
			m.hover = -1
			m.panelCtx = nil
		},
		BuildCtx: func(oc any) *scene.Node {
			sc := ui.OverlayCtx(oc, ctx)
			m.panelCtx = sc
			return m.build(sc)
		},
	})
	if m.handle == 0 {
		m.panelCtx = nil
	}
}

// Close 关闭菜单（未打开时 no-op）。
func (m *textContextMenu) Close(ctx *ui.BuildContext) {
	if m.handle == 0 || ctx == nil || ctx.Overlay == nil {
		return
	}
	ctx.Overlay.Close(m.handle)
	m.handle = 0
	m.panelCtx = nil
	m.hover = -1
}

const textMenuWidth = 132

// build 构造菜单面板（风对齐 antd Dropdown：圆角 8、阴影、行高 28）。
func (m *textContextMenu) build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	font := text.DefaultFont(14)
	col := scene.Flex(scene.Vertical, 0)
	col.SetPadding(geom.InLTRB(4, 4, 4, 4))
	for i := range m.rows {
		i := i
		r := m.rows[i]
		rowBox := scene.BoxSpec{Radius: 4}
		if i == m.hover && r.enabled {
			rowBox.Fill = scene.Solid(th.Color.SurfaceActive)
		}
		n := scene.Box(rowBox)
		n.SetKey(fmt.Sprintf("textmenu|%p|%d", m, i))
		n.SetPadding(geom.InLTRB(8, 5, 8, 5))
		color := th.Color.Text
		if !r.enabled {
			color = th.Color.TextPlaceholder // antd disabled text rgba(0,0,0,.25)
		}
		lay := text.LayoutText(r.label, font, text.Options{})
		n.Add(scene.Text(scene.TextSpec{
			Src: r.label, Layout: lay, Color: color, LayoutFont: font,
			MaxWidth: textMenuWidth - 16, LayoutW: textMenuWidth - 16,
		}))
		n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "text-menu-item",
			Cursor: scene.CursorPointer, Disabled: !r.enabled})
		if ctx.Input != nil {
			ctx.Input.Set(n, input.Handler{
				Enter: func(*input.PointerEvent) {
					if m.hover == i {
						return
					}
					m.hover = i
					m.refreshSlot()
				},
				Leave: func(*input.PointerEvent) {
					if m.hover != i {
						return
					}
					m.hover = -1
					m.refreshSlot()
				},
				Pointer: func(ev *input.PointerEvent) bool {
					if !ev.Down() || !r.enabled {
						return false
					}
					m.Close(ctx)
					if r.action != nil {
						r.action()
					}
					return true
				},
			})
		}
		col.Add(n)
	}
	panel := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(th.Color.Surface),
		Border: scene.Stroke(th.Color.Border, 1),
		Radius: 8,
		Shadow: &scene.ShadowSpec{Dy: 6, Blur: 16, Color: geom.RGBAa(0, 0, 0, 20)},
	}, col)
	panel.SetWidth(textMenuWidth)
	return panel
}

// refreshSlot 悬停态变化：槽位宿主只重建浮层 Slot，独立单测退回 Refresh。
func (m *textContextMenu) refreshSlot() {
	if m.panelCtx != nil && m.panelCtx.InSlot() {
		m.panelCtx.RefreshSlot()
		return
	}
	if m.ctx != nil && m.ctx.Overlay != nil && m.handle != 0 {
		m.ctx.Overlay.Refresh(m.handle)
	}
}

// textMenuItems 由编辑事实生成标准四项（剪切/复制/粘贴/全选）。
func textMenuItems(e *input.TextEditor, readOnly bool) []TextMenuItem {
	hasSel := !e.Selection().IsEmpty()
	editable := !readOnly
	busy := !e.Composing().IsEmpty() // 组合期编辑权归输入法：编辑项禁用
	return []TextMenuItem{
		{Key: "cut", Label: "剪切", Enabled: editable && hasSel && !busy, Action: func() { e.Cut() }},
		{Key: "copy", Label: "复制", Enabled: hasSel, Action: func() { e.Copy() }},
		{Key: "paste", Label: "粘贴", Enabled: editable && !busy && e.CanPaste(), Action: func() { e.Paste() }},
		{Key: "select-all", Label: "全选", Enabled: true, Action: func() { e.SelectAll() }},
	}
}

// textClausesEqual 比较两段场景组合分段（顺序敏感）。
func textClausesEqual(a, b []scene.TextClause) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
