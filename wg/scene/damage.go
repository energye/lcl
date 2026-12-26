package scene

import (
	"math"
	"sync"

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

// layoutSnapEntry 是 LayoutDirty 布局前抓拍的单个可见节点绘制包围盒
//（ok=false 表示当时不可绘制/未布局，布局后若变为可绘制按"新节点"记账）。
type layoutSnapEntry struct {
	node *Node
	rect geom.Rect
	ok   bool
}

// 布局差分快照工作区复用：顺序切片走快路径（布局不改变树结构/可见性时
// 与布局后 DFS 一一对应，零 map 操作）；结构失配时回退 map 差分。
// 不向 Node 加字段，避免增大空闲帧全树遍历的缓存足迹。
var (
	layoutSnapPool = sync.Pool{
		New: func() any {
			s := make([]layoutSnapEntry, 0, 128)
			return &s
		},
	}
	layoutSnapMapPool = sync.Pool{
		New: func() any { return make(map[*Node]geom.Rect, 64) },
	}
)

func clearNodeRectMap(m map[*Node]geom.Rect) {
	for k := range m {
		delete(m, k)
	}
}

// snapshotPaintBounds 单趟 DFS 抓拍子树内全部可见节点（含不可绘制占位，
// 保证与布局后 DFS 序列一致）。
func snapshotPaintBounds(root *Node, out []layoutSnapEntry) []layoutSnapEntry {
	if root == nil {
		return out
	}
	var walk func(x *Node, parent geom.Matrix)
	walk = func(x *Node, parent geom.Matrix) {
		if !x.visible {
			return
		}
		m := x.FrameMatrix(parent)
		r := paintBoundsOf(x, m)
		out = append(out, layoutSnapEntry{node: x, rect: r, ok: !r.IsEmpty()})
		for _, c := range x.children {
			walk(c, m)
		}
	}
	walk(root, walkBaseMatrix(root))
	return out
}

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

// SceneState 是单趟遍历汇总的场景帧状态（脏标记 + 多矩形伤害 + 节点数）。
type SceneState struct {
	Dirty       Dirty
	DamageRects []geom.Rect
	Nodes       int
}

// CollectState 单趟 DFS 汇总 AnyDirty/DirtyRects/节点数，供容器帧流水线
// 把空闲帧的三次全树遍历收敛为一次（100 日历 20k 节点稳态预算余量）。
func (n *Node) CollectState() SceneState {
	var st SceneState
	if n == nil {
		return st
	}
	set := damageSet{limit: maxDamageRects}
	var walk func(*Node)
	walk = func(x *Node) {
		st.Nodes++
		if x.needsLayout {
			st.Dirty.Layout = true
		}
		if x.needsPaint {
			st.Dirty.Paint = true
		}
		if x.needsComposite {
			st.Dirty.Composite = true
		}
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
	st.DamageRects = set.rects
	return st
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
// 并把重排中**实际发生几何变化的绘制/裁剪节点**旧/新范围并入伤害。
//
// 脏边界判定：needsLayout 且父链不再向上传播（MarkNeedsLayout 在有效
// 布局边界处停住）；每个边界沿用上一次布局的约束重排，同帧多边界合批。
// 伤害按节点前后包围盒差分：仅节点旧≠新、新加入或被移除的节点记伤害；
// 未受影响的兄弟/后代不因"所在边界被重排"连带记整块伤害（Alert 关闭
// 按钮 hover 重建同尺寸槽位曾把整页内容列记成 1001×845 伤害的根因）。
func (n *Node) LayoutDirty(rootConstraints Constraints) bool {
	if n == nil {
		return false
	}
	var roots []*Node
	n.Walk(func(x *Node) bool {
		if x.needsLayout && (x.parent == nil || !x.parent.needsLayout) {
			roots = append(roots, x)
		}
		return true
	})
	if len(roots) == 0 {
		return false
	}
	// 不剪枝：外层边界（页面 Scroll）与嵌套边界（内部 Form 槽位等）可能同帧
	// 变脏；祖先补排时命中中间节点的布局缓存会跳过嵌套脏边界，必须把嵌套
	// 边界也作为独立根参与补排，已随祖先排完的（needsLayout 已消费）跳过。
	// 重排前抓拍每个可见节点的根空间绘制包围盒（新插入/未布局节点不在
	// 有效范围内，布局落定后按"新节点"记新范围）。快照切片走池复用。
	old := make([][]layoutSnapEntry, len(roots))
	// hold 保持池对象指针以归还（切片可能扩容换底层数组）。
	hold := make([]*[]layoutSnapEntry, len(roots))
	for i, r := range roots {
		sp := layoutSnapPool.Get().(*[]layoutSnapEntry)
		s := (*sp)[:0]
		s = snapshotPaintBounds(r, s)
		*sp = s
		old[i] = s
		hold[i] = sp
	}
	defer func() {
		for i, sp := range hold {
			s := old[i]
			for j := range s {
				s[j] = layoutSnapEntry{}
			}
			*sp = s[:0]
			layoutSnapPool.Put(sp)
		}
	}()
	laid := make([]bool, len(roots))
	for i, r := range roots {
		if !r.needsLayout {
			// 已被前面的祖先边界重排带走（同一帧嵌套脏边界）。
			continue
		}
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
		laid[i] = true
	}
	var set damageSet
	set.limit = maxDamageRects
	for i, r := range roots {
		if !laid[i] {
			continue
		}
		diffPaintBounds(r, old[i], &set)
	}
	for _, d := range set.rects {
		n.RecordDamage(d)
	}
	return true
}

// paintableForLayout 判定节点是否计入布局伤害（自绘/盒/裁剪/效果/overscan）。
func paintableForLayout(x *Node) bool {
	return x.selfPainting() || x.box != nil || x.clip != nil || x.effect != nil || x.paintOverscan > 0
}

// paintBoundsOf 返回单个已布局绘制节点的根空间包围盒（含阴影/滤镜外扩）。
func paintBoundsOf(x *Node, m geom.Matrix) geom.Rect {
	if !paintableForLayout(x) || !x.laidOut || x.size.W <= 0 || x.size.H <= 0 {
		return geom.ZeroRect
	}
	return x.expandPaintBounds(m.MapRect(geom.RectXYWH(0, 0, x.size.W, x.size.H)))
}

// walkBaseMatrix 返回从子树根起点做 DFS 时的父矩阵：先乘上子树根相对
// 场景根的祖先帧矩阵，否则子树内节点坐标会少算祖先偏移（伤害矩形整体
// 左/上偏移，右侧/底部条带漏重画——Alert 关闭上移右侧截断的根因之一）。
func walkBaseMatrix(root *Node) geom.Matrix {
	if root == nil || root.parent == nil {
		return geom.Identity
	}
	return root.parent.FrameInRoot()
}

// rectCoveredByAny 报告矩形是否完整落在任一已记录的祖先变化范围内。
// 逆序优先命中最近的祖先范围（子树刚性平移时父级 cover 在末尾）。
func rectCoveredByAny(covers []geom.Rect, r geom.Rect) bool {
	for i := len(covers) - 1; i >= 0; i-- {
		if covers[i].ContainsRect(r) {
			return true
		}
	}
	return false
}

// diffPaintBounds 布局后遍历子树，把旧≠新/新加入节点的旧∪新范围加入
// 伤害集合；已记录祖先变化范围（旧/新绘制包围盒）完整覆盖的后代不重复
// 记账（整棵子树刚性平移只记顶层范围，百实例动画帧不爆炸）。顺序快路径
// 与布局前快照一一对应；树结构/可见性变化时回退 map 差分。
func diffPaintBounds(root *Node, old []layoutSnapEntry, set *damageSet) {
	if root == nil {
		return
	}
	if diffPaintBoundsSeq(root, old, set) {
		return
	}
	m := layoutSnapMapPool.Get().(map[*Node]geom.Rect)
	clearNodeRectMap(m)
	for _, e := range old {
		if e.ok {
			m[e.node] = e.rect
		}
	}
	diffPaintBoundsMap(root, m, set)
	clearNodeRectMap(m)
	layoutSnapMapPool.Put(m)
}

// diffPaintBoundsSeq 顺序快路径（零 map 查找）：按布局前快照的可见节点
// 顺序逐节点比对；任何节点错位立即返回 false 交由 map 回退处理。
func diffPaintBoundsSeq(root *Node, old []layoutSnapEntry, set *damageSet) bool {
	idx := 0
	matched := true
	var walk func(x *Node, parent geom.Matrix, covers []geom.Rect)
	walk = func(x *Node, parent geom.Matrix, covers []geom.Rect) {
		if !matched || !x.visible {
			return
		}
		if idx >= len(old) || old[idx].node != x {
			matched = false
			return
		}
		oe := old[idx]
		idx++
		m := x.FrameMatrix(parent)
		nr := paintBoundsOf(x, m)
		var d geom.Rect
		if oe.ok {
			switch {
			case nr.IsEmpty():
				if !rectCoveredByAny(covers, oe.rect) {
					d = oe.rect
				}
			case oe.rect != nr:
				if !(rectCoveredByAny(covers, oe.rect) && rectCoveredByAny(covers, nr)) {
					d = oe.rect.Union(nr)
				}
			}
		} else if !nr.IsEmpty() && !rectCoveredByAny(covers, nr) {
			d = nr
		}
		if !d.IsEmpty() {
			rd := d.RoundOut()
			set.add(rd)
			covers = append(covers[:len(covers):len(covers)], rd)
		}
		for _, c := range x.children {
			walk(c, m, covers)
		}
	}
	walk(root, walkBaseMatrix(root), nil)
	return matched && idx == len(old)
}

// diffPaintBoundsMap 是结构/可见性变化时的 map 差分回退路径。
func diffPaintBoundsMap(root *Node, old map[*Node]geom.Rect, set *damageSet) {
	var walk func(x *Node, parent geom.Matrix, covers []geom.Rect)
	walk = func(x *Node, parent geom.Matrix, covers []geom.Rect) {
		if !x.visible {
			return
		}
		m := x.FrameMatrix(parent)
		if nr := paintBoundsOf(x, m); !nr.IsEmpty() {
			var d geom.Rect
			if or, ok := old[x]; ok {
				delete(old, x)
				if or != nr && !(rectCoveredByAny(covers, or) && rectCoveredByAny(covers, nr)) {
					d = or.Union(nr)
				}
			} else if !rectCoveredByAny(covers, nr) {
				d = nr
			}
			if !d.IsEmpty() {
				rd := d.RoundOut()
				set.add(rd)
				covers = append(covers[:len(covers):len(covers)], rd)
			}
		}
		for _, c := range x.children {
			walk(c, m, covers)
		}
	}
	walk(root, walkBaseMatrix(root), nil)
	for _, r := range old {
		// 重排后消失/隐藏的旧节点：旧位置仍需重画（防御，正常布局不删节点）。
		if !r.IsEmpty() {
			set.add(r.RoundOut())
		}
	}
}
