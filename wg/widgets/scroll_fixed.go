package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// registerLayoutHook 登记布局落定结算（每帧布局后执行；重建时重登记）。
func (s *Scroll) registerLayoutHook(ctx *ui.BuildContext) {
	if ctx != nil && ctx.AfterLayout != nil {
		ctx.AfterLayout(s, s.onAfterLayout)
	}
}

func (s *Scroll) onAfterLayout() {
	s.syncExtents()
	s.settleFixed()
}

// syncExtents 每帧布局后按实时内容尺寸刷新滚动量程（Max/Viewport/滑块比例）。
//
// Build 期算出的 max 只是构建时内容高度；后续子槽位/卡片内容变高（如动态
// Form.List 增行、示例卡增高）不会重建 Scroll 根组件，滚轮与滑块会继续按旧
// 量程钳制，页面滚不到新增内容（真窗 audit 末页目标"不可见"根因）。轮子
// 与 ScrollTo 都读 bar.Max，因此这里同步更新即同时生效。
func (s *Scroll) syncExtents() {
	if s.Axis == scene.Both {
		if s.view == nil || s.viewX == nil {
			return
		}
		csH := s.view.ScrollContentSize().H
		vpH := s.view.Size().H
		if vpH <= 0 {
			vpH = s.Height
		}
		maxV := csH - vpH
		if maxV < 0 {
			maxV = 0
		}
		csW := s.viewX.ScrollContentSize().W
		vpW := s.viewX.Size().W
		if vpW <= 0 {
			vpW = s.Width
		}
		maxH := csW - vpW
		if maxH < 0 {
			maxH = 0
		}
		if s.Offset > maxV {
			s.Offset = maxV
			s.view.SetScrollOffset(maxV)
		}
		if s.bar != nil {
			s.bar.UpdateExtent(maxV, vpH, s.Offset)
		}
		if s.OffsetX > maxH {
			s.OffsetX = maxH
			s.viewX.SetScrollOffset(maxH)
		}
		if s.barX != nil {
			s.barX.UpdateExtent(maxH, vpW, s.OffsetX)
		}
		return
	}
	if s.view == nil {
		return
	}
	cs := s.view.ScrollContentSize()
	vp := s.view.Size()
	var max, view, val float32
	if s.Axis == scene.Vertical {
		max, view, val = cs.H-vp.H, vp.H, s.Offset
	} else {
		max, view, val = cs.W-vp.W, vp.W, s.Offset
	}
	if max < 0 {
		max = 0
	}
	if val > max {
		val = max
		if s.Offset != val {
			s.Offset = val
			s.view.SetScrollOffset(val)
		}
	}
	if s.bar != nil {
		s.bar.UpdateExtent(max, view, val)
	}
}

// buildFixedLayer 组装固定层：内容节点脱离文档流、按自然尺寸排版，
// 初始隐藏（落位由 settleFixed 在布局后完成）。无固定内容返回 nil。
func (s *Scroll) buildFixedLayer() *scene.Node {
	if len(s.fixedItems) == 0 {
		s.fixedLayer = nil
		return nil
	}
	layer := scene.Stack().SetPositionKeepSize(true).SetStackPosition(geom.Pt(0, 0))
	layer.SetScrollFixed(true) // 纯滚动 blit 后按固定项矩形重画
	for i := range s.fixedItems {
		c := s.fixedItems[i].Content
		if c == nil {
			continue
		}
		c.SetPositionKeepSize(true) // 按自身期望尺寸（Unbounded），不被层尺寸钳制
		c.SetStackPosition(geom.Pt(0, 0))
		if s.fixedItems[i].Pin == nil {
			c.SetVisible(false) // Affix 固定内容由结算显示；贴边项可见性自管
		}
		layer.Add(c)
		// 新节点沿用旧“落位备忘”会跳过 SetStackPositionPaint（重建后
		// 停在 0,0）——按节点换代失效，只保留水平锚点 fixedX。
		if s.fixedItems[i].Key != nil {
			delete(s.fixedPos, s.fixedItems[i].Key)
		}
	}
	s.fixedLayer = layer
	return layer
}

// scrollViewport 返回固定判定的视口节点：Both 模式取外层横向视口
// （可见区域），单轴取自身。
func (s *Scroll) scrollViewport() *scene.Node {
	if s.Axis == scene.Both && s.viewX != nil {
		return s.viewX
	}
	return s.view
}

// settleFixed 结算全部固定项（布局落定后调用）。
//
// 判定照抄 antd getFixedTop/getFixedBottom：
//
//	顶部：占位视口顶 < 视口顶 + offsetTop
//	底部：占位视口底 > 视口底 - offsetBottom
//
// 双阈值都未设时顶部按 0；只设底部时顶部不判定；顶部优先。
// 翻转仅回调一次；固定项用 paint-only 落位（垂直滚动不产生布局脏）。
func (s *Scroll) settleFixed() {
	if len(s.fixedItems) == 0 {
		return
	}
	vpNode := s.scrollViewport()
	layer := s.fixedLayer
	if layer == nil {
		// 子槽位局部重建后首次出现固定内容：按需建层并挂到滚动栈。
		for i := range s.fixedItems {
			if s.fixedItems[i].Content != nil {
				if l := s.buildFixedLayer(); l != nil {
					if s.stackNode != nil {
						s.stackNode.Add(l)
					}
					layer = l
				}
				break
			}
		}
	}
	if vpNode == nil || layer == nil {
		return
	}
	// 同步固定内容节点（局部重建后 Content 会换新节点；旧节点摘除）。
	active := make(map[*scene.Node]bool, len(s.fixedItems))
	for i := range s.fixedItems {
		it := &s.fixedItems[i]
		c := it.Content
		if c == nil {
			continue
		}
		active[c] = true
		if c.Parent() != layer {
			c.SetPositionKeepSize(true)
			c.SetStackPosition(geom.Pt(0, 0))
			if it.Pin == nil {
				c.SetVisible(false)
			}
			layer.Add(c)
			if it.Pin != nil {
				// 局部重建换入的新贴边节点在本帧布局之后才进层：立即按无界
				// 约束排一次，否则首帧 Size=0 会落位到视口外（一帧消失）。
				c.Layout(scene.Unbounded())
			}
			if it.Key != nil {
				delete(s.fixedPos, it.Key)
			}
		}
	}
	for _, ch := range append([]*scene.Node(nil), layer.Children()...) {
		if !active[ch] {
			layer.Remove(ch)
		}
	}
	vp := vpNode.BoundsInRoot()
	// 层原点用 AbsOrigin：新建层首帧尺寸还是 0，BoundsInRoot 会返回空矩形
	// 把原点算成 (0,0)，落位多出祖先 padding（一帧后自纠的跳动）。
	lr := layer.AbsOrigin()
	layer.SetFixedSizePaint(vp.W(), vp.H())
	for i := range s.fixedItems {
		it := &s.fixedItems[i]
		if it.Pin != nil {
			c := it.Content
			if c == nil {
				continue
			}
			sz := c.Size()
			pos := geom.Pt(
				vp.Max.X-it.Pin.InsetEnd-sz.W-lr.X,
				vp.Max.Y-it.Pin.InsetBottom-sz.H-lr.Y,
			)
			key := it.Key
			if key == nil {
				key = c
			}
			if s.fixedPos == nil {
				s.fixedPos = map[any]geom.Point{}
			}
			moved := true
			if last, ok := s.fixedPos[key]; ok && last == pos {
				moved = false
			}
			s.fixedPos[key] = pos
			if moved {
				c.SetStackPositionPaint(pos)
			}
			continue
		}
		if it.Placeholder == nil {
			continue
		}
		ph := it.Placeholder.BoundsInRoot()
		top, bottom := it.OffsetTop, it.OffsetBottom
		if top == nil && bottom == nil {
			zero := float32(0)
			top = &zero
		}
		wantTop := top != nil && ph.Min.Y < vp.Min.Y+*top
		wantBottom := !wantTop && bottom != nil && ph.Max.Y > vp.Max.Y-*bottom
		want := wantTop || wantBottom
		was := it.Affixed
		if want != was {
			it.Affixed = want
			if it.OnChange != nil {
				it.OnChange(want)
			}
		}
		if it.Content == nil {
			continue // 只监听激活（未固定态）：由组件重建后提供固定内容
		}
		if !want {
			it.Content.SetVisible(false)
			if it.Key != nil {
				delete(s.fixedX, it.Key)
				delete(s.fixedPos, it.Key)
			}
			continue
		}
		x := ph.Min.X - lr.X
		if it.Key != nil {
			if ax, ok := s.fixedX[it.Key]; ok && was {
				x = ax // 进入固定时的水平锚点（官方 fixed 无 left）
			} else {
				if s.fixedX == nil {
					s.fixedX = map[any]float32{}
				}
				s.fixedX[it.Key] = x
			}
		}
		var y float32
		if wantTop {
			y = vp.Min.Y + *top - lr.Y
			if it.Bound != nil {
				// CSS position:sticky 包含块约束：贴顶但不得越过容器底边。
				if maxY := it.Bound.BoundsInRoot().Max.Y - it.Content.Size().H - lr.Y; y > maxY {
					y = maxY
				}
			}
		} else {
			y = vp.Max.Y - *bottom - it.Content.Size().H - lr.Y
		}
		pos := geom.Pt(x, y)
		moved := true
		if it.Key != nil {
			if s.fixedPos == nil {
				s.fixedPos = map[any]geom.Point{}
			}
			if last, ok := s.fixedPos[it.Key]; ok && last == pos {
				moved = false
			}
			s.fixedPos[it.Key] = pos
		}
		if moved {
			it.Content.SetStackPositionPaint(pos)
		}
		it.Content.SetVisible(true)
	}
}
