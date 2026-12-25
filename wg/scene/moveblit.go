package scene

import (
	"fmt"
	"math"
	"os"

	"github.com/energye/lcl/wg/geom"
)

var moveDebug = os.Getenv("WG_DEBUG_MOVE") != ""

func moveDebugf(format string, args ...any) {
	if moveDebug {
		fmt.Printf("[moveblit] "+format+"\n", args...)
	}
}

// 刚性平移 blit：布局帧的"整块平移"检测。
//
// 高度动画/列表位移等场景里，一帧的全部布局变化往往只是「若干子树整体
// 平移了同一整数距离」——已呈现像素按位移搬运即可，只有新暴露条带与
// 内容真正变化的节点需要重画。这里负责收集判定所需的证据：
//   - 顶层移动子树（父链上没有移动的节点）：其整棵子树刚性平移；
//   - 每个顶层移动子树的位移（必须同轴、同整数位移、子树无任何绘制/
//     尺寸脏、无越界装饰）；
//   - 必须重画的矩形（selfDirty/resized/damageRects，以及非移动绘制节点
//     与搬运区的交叠——保守重画保证正确性）。
//
// 容器在通过纯滚动判定之后调用 TakeRigidMove；失败时一律回退全量重画。

// RigidMove 描述一帧可整块平移的刚性布局变化（根空间，DIP）。
type RigidMove struct {
	// Dx/Dy 是位移（仅一轴非零；scale=1 时即设备像素）。
	Dx, Dy int
	// Region 是移动内容旧∪新位置的外包矩形。
	Region geom.Rect
	// Paint 是必须重画的矩形（不含 blit 自身暴露条带）。
	Paint []geom.Rect
}

// rootNode 返回树根。
func (n *Node) rootNode() *Node {
	for n.parent != nil {
		n = n.parent
	}
	return n
}

// BeginMoveFrame 开始一个新的布局帧（容器在 Layout 之前调用）。
func (n *Node) BeginMoveFrame() {
	r := n.rootNode()
	r.moveSeq++
	r.moveTouched = false
}

// moveTo 是布局放置子节点的唯一入口：设置位置并记录本帧位移。
func (n *Node) moveTo(p geom.Point) {
	if n.offset == p {
		return
	}
	r := n.rootNode()
	if n.moveEpoch != r.moveSeq {
		n.moveEpoch = r.moveSeq
		n.moveFrom = n.offset
		n.moved = true
		n.multiMoved = false
	} else if p == n.moveFrom {
		// 同帧回到起点：净位移为零。
		n.moved = false
		n.multiMoved = false
	} else {
		// 同帧多次挪动：不稳定（单遍布局的中间态），不得视为刚性平移。
		n.multiMoved = true
	}
	n.offset = p
	r.moveTouched = true
}

// trackResize 记录本次布局的尺寸变化（Layout 调用）。
func (n *Node) trackResize(old geom.Size) {
	if n.size == old {
		return
	}
	moveDebugf("resize: kind=%v label=%q old=%v new=%v", n.kind, n.hit.Label, old, n.size)
	r := n.rootNode()
	if n.resizeEpoch != r.moveSeq {
		n.resizeEpoch = r.moveSeq
		n.sizeFrom = old
		n.resized = true
	}
	r.moveTouched = true
}

// movedNow 报告节点在本帧是否移动过。
func (n *Node) movedNow(seq uint64) bool {
	return n.moveEpoch == seq && n.moved
}

func (n *Node) resizedNow(seq uint64) bool {
	// 单遍布局会对同一子节点用"预测约束→落定约束"调用两次，中间尺寸
	// 只是试排产物：只有**帧末最终尺寸 ≠ 帧初尺寸**才算真的变了。
	return n.resizeEpoch == seq && n.resized && n.size != n.sizeFrom
}

// TakeRigidMove 汇总本帧的刚性平移证据。
//
// 返回 ok=false 时调用方必须全量重画。判定条件（任一不满足即失败）：
//   - 至少一个顶层移动子树；
//   - 全部顶层移动位移同轴、同整数向量（DIP）；
//   - 移动子树内部无 selfDirty/damageRects/尺寸变化/独立移动/越界装饰
//     （shadow/effect/overscan 会画到 bounds 之外，blit 搬不到）；
//   - 搬运区非空。
func (n *Node) TakeRigidMove() (RigidMove, bool) {
	r := n.rootNode()
	seq := r.moveSeq
	if !r.moveTouched {
		return RigidMove{}, false
	}
	var (
		region geom.Rect
		paint  []geom.Rect
		haveD  bool
		dX, dY float32
		ok     = true
	)
	appendPaint := func(rc geom.Rect) {
		if !rc.IsEmpty() {
			paint = append(paint, rc)
		}
	}
	addRegion := func(rc geom.Rect) {
		if rc.IsEmpty() {
			return
		}
		if region.IsEmpty() {
			region = rc
		} else {
			region = region.Union(rc)
		}
	}

	// movedSubtreeClean：移动子树必须像素级静止（只是整体平移）。
	// top 表示调用对象是顶层移动节点本身（它"移动过"是预期，不算脏）。
	var movedSubtreeClean func(x *Node, top bool) bool
	movedSubtreeClean = func(x *Node, top bool) bool {
		if x.selfDirty || len(x.damageRects) > 0 || x.resizedNow(seq) || (!top && x.movedNow(seq)) {
			moveDebugf("clean fail: kind=%v label=%q selfDirty=%v damage=%d resized=%v moved=%v top=%v old=%v cur=%v",
				x.kind, x.hit.Label, x.selfDirty, len(x.damageRects), x.resizedNow(seq), x.movedNow(seq), top, x.sizeFrom, x.size)
			return false
		}
		// 画到 bounds 之外的装饰（阴影/光晕/overscan）无法随 blit 搬运。
		if x.effect != nil || x.paintOverscan > 0 {
			moveDebugf("clean fail effect/overscan: kind=%v label=%q", x.kind, x.hit.Label)
			return false
		}
		if pb, b := x.PaintBoundsInRoot(), x.BoundsInRoot(); pb != b {
			moveDebugf("clean fail paint-bounds: kind=%v label=%q pb=%v b=%v", x.kind, x.hit.Label, pb, b)
			return false
		}
		for _, ch := range x.children {
			if !movedSubtreeClean(ch, false) {
				return false
			}
		}
		return true
	}

	var pendingDamage []geom.Rect
	var walk func(x *Node, underMoved, underPaint bool)
	walk = func(x *Node, underMoved, underPaint bool) {
		if !ok {
			return
		}
		if x.selfDirty {
			appendPaint(x.PaintBoundsInRoot())
			// 带裁剪的祖先整块重绘已覆盖其子树可见区域：内部随重排移动的
			// 子节点不再阻断兄弟节点的刚性平移；无裁剪容器（子内容可溢出）
			// 不豁免，保持保守判定。
			if x.clip != nil {
				underPaint = true
			}
		}
		if len(x.damageRects) > 0 {
			// damageRects 记录的是具体旧/新伤害矩形（如 LayoutDirty 汇总）；
			// 不能放大成整个节点/根视口 bounds，否则根级布局伤害会把搬运区
			// 重新扩大为整屏。待 region 确定后再过滤掉已由搬运覆盖的矩形。
			pendingDamage = append(pendingDamage, x.damageRects...)
		}
		if !underMoved && x.resizedNow(seq) {
			// 只有**自身绘制**或**自带裁剪**的节点，尺寸变化才直接改变像素
			// （裁剪区显现/隐藏内容）。纯布局容器由子节点的移动/变化覆盖；
			// 把它们的整块包围盒并入重画会把伤害放大回整页。
			if x.selfPainting() || x.clip != nil {
				appendPaint(x.PaintBoundsInRoot())
				// 旧尺寸区域也需重画（收窄时露出旧像素；增长时新区域在
				// 上条内）。
				oldOff := x.offset
				if x.movedNow(seq) {
					oldOff = x.moveFrom
				}
				old := geom.RectXYWH(oldOff.X, oldOff.Y, x.sizeFrom.W, x.sizeFrom.H)
				if x.parent != nil {
					old = x.parent.FrameInRoot().MapRect(old)
				}
				appendPaint(old)
				if x.clip != nil {
					underPaint = true
				}
			}
		}
		curMoved := x.movedNow(seq)
		if curMoved && !underMoved && !underPaint {
			if x.multiMoved {
				ok = false
				return
			}
			d := geom.Pt(x.offset.X-x.moveFrom.X, x.offset.Y-x.moveFrom.Y)
			if (d.X == 0) == (d.Y == 0) {
				ok = false // 零位移或双轴位移：不适用
				return
			}
			if d.X != 0 && absf(d.X-float32(math.Round(float64(d.X)))) > 1e-3 {
				ok = false
				return
			}
			if d.Y != 0 && absf(d.Y-float32(math.Round(float64(d.Y)))) > 1e-3 {
				ok = false
				return
			}
			if !haveD {
				dX, dY, haveD = d.X, d.Y, true
			} else if d.X != dX || d.Y != dY {
				ok = false // 位移不一致：无法用一次搬运覆盖
				return
			}
			if !movedSubtreeClean(x, true) {
				ok = false
				return
			}
			cur := x.BoundsInRoot()
			old := geom.Rect{
				Min: geom.Pt(cur.Min.X-d.X, cur.Min.Y-d.Y),
				Max: geom.Pt(cur.Max.X-d.X, cur.Max.Y-d.Y),
			}
			// 旧/新可见区都按**祖先裁剪**收口（不能用 ClipRectInRoot：
			// 它含自身当前 bounds，节点整体移出视口时旧位置的可见像素
			// 会被漏掉，留在屏幕上成为残影）。
			if anc, okClip := x.AncestorClipRectInRoot(); okClip {
				old = old.Intersect(anc)
				cur = cur.Intersect(anc)
			}
			moveDebugf("top moved: kind=%v label=%q bounds=%v clipOld=%v clipNew=%v delta=(%.0f,%.0f)",
				x.kind, x.hit.Label, x.BoundsInRoot(), old, cur, d.X, d.Y)
			addRegion(old)
			addRegion(cur)
			// 子树整体移动，无需再检查内部（movedSubtreeClean 已验）。
			return
		}
		for _, ch := range x.children {
			walk(ch, underMoved || curMoved, underPaint)
		}
	}
	walk(r, false, false)
	if moveDebug {
		moveDebugf("walk done ok=%v haveD=%v region=%v dx=%.2f dy=%.2f", ok, haveD, region, dX, dY)
	}
	if !ok || !haveD || region.IsEmpty() {
		return RigidMove{}, false
	}
	// 被搬运区覆盖的伤害矩形不再单独重画：搬运/暴露条带 + cover 中非移动
	// 绘制已覆盖该区域；区域外的具体伤害矩形仍需重画（跨搬运区边界时
	// 只保留区外残段，避免 LayoutDirty 汇总矩形把搬运区整体变回重画）。
	for _, dr := range pendingDamage {
		appendUncovered(&paint, dr, region)
	}

	// 搬运区内"未被整块盖住的绘制"：保守重画交叠区（正确性优先）。
	// 完全覆盖搬运区的**不透明纯色底**可跳过——像素平移前后相同。
	var cover func(x *Node, underMoved bool)
	cover = func(x *Node, underMoved bool) {
		if !x.visible {
			return
		}
		curMoved := x.movedNow(seq)
		if !underMoved && !curMoved && x.selfPainting() {
			if pb := x.PaintBoundsInRoot(); pb.Intersects(region) {
				if !x.opaqueFillCovers(region) {
					if ir := pb.Intersect(region); !ir.IsEmpty() {
						paint = append(paint, ir)
					}
				}
			}
		}
		for _, ch := range x.children {
			cover(ch, underMoved || curMoved)
		}
	}
	cover(r, false)

	return RigidMove{Dx: int(math.Round(float64(dX))), Dy: int(math.Round(float64(dY))), Region: region, Paint: paint}, true
}

// appendUncovered 把 r 中不被 cut 覆盖的部分拆成至多 4 个矩形追加到 paint。
func appendUncovered(paint *[]geom.Rect, r, cut geom.Rect) {
	if r.IsEmpty() {
		return
	}
	if cut.IsEmpty() || !r.Intersects(cut) {
		*paint = append(*paint, r)
		return
	}
	if top := geom.RectLTRB(r.Min.X, r.Min.Y, r.Max.X, cut.Min.Y); !top.IsEmpty() {
		*paint = append(*paint, top)
	}
	if bot := geom.RectLTRB(r.Min.X, cut.Max.Y, r.Max.X, r.Max.Y); !bot.IsEmpty() {
		*paint = append(*paint, bot)
	}
	y0, y1 := maxf(r.Min.Y, cut.Min.Y), minf(r.Max.Y, cut.Max.Y)
	if left := geom.RectLTRB(r.Min.X, y0, cut.Min.X, y1); !left.IsEmpty() {
		*paint = append(*paint, left)
	}
	if right := geom.RectLTRB(cut.Max.X, y0, r.Max.X, y1); !right.IsEmpty() {
		*paint = append(*paint, right)
	}
}

// selfPainting 报告节点自身是否绘制像素（不含子节点）。
func (n *Node) selfPainting() bool {
	switch n.kind {
	case KindText, KindPath, KindImage, KindCustomPaint, KindSurface:
		return true
	case KindBox, KindStack, KindFlex:
		if n.box == nil {
			return false
		}
		bs := n.box
		if bs.Fill.Color.A > 0 || bs.Fill.Shader != nil {
			return true
		}
		if bs.Border.Color.A > 0 && bs.Border.StrokeWidth > 0 {
			return true
		}
		if bs.Shadow != nil && bs.Shadow.Color.A > 0 {
			return true
		}
	}
	return false
}

// opaqueFillCovers 报告节点是"不透明纯色填充、且无边/角/装饰落在 r 内"
// ——其像素在 r 内平移前后完全相同，blit 无需重画这一块。
func (n *Node) opaqueFillCovers(r geom.Rect) bool {
	if n.kind != KindBox || n.box == nil {
		return false
	}
	bs := n.box
	if bs.Fill.Color.A != 255 || bs.Fill.Shader != nil {
		return false
	}
	if bs.Shadow != nil && bs.Shadow.Color.A > 0 {
		return false
	}
	inset := bs.Radius
	if bs.Border.Color.A > 0 {
		inset += bs.Border.StrokeWidth
	}
	if n.paintOverscan > 0 {
		inset += n.paintOverscan
	}
	if inset > 0 {
		inset++ // 边界像素 AA 余量
	}
	b := n.BoundsInRoot().Inset(inset)
	return b.ContainsRect(r)
}
