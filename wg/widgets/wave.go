package widgets

import (
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Wave 点击波纹（antd 5.29.3 `_util/wave` 对齐）────────────────────
//
// antd 语义（2026-12-08 源码精读）：点击时在目标上叠一个与目标同形的
// 圆角矩形，`box-shadow: 0 0 0 0 currentColor`（透明度 .2）过渡到
// `0 0 0 6px`（0.4s motionEaseOutCirc）+ 透明度 0（2s motionEaseOutCirc）；
// 从边缘向外均匀扩散的 6px 光晕，不是从点击点扩散的水波。
//   - 颜色 = 目标边框色 > 底色 > colorPrimary（antd getTargetWaveColor）；
//   - 触发 = click（键盘 Enter/Space 触发的原生 click 同样生效）；
//   - 排除 = 禁用控件、Button 的 text/link 变体与 loading 中
//     （antd Wave disabled={innerLoading}）、Checkbox 仅"勾上"方向；
//   - 小控件（Checkbox/Radio）走 wave-quick：0.3s motionEaseInOut 双通道；
//   - 开关 = antd `ConfigProvider wave.disabled`，wg 等价 `theme.Data.NoWave`。
//
// CPU 引擎实现差异（如实标注）：透明度尾巴官方 2s，此处 1.2s 截断——
// EaseOutCirc 下 t=1.2s 时 alpha≈0.0026（<1/255 不可辨）；驱动走
// BuildContext.Ticker（伤害区重画 + 保层缓存，不是 SetAnimating 整窗重录）。

const (
	waveSpread   = float32(6)              // antd box-shadow spread
	waveGrowDur  = 400 * time.Millisecond  // box-shadow 扩散（motionEaseOutCirc）
	waveFadeDur  = 1200 * time.Millisecond // 透明度尾巴截断（官方 2s）
	waveQuickDur = 300 * time.Millisecond  // wave-quick（Checkbox/Radio，0.3s）
	waveAlpha0   = float32(0.2)            // 官方初始透明度
	waveMaxLive  = 4                       // 同时活跃上限（连点节流）
)

// waveItem 是一次波纹实例。armed=false 表示"未锚定"：事件发生在帧间，
// 真实起点由**下一帧 Build 的帧时钟**锚定（与录制的 ui.Now 同源；
// 若用事件时的上一帧快照，空闲窗里下一帧与它可能相隔数百 ms，
// 波纹会瞬间过期——真窗实测）。
type waveItem struct {
	start time.Duration
	quick bool
	armed bool
}

func waveLife(quick bool) time.Duration {
	if quick {
		return waveQuickDur
	}
	return waveFadeDur
}

// waveState 是控件的波纹状态（嵌入控件即可获得 Wave 能力）。
type waveState struct {
	active []waveItem
}

// press 在点击时登记一次波纹。返回是否受理（NoWave 开关关闭时不受理）。
// 起点在下一帧 Build 时锚定（见 waveItem）。
func (w *waveState) press(th *theme.Data, quick bool) bool {
	if th == nil || th.NoWave {
		return false
	}
	w.active = append(w.active, waveItem{quick: quick}) // armed=false：下一帧锚定
	if len(w.active) > waveMaxLive {
		w.active = w.active[len(w.active)-waveMaxLive:]
	}
	return true
}

// pressAt 以显式时钟登记波纹（测试/确定性场景用）。
func (w *waveState) pressAt(start time.Duration, quick bool) {
	w.active = append(w.active, waveItem{start: start, quick: quick, armed: true})
	if len(w.active) > waveMaxLive {
		w.active = w.active[len(w.active)-waveMaxLive:]
	}
}

// activeWaves 返回当前活跃波纹数（诊断/测试用）。
func (w *waveState) activeCount() int { return len(w.active) }

// build 生成波纹绘制节点并登记逐帧回调（Ticker：只标该节点脏）。
//
// 节点铺满父级内容宽（fillWidth）——Block 按钮的最终宽由布局给出，
// Build 时不可知；光晕由 paintOverscan 扩边进入伤害。
// 参数：owner 为 Ticker 身份（控件自身）、dirty 为到点重建、
// size 为父内容尺寸、inset 为内容区到边框盒的水平内缩（边框+内边距，
// 用于把光晕对齐到按钮外缘）、radius 为按钮圆角。
func (w *waveState) build(ctx *ui.BuildContext, owner any, dirty func(),
	size geom.Size, insetX, radius float32, color geom.Color) (*scene.Node, bool) {
	if len(w.active) == 0 {
		return nil, false
	}
	now := ui.Now(ctx)
	// 未锚定项以本帧为起点（帧间事件在下一帧精确起算，不受空闲间隔影响）。
	for i := range w.active {
		if !w.active[i].armed {
			w.active[i].start = now
			w.active[i].armed = true
		}
	}
	alive := w.active[:0]
	for _, it := range w.active {
		if now-it.start < waveLife(it.quick) {
			alive = append(alive, it)
		}
	}
	w.active = alive
	if len(w.active) == 0 {
		return nil, false
	}
	items := append([]waveItem(nil), w.active...)
	latest := time.Duration(0)
	for _, it := range items {
		if end := it.start + waveLife(it.quick); end > latest {
			latest = end
		}
	}
	node := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		t := ui.Now(ctx)
		for _, it := range items {
			paintWave(cv, sz, t-it.start, it.quick, insetX, radius, color)
		}
	}).SetHeight(size.H)
	node.SetFillWidth(true)
	node.SetPaintOverscan(waveSpread + insetX + 1)
	node.SetHit(scene.HitSpec{Label: "wave"}) // 纯绘制锚（DeferToChild 不进命中）
	if ctx.Ticker != nil {
		overlay := node
		ctx.Ticker(owner, func(now time.Duration) {
			if now >= latest {
				ctx.Ticker(owner, nil)
				w.active = nil
				dirty()
				return
			}
			overlay.MarkNeedsPaint()
		})
	}
	return node, true
}

// paintWave 按帧时钟绘制一圈光晕：spread 从 0 → 6px（0.4s），整体透明度
// 0.2 → 0（截断 1.2s）；quick 为 0.3s 双通道 motionEaseInOut。
//
// 节点内坐标：节点 = 按钮内容区（insetX 为内容到边框盒的水平内缩，
// 垂直方向内容=边框盒高——按钮纵向 padding 为 0）。
func paintWave(cv render.Canvas, sz geom.Size, t time.Duration, quick bool,
	insetX, radius float32, color geom.Color) {
	grow, fade := waveGrowDur, waveFadeDur
	easeGrow, easeFade := theme.EaseOutCirc, theme.EaseOutCirc
	if quick {
		grow, fade = waveQuickDur, waveQuickDur
		easeGrow, easeFade = theme.EaseInOut, theme.EaseInOut
	}
	if t < 0 || t >= fade {
		return
	}
	p := float32(t) / float32(grow)
	if p > 1 {
		p = 1
	}
	sp := waveSpread * easeGrow(p)
	fp := float32(t) / float32(fade)
	alpha := waveAlpha0 * (1 - easeFade(fp))
	if sp < 0.05 || alpha < 0.002 {
		return
	}
	col := color
	col.A = uint8(alpha*255 + 0.5)
	// 光晕环：中心线在"边框盒外缘 + sp/2"，线宽 = spread。
	r := geom.RectXYWH(-insetX-sp/2, -sp/2, sz.W+2*insetX+sp, sz.H+sp)
	path := render.NewPath().AddRRect(r, radius+sp/2)
	cv.StrokePath(path, render.Stroke(col, sp))
}

// waveColorOf 按 antd getTargetWaveColor 规则取波纹色：边框（有效时）>
// 底色（有效时）> colorPrimary。白色与透明视为无效（antd 同款过滤）。
func waveColorOf(st ui.Style, th *theme.Data) geom.Color {
	if st.BorderWidth > 0 && validWaveColor(st.Border) {
		return st.Border
	}
	if validWaveColor(st.Background) {
		return st.Background
	}
	return th.Color.Primary
}

func validWaveColor(c geom.Color) bool {
	if c.A == 0 {
		return false
	}
	return !(c.R == 255 && c.G == 255 && c.B == 255)
}
