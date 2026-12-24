package scene

import (
	"math"

	"github.com/energye/lcl/wg/geom"
)

// 伤害矩形集合的规模上限。
//
// 多矩形伤害必须在"精确保留不相邻脏区"与"碎片不爆炸"之间收口：
// 超过上限时按最小增量合并最近的一对（保守扩成外包，不漏像素）。
const (
	maxDamageRects     = 24
	maxNodeDamageRects = 16
)

type damageSet struct {
	rects []geom.Rect
	limit int
}

func (s *damageSet) add(r geom.Rect) {
	if r.IsEmpty() {
		return
	}
	for _, old := range s.rects {
		if old == r {
			return
		}
	}
	for i := 0; i < len(s.rects); i++ {
		if m, ok := mergeDamageRect(s.rects[i], r); ok {
			s.rects[i] = m
			s.normalize()
			return
		}
	}
	s.rects = append(s.rects, r)
	s.limitTo()
}

func (s *damageSet) normalize() {
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(s.rects); i++ {
			for j := i + 1; j < len(s.rects); j++ {
				if m, ok := mergeDamageRect(s.rects[i], s.rects[j]); ok {
					s.rects[i] = m
					s.rects = append(s.rects[:j], s.rects[j+1:]...)
					changed = true
					j--
				}
			}
		}
	}
}

func (s *damageSet) limitTo() {
	lim := s.limit
	if lim <= 0 {
		lim = maxDamageRects
	}
	for len(s.rects) > lim {
		bi, bj := 0, 1
		best := float32(math.MaxFloat32)
		for i := 0; i < len(s.rects); i++ {
			ai := s.rects[i].W() * s.rects[i].H()
			for j := i + 1; j < len(s.rects); j++ {
				u := s.rects[i].Union(s.rects[j])
				extra := u.W()*u.H() - ai - s.rects[j].W()*s.rects[j].H()
				if extra < best {
					best = extra
					bi, bj = i, j
				}
			}
		}
		m := s.rects[bi].Union(s.rects[bj])
		s.rects[bi] = m
		s.rects = append(s.rects[:bj], s.rects[bj+1:]...)
		s.normalize()
	}
}

// mergeDamageRect 只做不增加面积（包含）或带状相接（精确并集）的合并。
// 对角重叠等保守并成外包会多画，只在超过上限压缩时才使用。
func mergeDamageRect(a, b geom.Rect) (geom.Rect, bool) {
	if a.ContainsRect(b) {
		return a, true
	}
	if b.ContainsRect(a) {
		return b, true
	}
	u := a.Union(b)
	if a.Min.Y == b.Min.Y && a.Max.Y == b.Max.Y && a.Max.X >= b.Min.X && b.Max.X >= a.Min.X {
		return u, true
	}
	if a.Min.X == b.Min.X && a.Max.X == b.Max.X && a.Max.Y >= b.Min.Y && b.Max.Y >= a.Min.Y {
		return u, true
	}
	return geom.ZeroRect, false
}

func appendDamageRect(list *[]geom.Rect, r geom.Rect) {
	if r.IsEmpty() {
		return
	}
	set := damageSet{rects: *list, limit: maxNodeDamageRects}
	set.add(r)
	set.limitTo()
	*list = set.rects
}

// SelfDamageBoundsInRoot 返回节点自身视觉变化的根空间伤害范围。
//
// 需要离屏层的组节点（透明度/裁剪/滤镜/变换等）输出覆盖整棵子树，
// 自身属性变化必须按子树范围记账（子节点阴影/越界内容不外泄遗漏）。
func (n *Node) SelfDamageBoundsInRoot() geom.Rect {
	if n == nil || !n.laidOut || n.size.W <= 0 || n.size.H <= 0 {
		return geom.ZeroRect
	}
	if n.NeedsLayer() {
		return n.SubtreePaintBoundsInRoot()
	}
	return n.PaintBoundsInRoot()
}

// recordPaintDamage 在样式/几何属性变更前记录旧绘制范围。
func (n *Node) recordPaintDamage() {
	if n == nil || !n.visible || !n.laidOut || n.size.W <= 0 || n.size.H <= 0 {
		return
	}
	if r := n.SelfDamageBoundsInRoot(); !r.IsEmpty() {
		n.appendDamage(r.RoundOut())
	}
}

// DirtyRects 返回整棵树需要重绘的根空间矩形集合（selfDirty 与旧位置记录）。
//
// 与 DirtyRect 的区别：不做外包，保留不相邻脏区分块提交（局部重绘/多矩形
// 合成的前提）；重叠/带状相邻的会合并，超过上限按最小增量保守压缩。
func (n *Node) DirtyRects() []geom.Rect {
	if n == nil {
		return nil
	}
	set := damageSet{limit: maxDamageRects}
	var walk func(*Node)
	walk = func(x *Node) {
		if x.selfDirty {
			if r := x.SelfDamageBoundsInRoot(); !r.IsEmpty() {
				set.add(r)
			}
		}
		for _, dr := range x.damageRects {
			set.add(dr)
		}
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	return set.rects
}

// DirtyRect 返回整棵树脏像素的根空间外包矩形（无脏时为零矩形）。
func (n *Node) DirtyRect() geom.Rect {
	var out geom.Rect
	for _, r := range n.DirtyRects() {
		if out.IsEmpty() {
			out = r
		} else {
			out = out.Union(r)
		}
	}
	return out
}

// subtreeDamageBoundsWithRecordedInRoot 汇总子树绘制范围与已记录的待重画
// 伤害（节点被摘除前调用，保证旧位置连带旧伤害一起落在仍挂树的宿主上）。
func (n *Node) subtreeDamageBoundsWithRecordedInRoot() geom.Rect {
	if n == nil {
		return geom.ZeroRect
	}
	out := n.SubtreePaintBoundsInRoot()
	n.Walk(func(x *Node) bool {
		for _, r := range x.damageRects {
			if out.IsEmpty() {
				out = r
			} else {
				out = out.Union(r)
			}
		}
		return true
	})
	return out
}

// LayoutDirty 对脏布局边界子树做局部重排（不重排未受影响的兄弟/祖先），
// 并把每个脏子树重排前后的根空间绘制包围盒并入伤害。
//
// 脏边界判定：needsLayout 且父链不再向上传播（MarkNeedsLayout 在有效
// 布局边界处停住）；每个边界沿用上一次布局的约束重排，同帧多边界合批。
func (n *Node) LayoutDirty(rootConstraints Constraints) bool {
	if n == nil {
		return false
	}
	var roots []*Node
	n.Walk(func(x *Node) bool {
		if x.needsLayout && (x.parent == nil || !x.parent.needsLayout) {
			roots = append(roots, x)
			return false
		}
		return true
	})
	if len(roots) == 0 {
		return false
	}
	// 重排前后按**实际绘制/裁剪节点**抓拍伤害（纯布局容器/透明 Slot 自身
	// 不绘制像素，其外包盒可能等于视口或整页，不能按整棵子树外包记账）。
	old := make([]geom.Rect, len(roots))
	for i, r := range roots {
		old[i] = paintFootprintInRoot(r)
	}
	for _, r := range roots {
		c := r.lastConstraints
		if !r.laidOut {
			switch {
			case r == n:
				c = rootConstraints
			case r.parent != nil:
				c = LooseConstraints(r.parent.ContentSize())
			}
		}
		r.Layout(c)
	}
	for i, r := range roots {
		nr := paintFootprintInRoot(r)
		if d := old[i].Union(nr); !d.IsEmpty() {
			n.RecordDamage(d)
		}
	}
	return true
}

// paintFootprintInRoot 返回子树内真正产生像素或裁剪可见性的节点绘制范围
// 并集（布局容器/透明 Slot 自身不计入，避免视口级外包放大伤害）。
//
// 单遍 DFS 携带父矩阵：逐节点 FrameInRoot 会沿父链重复累乘（O(N·深度)），
// 大页（百实例批量）局部布局的旧/新快照是主要成本之一。
func paintFootprintInRoot(n *Node) geom.Rect {
	if n == nil {
		return geom.ZeroRect
	}
	var out geom.Rect
	var walk func(x *Node, parent geom.Matrix)
	walk = func(x *Node, parent geom.Matrix) {
		if !x.visible {
			return
		}
		m := x.FrameMatrix(parent)
		own := x.selfPainting() || x.box != nil || x.clip != nil || x.effect != nil || x.paintOverscan > 0
		if own && x.laidOut && x.size.W > 0 && x.size.H > 0 {
			r := x.expandPaintBounds(m.MapRect(geom.RectXYWH(0, 0, x.size.W, x.size.H)))
			if !r.IsEmpty() {
				if out.IsEmpty() {
					out = r
				} else {
					out = out.Union(r)
				}
			}
		}
		for _, c := range x.children {
			walk(c, m)
		}
	}
	walk(n, geom.Identity)
	return out
}
