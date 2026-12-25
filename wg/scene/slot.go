package scene

import "github.com/energye/lcl/wg/geom"

// Slot 透明挂载节点：单子内容、无自身绘制、无裁剪，命中默认穿透子内容。
//
// 它把"子组件身份（Slot）"与"子组件根节点的布局装饰"分开：父级对
// `child.Build` 结果做的布局修改落在 Slot 上（margin/flex/fillWidth/
// 定位/keepSize/span 以及盒尺寸约束），再由 Slot 透传给内容节点；
// 内容节点自身的视觉与内部布局保持组件原样。
//
// 布局透明性：
//   - 父约束（tight/loose/unbounded、min/max）原样传给内容并返回内容尺寸；
//   - Slot 上的 fixedW/fixedH/min/max/ratio 作为"旧路径直接写在内容根
//     节点上"的等价覆盖（activeSlotBox）参与内容布局与缓存键；
//   - 内容在 Slot 内从 (0,0) 开始，Slot 不裁剪、不绘制、不加层。
//
// 构造时把内容根节点上面向父级的布局装饰上提到 Slot（父级之后对 Slot
// 的调用自然覆盖）；视觉样式/变换/裁剪/命中仍留在内容节点。
func Slot(child *Node) *Node {
	n := newNode(KindSlot)
	if child != nil {
		n.InheritSlotContentProps(child)
		n.Add(child)
	}
	return n
}

// parentDeco 位：父级写在 Slot 上、需跨内容重建保留的布局装饰。
const (
	pdecoMargin uint8 = 1 << iota
	pdecoFlex
	pdecoFillWidth
	pdecoPosition
	pdecoKeepSize
	pdecoSpan
	pdecoCSSFlex
)

const pdecoAll = pdecoMargin | pdecoFlex | pdecoFillWidth | pdecoPosition | pdecoKeepSize | pdecoSpan | pdecoCSSFlex

// ResetSlotDecorations 清空父级写在 Slot 上的布局/命中装饰。
//
// 位置复用的 Slot 换了组件实例时调用：旧装饰属于旧组件在父级里的角色
// （margin/flex/fillWidth/定位/keepSize/span/盒尺寸覆盖/命中标签/显隐），
// 新组件由本轮父级 Build 重新装饰。不清理会让旧 flex/盒属性残留到新组件
// （页面切换后位置复用槽位上的复选框继承旧 flex 被拉宽 1144px 实证）。
func (n *Node) ResetSlotDecorations() {
	if n == nil {
		return
	}
	n.margin = geom.Insets{}
	n.flex, n.flexFit = 0, FlexTight
	n.cssFlexItem = false
	n.cssGrow, n.cssShrink, n.cssBasis = 0, 0, 0
	n.cssBasisMode = FlexBasisAuto
	n.fillWidth = false
	n.positioned, n.position = false, geom.Point{}
	n.keepSize = false
	n.span = 0
	n.parentDeco = 0
	n.fixedW, n.fixedH = nan, nan
	n.minW, n.minH = nan, nan
	n.maxW, n.maxH = nan, nan
	n.ratio = 0
	n.slotDeco = 0
	n.activeSlotBox = nil
	n.hit = HitSpec{}
	n.visible = true
	n.enabled = true
}

// InheritSlotContentProps 把内容根节点上面向父级的布局装饰迁移到本 Slot：
// Slot 上已被父级显式覆盖的字段保持不变（父级装饰优先），其余取内容节点
// 构建期的值；内容节点对应字段清零，避免双重生效。
func (n *Node) InheritSlotContentProps(child *Node) {
	if n == nil || child == nil {
		return
	}
	if n.parentDeco&pdecoMargin == 0 {
		n.margin = child.margin
	}
	child.margin = geom.Insets{}
	if n.parentDeco&pdecoFlex == 0 {
		n.flex, n.flexFit = child.flex, child.flexFit
	}
	child.flex, child.flexFit = 0, FlexTight
	if n.parentDeco&pdecoCSSFlex == 0 {
		n.cssFlexItem = child.cssFlexItem
		n.cssGrow, n.cssShrink = child.cssGrow, child.cssShrink
		n.cssBasisMode, n.cssBasis = child.cssBasisMode, child.cssBasis
	}
	child.cssFlexItem = false
	child.cssGrow, child.cssShrink, child.cssBasis = 0, 0, 0
	child.cssBasisMode = FlexBasisAuto
	if n.parentDeco&pdecoFillWidth == 0 {
		n.fillWidth = child.fillWidth
	}
	child.fillWidth = false
	if n.parentDeco&pdecoPosition == 0 {
		n.positioned, n.position = child.positioned, child.position
	}
	child.positioned, child.position = false, geom.Point{}
	if n.parentDeco&pdecoKeepSize == 0 {
		n.keepSize = child.keepSize
	}
	child.keepSize = false
	if n.parentDeco&pdecoSpan == 0 {
		n.span = child.span
	}
	child.span = 0
	child.parentDeco &^= pdecoAll
}

// Slot 上的盒属性显式设置位：区分"父级明确写过的值（含 NaN/0 清除）"
// 与"从未设置（沿用内容节点自身的盒属性）"。
const (
	slotDecoFixedW uint8 = 1 << iota
	slotDecoFixedH
	slotDecoMinW
	slotDecoMinH
	slotDecoMaxW
	slotDecoMaxH
	slotDecoRatio
)

// slotBoxOverrides 是 Slot 透传到内容节点的盒属性覆盖（零值表示全部未设）。
type slotBoxOverrides struct {
	fixedW, fixedH       float32
	hasFixedW, hasFixedH bool
	minW, minH           float32
	hasMinW, hasMinH     bool
	maxW, maxH           float32
	hasMaxW, hasMaxH     bool
	ratio                float32
	hasRatio             bool
}

func (o slotBoxOverrides) any() bool {
	return o.hasFixedW || o.hasFixedH ||
		o.hasMinW || o.hasMinH || o.hasMaxW || o.hasMaxH || o.hasRatio
}

// slotEffectiveOverrides 汇总当前 Slot 应透传给内容的覆盖：
// 外层 Slot 的透传优先（等价旧路径父级覆盖），其次本 Slot 的显式装饰。
func (n *Node) slotEffectiveOverrides() (slotBoxOverrides, bool) {
	var o slotBoxOverrides
	if a := n.activeSlotBox; a != nil {
		o = *a
	}
	fill := func(flag uint8, hasField *bool, dst *float32, val float32) {
		if *hasField || n.slotDeco&flag == 0 {
			return
		}
		*hasField = true
		*dst = val
	}
	fill(slotDecoFixedW, &o.hasFixedW, &o.fixedW, n.fixedW)
	fill(slotDecoFixedH, &o.hasFixedH, &o.fixedH, n.fixedH)
	fill(slotDecoMinW, &o.hasMinW, &o.minW, n.minW)
	fill(slotDecoMinH, &o.hasMinH, &o.minH, n.minH)
	fill(slotDecoMaxW, &o.hasMaxW, &o.maxW, n.maxW)
	fill(slotDecoMaxH, &o.hasMaxH, &o.maxH, n.maxH)
	fill(slotDecoRatio, &o.hasRatio, &o.ratio, n.ratio)
	return o, o.any()
}

// layoutSlot 是 KindSlot 的布局入口：把覆盖挂在内容节点上布局并回传尺寸，
// 内容固定落在 Slot 原点（Slot 自身不参与 padding/align）。
func (n *Node) layoutSlot(c Constraints) geom.Size {
	mods, hasMods := n.slotEffectiveOverrides()
	if len(n.children) == 0 {
		return applySlotBox(c, geom.Sz(0, 0), mods, hasMods)
	}
	ch := n.children[0]
	var sz geom.Size
	if hasMods {
		old := ch.activeSlotBox
		ch.activeSlotBox = &mods
		sz = ch.Layout(c)
		ch.activeSlotBox = old
	} else {
		sz = ch.Layout(c)
	}
	ch.moveTo(geom.Point{})
	return sz
}

func applySlotBox(c Constraints, desired geom.Size, o slotBoxOverrides, has bool) geom.Size {
	w, h := desired.W, desired.H
	if has {
		fixedWSet := o.hasFixedW && isSet(o.fixedW)
		if fixedWSet {
			w = o.fixedW
		}
		if o.hasFixedH && isSet(o.fixedH) {
			h = o.fixedH
		}
		if o.hasMinW && isSet(o.minW) {
			w = maxf(w, o.minW)
		}
		if o.hasMaxW && isSet(o.maxW) {
			w = minf(w, o.maxW)
		}
		if o.hasMinH && isSet(o.minH) {
			h = maxf(h, o.minH)
		}
		if o.hasMaxH && isSet(o.maxH) {
			h = minf(h, o.maxH)
		}
		if o.hasRatio && o.ratio > 0 {
			if fixedWSet || c.IsTightWidth() {
				h = w / o.ratio
			} else {
				w = h * o.ratio
			}
		}
	}
	return c.Constrain(geom.Sz(maxf(0, w), maxf(0, h)))
}

// activeSlotBox 访问器：布局公式读取当前节点盒属性时优先使用 Slot 透传覆盖。
func (n *Node) boxFixedW() float32 {
	if a := n.activeSlotBox; a != nil && a.hasFixedW {
		return a.fixedW
	}
	return n.fixedW
}

func (n *Node) boxFixedH() float32 {
	if a := n.activeSlotBox; a != nil && a.hasFixedH {
		return a.fixedH
	}
	return n.fixedH
}

func (n *Node) boxMinW() float32 {
	if a := n.activeSlotBox; a != nil && a.hasMinW {
		return a.minW
	}
	return n.minW
}

func (n *Node) boxMinH() float32 {
	if a := n.activeSlotBox; a != nil && a.hasMinH {
		return a.minH
	}
	return n.minH
}

func (n *Node) boxMaxW() float32 {
	if a := n.activeSlotBox; a != nil && a.hasMaxW {
		return a.maxW
	}
	return n.maxW
}

func (n *Node) boxMaxH() float32 {
	if a := n.activeSlotBox; a != nil && a.hasMaxH {
		return a.maxH
	}
	return n.maxH
}

func (n *Node) boxRatio() float32 {
	if a := n.activeSlotBox; a != nil && a.hasRatio {
		return a.ratio
	}
	return n.ratio
}

// visibleInLayout 返回父级布局应采用的可见性：Slot 对内容可见性透明
// （内容隐藏时父级跳过整条 Slot，与旧路径跳过内容根一致）。
func (n *Node) visibleInLayout() bool {
	if n == nil || !n.visible {
		return false
	}
	if n.kind == KindSlot && len(n.children) == 1 {
		return n.children[0].visibleInLayout()
	}
	return true
}

// sameFixedExtent 比较两个固定尺寸读数：两者未设（NaN）视为相同；直接
// != 会把 NaN 当不同，导致同尺寸槽位替换也向上冒泡重排（Alert hover
// 重建同尺寸槽位把整页内容列记成整页伤害的根因之一）。
func sameFixedExtent(a, b float32) bool {
	if !isSet(a) && !isSet(b) {
		return true
	}
	return a == b
}

// fixedSizeThroughSlots 返回节点（含透传 Slot 内容）的固定尺寸，供父级
// 跨轴拉伸判定与 Scroll.contentExtent 使用；Slot 显式设置过清除值时
// 不再向内容回溯。
func fixedSizeThroughSlots(n *Node) (float32, float32) {
	if n == nil {
		return nan, nan
	}
	w, h := n.fixedW, n.fixedH
	if n.kind == KindSlot && len(n.children) == 1 {
		cw, ch := fixedSizeThroughSlots(n.children[0])
		if !isSet(w) && n.slotDeco&slotDecoFixedW == 0 {
			w = cw
		}
		if !isSet(h) && n.slotDeco&slotDecoFixedH == 0 {
			h = ch
		}
	}
	return w, h
}

func childFixedCross(ch *Node, axis Axis) float32 {
	w, h := fixedSizeThroughSlots(ch)
	if axis == Horizontal {
		return h
	}
	return w
}
