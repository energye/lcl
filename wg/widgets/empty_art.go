package widgets

import (
	"math"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// ── Empty 官方插图（antd 5.29.3 empty.tsx / simple.tsx）───────────────
//
// 路径坐标烘焙了 SVG <g transform="translate(...)">。默认图源码中的
// fill="url(#linearGradient-1)" 未定义 gradient，浏览器按无 paint 处理，
// 这里同样跳过该子路径（与官方 5.29.3 实际渲染一致）。

var (
	emptyDefaultShadowOval = render.NewPath().AddOval(
		geom.RectXYWH(24, 31.67+106.89-12.668, 2*67.797, 2*12.668))
	emptyDefaultWhiteOval = render.NewPath().AddOval(
		geom.RectXYWH(149.65+20.654-2.849, 15.383+3.167-2.815, 2*2.849, 2*2.815))
	emptySimpleShadowOval = render.NewPath().AddOval(
		geom.RectXYWH(0, 1+33-7, 64, 14))
)

// emptyPathDefaultA 是官方 5.29.3 Empty SVG <path> 数据（已烘焙 group translate）。
var emptyPathDefaultA = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(146.034, 101.344)
	p.LineTo(122.109, 71.899)
	p.CubicTo(120.961, 70.513, 119.283, 69.674, 117.516, 69.674)
	p.LineTo(66.076, 69.674)
	p.CubicTo(64.31, 69.674, 62.632, 70.513, 61.484, 71.899)
	p.LineTo(37.56, 101.344)
	p.LineTo(37.56, 116.727)
	p.LineTo(146.035, 116.727)
	p.LineTo(146.035, 101.344)
	p.Close()
	return p
}()

// emptyPathDefaultC 是官方 5.29.3 Empty SVG <path> 数据（已烘焙 group translate）。
var emptyPathDefaultC = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(57.83, 31.67)
	p.LineTo(125.763, 31.67)
	p.CubicTo(127.972, 31.67, 129.763, 33.461, 129.763, 35.67)
	p.LineTo(129.763, 129.014)
	p.CubicTo(129.763, 131.223, 127.972, 133.014, 125.763, 133.014)
	p.LineTo(57.83, 133.014)
	p.CubicTo(55.621, 133.014, 53.83, 131.223, 53.83, 129.014)
	p.LineTo(53.83, 35.67)
	p.CubicTo(53.83, 33.461, 55.621, 31.67, 57.83, 31.67)
	p.Close()
	return p
}()

// emptyPathDefaultD 是官方 5.29.3 Empty SVG <path> 数据（已烘焙 group translate）。
var emptyPathDefaultD = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(66.678, 41.623)
	p.LineTo(116.915, 41.623)
	p.CubicTo(118.02, 41.623, 118.915, 42.518, 118.915, 43.623)
	p.LineTo(118.915, 68.58)
	p.CubicTo(118.915, 69.685, 118.02, 70.58, 116.915, 70.58)
	p.LineTo(66.678, 70.58)
	p.CubicTo(65.573, 70.58, 64.678, 69.685, 64.678, 68.58)
	p.LineTo(64.678, 43.623)
	p.CubicTo(64.678, 42.518, 65.573, 41.623, 66.678, 41.623)
	p.Close()
	p.MoveTo(66.94, 81.437)
	p.LineTo(116.653, 81.437)
	p.CubicTo(117.902, 81.437, 118.915, 82.45, 118.915, 83.699)
	p.CubicTo(118.915, 84.948, 117.902, 85.961, 116.653, 85.961)
	p.LineTo(66.94, 85.961)
	p.CubicTo(65.691, 85.961, 64.678, 84.948, 64.678, 83.699)
	p.CubicTo(64.678, 82.45, 65.691, 81.437, 66.94, 81.437)
	p.Close()
	p.MoveTo(66.94, 93.2)
	p.LineTo(116.653, 93.2)
	p.CubicTo(117.903, 93.2, 118.916, 94.213, 118.916, 95.463)
	p.CubicTo(118.916, 96.712, 117.903, 97.725, 116.653, 97.725)
	p.LineTo(66.94, 97.725)
	p.CubicTo(65.69, 97.725, 64.678, 96.712, 64.678, 95.463)
	p.CubicTo(64.678, 94.213, 65.69, 93.2, 66.94, 93.2)
	p.Close()
	p.MoveTo(145.813, 136.702)
	p.CubicTo(145.038, 139.773, 142.316, 142.062, 139.078, 142.062)
	p.LineTo(44.515, 142.062)
	p.CubicTo(41.277, 142.062, 38.555, 139.772, 37.781, 136.702)
	p.CubicTo(37.633, 136.117, 37.559, 135.516, 37.559, 134.912)
	p.LineTo(37.559, 101.345)
	p.LineTo(63.877, 101.345)
	p.CubicTo(66.784, 101.345, 69.127, 103.793, 69.127, 106.765)
	p.LineTo(69.127, 106.805)
	p.CubicTo(69.127, 109.776, 71.497, 112.175, 74.404, 112.175)
	p.LineTo(109.189, 112.175)
	p.CubicTo(112.096, 112.175, 114.466, 109.754, 114.466, 106.782)
	p.LineTo(114.466, 106.77)
	p.CubicTo(114.466, 103.798, 116.809, 101.344, 119.716, 101.344)
	p.LineTo(146.034, 101.344)
	p.LineTo(146.034, 134.913)
	p.CubicTo(146.034, 135.53, 145.957, 136.129, 145.813, 136.702)
	p.Close()
	return p
}()

// emptyPathDefaultE 是官方 5.29.3 Empty SVG <path> 数据（已烘焙 group translate）。
var emptyPathDefaultE = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(149.121, 33.292)
	p.LineTo(142.291, 35.942)
	p.CubicTo(141.933, 36.081, 141.527, 36.003, 141.246, 35.741)
	p.CubicTo(140.965, 35.479, 140.86, 35.079, 140.974, 34.712)
	p.LineTo(142.911, 28.505)
	p.CubicTo(140.322, 25.561, 138.802, 21.971, 138.802, 18.097)
	p.CubicTo(138.802, 8.102, 148.92, 0, 161.402, 0)
	p.CubicTo(173.881, 0, 184, 8.102, 184, 18.097)
	p.CubicTo(184, 28.092, 173.882, 36.194, 161.401, 36.194)
	p.CubicTo(156.873, 36.194, 152.657, 35.128, 149.121, 33.292)
	p.Close()
	return p
}()

// emptyPathDefaultF 是官方 5.29.3 Empty SVG <path> 数据（已烘焙 group translate）。
var emptyPathDefaultF = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(155.348, 21.013)
	p.LineTo(149.65, 21.013)
	p.LineTo(152.548, 16.087)
	p.Close()
	p.MoveTo(158.909, 16.087)
	p.LineTo(163.894, 16.087)
	p.LineTo(163.894, 21.013)
	p.LineTo(158.909, 21.013)
	p.Close()
	return p
}()

// emptyPathSimpleA 是官方 5.29.3 Empty Simple SVG <path> 数据（已烘焙 translate(0 1)）。
var emptyPathSimpleA = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(55, 13.76)
	p.LineTo(44.854, 2.258)
	p.CubicTo(44.367, 1.474, 43.656, 1, 42.907, 1)
	p.LineTo(21.093, 1)
	p.CubicTo(20.344, 1, 19.633, 1.474, 19.146, 2.257)
	p.LineTo(9, 13.761)
	p.LineTo(9, 23)
	p.LineTo(55, 23)
	p.LineTo(55, 13.76)
	p.Close()
	return p
}()

// emptyPathSimpleB 是官方 5.29.3 Empty Simple SVG <path> 数据（已烘焙 translate(0 1)）。
var emptyPathSimpleB = func() *render.Path {
	p := render.NewPath()
	p.MoveTo(41.613, 16.931)
	p.CubicTo(41.613, 15.326, 42.607, 14.001, 43.84, 14)
	p.LineTo(55, 14)
	p.LineTo(55, 32.137)
	p.CubicTo(55, 34.26, 53.68, 36, 52.05, 36)
	p.LineTo(11.95, 36)
	p.CubicTo(10.32, 36, 9, 34.259, 9, 32.137)
	p.LineTo(9, 14)
	p.LineTo(20.16, 14)
	p.CubicTo(21.393, 14, 22.387, 15.323, 22.387, 16.928)
	p.LineTo(22.387, 16.95)
	p.CubicTo(22.387, 18.555, 23.392, 19.851, 24.624, 19.851)
	p.LineTo(39.376, 19.851)
	p.CubicTo(40.608, 19.851, 41.613, 18.543, 41.613, 16.938)
	p.LineTo(41.613, 16.931)
	p.Close()
	return p
}()

// emptyDrawArt 按官方 SVG 盒规则（attr 宽、height:100%、max-width:100%、
// viewBox meet 居中）建立坐标系并绘制。
func emptyDrawArt(cv render.Canvas, sz geom.Size, attrW, viewW, viewH float32, draw func()) {
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	boxW := attrW
	if boxW > sz.W {
		boxW = sz.W
	}
	scale := boxW / viewW
	if s := sz.H / viewH; s < scale {
		scale = s
	}
	if scale <= 0 {
		return
	}
	ox := (sz.W-boxW)/2 + (boxW-viewW*scale)/2
	oy := (sz.H - viewH*scale) / 2
	cv.Save()
	cv.Translate(ox, oy)
	cv.Scale(scale, scale)
	draw()
	cv.Restore()
}

func emptyDrawDefault(cv render.Canvas, sz geom.Size) {
	emptyDrawArt(cv, sz, 184, 184, 152, func() {
		fill := func(p *render.Path, c geom.Color) {
			cv.FillPath(p, render.Fill(c).WithFillRule(render.EvenOdd))
		}
		fill(emptyDefaultShadowOval, geom.RGBAa(0xF5, 0xF5, 0xF7, 204))
		fill(emptyPathDefaultA, geom.RGBA(0xAE, 0xB8, 0xC2))
		fill(emptyPathDefaultC, geom.RGBA(0xF5, 0xF5, 0xF7))
		fill(emptyPathDefaultD, geom.RGBA(0xDC, 0xE0, 0xE6))
		fill(emptyPathDefaultE, geom.RGBA(0xDC, 0xE0, 0xE6))
		fill(emptyDefaultWhiteOval, geom.RGBA(255, 255, 255))
		fill(emptyPathDefaultF, geom.RGBA(255, 255, 255))
	})
}

func emptyDrawSimple(cv render.Canvas, sz geom.Size, border, shadow, content geom.Color) {
	emptyDrawArt(cv, sz, 64, 64, 41, func() {
		cv.FillPath(emptySimpleShadowOval, render.Fill(shadow))
		cv.StrokePath(emptyPathSimpleA, render.Stroke(border, 1))
		cv.FillPath(emptyPathSimpleB, render.Fill(content))
		cv.StrokePath(emptyPathSimpleB, render.Stroke(border, 1))
	})
}

// emptySimpleColors 按 antd simple.tsx 公式合成三色（colorFill 系列在
// colorBgContainer 上的实色等价）。
func emptySimpleColors(th *theme.Data) (border, shadow, content geom.Color) {
	fg, aFill, aTert, aQuat := 0.0, 0.15, 0.04, 0.02
	if th.Dark {
		fg, aFill, aTert, aQuat = 255.0, 0.18, 0.08, 0.04
	}
	bg := th.Color.Surface
	mix := func(alpha float64) geom.Color {
		f := func(c uint8) uint8 {
			v := float64(c)*(1-alpha) + fg*alpha
			return uint8(math.Round(v))
		}
		return geom.RGBA(f(bg.R), f(bg.G), f(bg.B))
	}
	return mix(aFill), mix(aTert), mix(aQuat)
}

func (e Empty) buildImageNode(th *theme.Data, simple bool, imageH float32) *scene.Node {
	var node *scene.Node
	if e.Src != nil {
		ref := render.ImageFrom(e.Src)
		node = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			if ref == nil || ref.W <= 0 || ref.H <= 0 || sz.H <= 0 {
				return
			}
			dw := sz.H * float32(ref.W) / float32(ref.H)
			cv.DrawImage(ref, geom.RectXYWH((sz.W-dw)/2, 0, dw, sz.H), render.ImageBilinear)
		})
		if b := e.Src.Bounds(); b.Dx() > 0 && b.Dy() > 0 {
			node.SetMinSize(imageH*float32(b.Dx())/float32(b.Dy()), 0)
		}
	} else if simple {
		border, shadow, content := emptySimpleColors(th)
		node = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			emptyDrawSimple(cv, sz, border, shadow, content)
		})
		node.SetMinSize(64, 0)
	} else {
		node = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
			emptyDrawDefault(cv, sz)
		})
		node.SetMinSize(184, 0)
		if th.Dark {
			node.SetOpacity(0.65)
		}
	}
	node.SetFillWidth(true)
	node.SetHeight(imageH)
	node.SetHit(scene.HitSpec{Label: "empty-image"})
	return node
}
