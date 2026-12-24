package wg

import (
	"sort"
	"strings"

	"github.com/energye/lcl/wg/geom"
)

// 局部路径违规监测（local-route-guard）：
//
// 非必要整屏失效（InvalidateAll）、非必要根槽位重建与超出合法变更范围的
// 过度伤害是"最优局部路径"的三个退路。引擎在既有决策点记录违规（不改
// 渲染行为），HUD 与审计共用同一份事实源：HUD 只读原子快照，审计按
// 游标拉取违规明细。

// RouteViolationKind 是违规类型位。
type RouteViolationKind uint8

const (
	// RouteFullInvalidate 非白名单整屏失效：帧内走 root.StructureDirty /
	// fullRelayout / fullRepaint 分支触发 InvalidateAll。
	RouteFullInvalidate RouteViolationKind = 1 << iota
	// RouteRootRebuild 非白名单根槽位重建：帧首重建了 rootSlot。
	RouteRootRebuild
	// RouteOverDamage 过度伤害：本帧提交的伤害超出合法变更范围
	//（脏槽位旧/新范围 ∪ 实际几何变化节点 ∪ 节点自身视觉变化 ∪ 浮层/全局
	// 合法变化）。
	RouteOverDamage
)

// String 返回违规类型名（审计/日志用）。
func (k RouteViolationKind) String() string {
	var parts []string
	if k&RouteFullInvalidate != 0 {
		parts = append(parts, "full-invalidate")
	}
	if k&RouteRootRebuild != 0 {
		parts = append(parts, "root-rebuild")
	}
	if k&RouteOverDamage != 0 {
		parts = append(parts, "over-damage")
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "+")
}

// RouteViolation 是一条非必要整屏失效/根重建记录。
type RouteViolation struct {
	// Seq 是单调递增序号（从 1 开始；审计游标按它截取）。
	Seq int
	// Frame 是发生违规的帧序号。
	Frame int
	// Kind 是违规类型位（可能同时命中两类）。
	Kind RouteViolationKind
	// Cause 是原因：根重建为 root-widget；整屏失效为 structureDirty /
	// fullRelayout / fullRepaint 组合。
	Cause string
	// RootWidget 是根组件类型名（根重建违规时填充，便于定位）。
	RootWidget string
	// DamageArea 是该帧实际提交的伤害像素面积；DamageRects 是伤害矩形数。
	DamageArea  float32
	DamageRects int
	// ViewportArea 是视口像素面积（physical）；DamageRatio=Area/ViewportArea。
	ViewportArea float32
	DamageRatio  float32
	// SpillArea 是过度伤害溢出像素面积（physical）；SpillRects 是溢出伤害块数。
	SpillArea  float32
	SpillRects int
	// SpillRatio=SpillArea/ViewportArea。
	SpillRatio float32
}

// RouteSnapshot 是局部路径监测的只读快照（可比较；原子发布，帧内可无锁读）。
type RouteSnapshot struct {
	Violations     int
	FullViolations int
	RootViolations int
	OverViolations int
	LastViolation  RouteViolation
	HasViolation   bool
}

// 白名单位掩码（D0 全局语义）。帧首捕获后清零：本帧的整屏失效/根重建
// 只有在对应全局语义下才不算违规。
const (
	routeAllowMount uint32 = 1 << iota
	routeAllowResize
	routeAllowTheme
	routeAllowZoom
	routeAllowDPI
	routeAllowMotion
)

// RouteSnapshot 返回最近一次违规后的只读快照（无锁；可在 Build/AfterLayout
// 内安全调用）。
func (c *Container) RouteSnapshot() RouteSnapshot {
	if p := c.routeSnap.Load(); p != nil {
		return *p
	}
	return RouteSnapshot{}
}

// RouteViolationSeq 返回当前违规序号（游标；线程安全）。
func (c *Container) RouteViolationSeq() int {
	c.routeMu.Lock()
	defer c.routeMu.Unlock()
	return c.routeSeq
}

// RouteViolationsSince 返回序号大于 seq 的违规明细（按发生顺序拷贝；
// 线程安全）。
func (c *Container) RouteViolationsSince(seq int) []RouteViolation {
	c.routeMu.Lock()
	defer c.routeMu.Unlock()
	if seq < 0 {
		seq = 0
	}
	if seq >= len(c.routeViolations) {
		return nil
	}
	out := make([]RouteViolation, len(c.routeViolations)-seq)
	copy(out, c.routeViolations[seq:])
	return out
}

// recordRouteViolation 记录一条违规并原子发布快照（调用方持 c.mu）。
func (c *Container) recordRouteViolation(kind RouteViolationKind, cause, rootWidget string, damageArea float32, damageRects int, viewportArea, spillArea float32, spillRects int) {
	c.routeMu.Lock()
	defer c.routeMu.Unlock()
	c.routeSeq++
	v := RouteViolation{
		Seq:          c.routeSeq,
		Frame:        c.index,
		Kind:         kind,
		Cause:        cause,
		RootWidget:   rootWidget,
		DamageArea:   damageArea,
		DamageRects:  damageRects,
		ViewportArea: viewportArea,
		SpillArea:    spillArea,
		SpillRects:   spillRects,
	}
	if viewportArea > 0 {
		v.DamageRatio = damageArea / viewportArea
		v.SpillRatio = spillArea / viewportArea
	}
	c.routeViolations = append(c.routeViolations, v)
	var snap RouteSnapshot
	if p := c.routeSnap.Load(); p != nil {
		snap = *p
	}
	snap.Violations++
	if kind&RouteFullInvalidate != 0 {
		snap.FullViolations++
	}
	if kind&RouteRootRebuild != 0 {
		snap.RootViolations++
	}
	if kind&RouteOverDamage != 0 {
		snap.OverViolations++
	}
	snap.LastViolation = v
	snap.HasViolation = true
	c.routeSnap.Store(&snap)
}

// routeDamageSpillArea 计算伤害矩形中未被合法覆盖区覆盖的物理像素面积
// 与存在溢出的伤害块数。
func routeDamageSpillArea(damage, covers []geom.Rect) (float32, int) {
	area := float32(0)
	spillRects := 0
	for _, dr := range damage {
		if dr.IsEmpty() {
			continue
		}
		var hit []geom.Rect
		for _, cv := range covers {
			if r := cv.Intersect(dr); !r.IsEmpty() {
				hit = append(hit, r)
			}
		}
		if len(hit) == 0 {
			area += dr.W() * dr.H()
			spillRects++
			continue
		}
		ys := make([]float32, 0, 2+2*len(hit))
		ys = append(ys, dr.Min.Y, dr.Max.Y)
		for _, r := range hit {
			ys = append(ys, r.Min.Y, r.Max.Y)
		}
		sort.Slice(ys, func(i, j int) bool { return ys[i] < ys[j] })
		uniq := ys[:1]
		for _, y := range ys[1:] {
			if y != uniq[len(uniq)-1] {
				uniq = append(uniq, y)
			}
		}
		drArea := float32(0)
		for i := 0; i+1 < len(uniq); i++ {
			y0, y1 := uniq[i], uniq[i+1]
			if y1 <= y0 {
				continue
			}
			type span struct{ x0, x1 float32 }
			var spans []span
			for _, r := range hit {
				if r.Min.Y <= y0 && r.Max.Y >= y1 {
					spans = append(spans, span{r.Min.X, r.Max.X})
				}
			}
			if len(spans) == 0 {
				drArea += dr.W() * (y1 - y0)
				continue
			}
			sort.Slice(spans, func(a, b int) bool { return spans[a].x0 < spans[b].x0 })
			covered := float32(0)
			curL, curR := spans[0].x0, spans[0].x1
			for _, sp := range spans[1:] {
				if sp.x0 <= curR {
					if sp.x1 > curR {
						curR = sp.x1
					}
					continue
				}
				covered += curR - curL
				curL, curR = sp.x0, sp.x1
			}
			covered += curR - curL
			if un := dr.W() - covered; un > 0 {
				drArea += un * (y1 - y0)
			}
		}
		if drArea > 2 {
			area += drArea
			spillRects++
		}
	}
	return area, spillRects
}

// routePhysicalCovers 把根空间 DIP 合法变更区间换算到物理像素并外扩
// （覆盖 damageBleed 1 DIP 与取整误差）。
func routePhysicalCovers(rects []geom.Rect, scale float32) []geom.Rect {
	if scale <= 0 {
		scale = 1
	}
	pad := scale + 2
	out := make([]geom.Rect, 0, len(rects))
	for _, r := range rects {
		if r.IsEmpty() {
			continue
		}
		pr := geom.RectLTRB(r.Min.X*scale, r.Min.Y*scale, r.Max.X*scale, r.Max.Y*scale)
		pr = pr.Expand(pad).RoundOut()
		if !pr.IsEmpty() {
			out = append(out, pr)
		}
	}
	return out
}
