package widgets

// ── Image 占位（progress wrapper / 水墨动画 / rail）──────────────────
//
// antd 6.7.5 components/image/{index.tsx,Progress.tsx,style/index.ts}：
//   - { progress } 或 !src 的自定义占位节点 → Progress 包裹层（水墨 5 层 +
//     内容居中），内容区 padding-inline 24、垂直居中：
//       percent 有值 → rail（高 6、margin-top 12、radius 2、白 .5 底 +
//       渐变填充）+ indicator（margin-top 8、percent%）；
//       render 存在 → 用其返回替换默认内容（progress 参数为 rail 或空）；
//       无 percent → 仅水墨背景。
//   - 水墨 5 层为径向渐变 + 周期平移/缩放/透明度动画；以 Ticker 驱动，
//     可见性门控（不可见零标脏）。

import (
	"fmt"
	"math"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// builtNodeWidget 把已构建节点适配成 ui.Widget（回调参数/原始节点包装用）。
type builtNodeWidget struct{ node *scene.Node }

func (w builtNodeWidget) Build(*ui.BuildContext) *scene.Node { return w.node }

func nodeAsWidget(n *scene.Node) ui.Widget {
	if n == nil {
		return nil
	}
	return builtNodeWidget{node: n}
}

// imageTextNode 构建固定自然宽的单行文本节点（避免在有界父容器里被拉伸
// 重排，对齐 antd 自然宽文本盒）。
func imageTextNode(txt string, font text.Font, color geom.Color, label string) *scene.Node {
	lay := text.LayoutText(txt, font, text.Options{})
	n := scene.Text(scene.TextSpec{
		Src: txt, Layout: lay, Color: color,
		MaxWidth: lay.Size.W, LayoutFont: font, LayoutW: lay.Size.W,
	})
	if label != "" {
		n.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: label})
	}
	return n
}

// imageBgBase 是占位/水墨底色（antd colorBgBase：light #fff / dark #000）。
func imageBgBase(th *theme.Data) geom.Color {
	if th != nil && th.Dark {
		return geom.RGBA(0, 0, 0)
	}
	return geom.RGBA(255, 255, 255)
}

// buildProgressWrapper 构建进度/自定义占位外壳。
func (im *Image) buildProgressWrapper(ctx *ui.BuildContext, th *theme.Data, w, h float32,
	custom ui.Widget, prog *ImageProgressConfig) *scene.Node {

	root := scene.Stack()
	root.SetSize2(w, h)
	base := im.hitBase()

	bg := scene.Box(scene.BoxSpec{Fill: scene.Solid(imageBgBase(th))})
	bg.SetSize2(w, h)
	root.Add(bg)

	tok := resolveImageTokens(im.Tokens)
	animDur := tok.animDur
	inkState := &imageInkState{}
	ink := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		inkState.draw(cv, sz, ui.Now(ctx), animDur)
	}).SetSize2(w, h)
	ink.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: base + "-ink"})
	root.Add(ink)
	nodeTicker(ctx, ink, []*scene.Node{ink})

	contentW := w - 48
	if contentW < 0 {
		contentW = 0
	}
	content := scene.Flex(scene.Vertical, 0)
	content.SetSize2(w, h)
	content.SetMainAlign(scene.MainCenter)
	content.SetCrossAlign(scene.CrossCenter)
	content.SetPadding(geom.InLTRB(24, 0, 24, 0))
	content.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: base + "-content"})

	var child *scene.Node
	switch {
	case prog != nil:
		hasPercent := false
		pct := 0
		if prog.Percent != nil {
			v := float64(*prog.Percent)
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				hasPercent = true
				if v < 0 {
					v = 0
				}
				if v > 100 {
					v = 100
				}
				pct = int(math.Floor(v + 0.5))
			}
		}
		if prog.Render != nil {
			var rail ui.Widget
			if hasPercent {
				rail = nodeAsWidget(buildImageRail(pct, contentW, base+"-rail"))
			}
			child = buildChild(ctx, prog.Render(rail, pct))
		} else if hasPercent {
			col := scene.Flex(scene.Vertical, 0)
			col.SetMainAlign(scene.MainCenter)
			col.SetCrossAlign(scene.CrossCenter)
			col.Add(scene.Box(scene.BoxSpec{}).SetHeight(12))
			col.Add(buildImageRail(pct, contentW, base+"-rail"))
			col.Add(scene.Box(scene.BoxSpec{}).SetHeight(8))
			txt := fmt.Sprintf("%d%%", pct)
			ind := imageTextNode(txt, ui.FontOf(th, th.Font.SizeBase), th.Color.TextMuted, base+"-indicator")
			col.Add(ind)
			child = col
		}
	case custom != nil:
		child = buildChild(ctx, custom)
	}
	if child != nil {
		content.Add(child)
	}
	root.Add(content)
	return root
}

// buildImageRail 构建进度条轨道（高 6、圆角 2、白 .5 底 + 渐变填充百分比）。
func buildImageRail(pct int, width float32, label string) *scene.Node {
	if width < 0 {
		width = 0
	}
	const railH float32 = 6
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		r := geom.RectXYWH(0, 0, sz.W, sz.H)
		cv.Save()
		cv.ClipRRect(r, 2)
		cv.FillRect(r, render.Fill(geom.RGBAa(255, 255, 255, 128)))
		if pct > 0 && sz.W > 0 {
			fw := sz.W * float32(pct) / 100
			sh := render.NewLinearGradient(geom.Pt(0, 0), geom.Pt(fw, 0),
				render.Stop{Offset: 0, Color: geom.RGBAa(120, 170, 255, 217)},
				render.Stop{Offset: 0.4, Color: geom.RGBAa(160, 150, 245, 217)},
				render.Stop{Offset: 0.6, Color: geom.RGBAa(130, 200, 220, 217)},
				render.Stop{Offset: 1, Color: geom.RGBAa(120, 170, 255, 217)},
			)
			cv.FillRect(geom.RectXYWH(0, 0, fw, sz.H), render.FillWith(sh))
		}
		cv.Restore()
	}).SetSize2(width, railH)
	n.SetHit(scene.HitSpec{Behavior: scene.HitDeferToChild, Label: label})
	return n
}

// imageInkLayer 描述一层水墨（CSS radial-gradient + 动画参数）。
type imageInkLayer struct {
	color                geom.Color
	gx, gy               float32 // 渐变中心（1.5 倍水盒子归一化坐标）
	grx, gry             float32 // 椭圆半径（相对水盒子尺寸）
	fade                 float32 // 透明截止（相对椭圆半径）
	durMul               float64 // 周期倍率（相对 progressAnimationDuration）
	delay                time.Duration
	midTx, midTy         float32 // 50% 关键帧位移（水盒子百分比）
	startScale, midScale float32
	startOp, midOp       float32
}

var imageInkLayers = []imageInkLayer{
	// ink-1: 左上蓝云 3s；inkFlow1（0,0,0.8 → 15%,-20%,1.25,0.5）
	{geom.RGBAa(100, 180, 255, 250), 0.25, 0.30, 0.65, 0.55, 0.55, 1.0, 0,
		15, -20, 1.0, 1.25, 0.8, 0.5},
	// ink-2: 中右淡紫 5s delay -1s；inkFlow2（0,0,1.1,0.7 → -18%,15%,0.85,0.9）
	{geom.RGBAa(180, 140, 255, 242), 0.75, 0.45, 0.60, 0.65, 0.50, 5.0 / 3.0, -1000 * time.Millisecond,
		-18, 15, 1.1, 0.85, 0.7, 0.9},
	// ink-3: 下中青 3.5s delay -2s；inkFlow3（0,0,0.85,0.65 → 8%,10%,1.15,0.8）
	{geom.RGBAa(100, 220, 220, 230), 0.50, 0.70, 0.55, 0.50, 0.45, 3.5 / 3.0, -2000 * time.Millisecond,
		8, 10, 0.85, 1.15, 0.65, 0.8},
	// ink-4: 右上粉 4.5s delay -3s；inkFlow3
	{geom.RGBAa(255, 150, 200, 224), 0.60, 0.20, 0.45, 0.40, 0.45, 4.5 / 3.0, -3000 * time.Millisecond,
		8, 10, 0.85, 1.15, 0.65, 0.8},
	// ink-5: 左下淡蓝紫 5.5s delay -2.5s；inkFlow1
	{geom.RGBAa(160, 190, 255, 224), 0.20, 0.75, 0.50, 0.55, 0.50, 5.5 / 3.0, -2500 * time.Millisecond,
		15, -20, 1.0, 1.25, 0.8, 0.5},
}

func smooth01(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// imageInkState 保存单个水墨占位节点的低分辨率合成缓冲（不逐帧分配）。
//
// 原实现每帧对 5 层径向渐变做逐像素 shader 求值（160×160 约 8ms/帧）。
// 水墨是极低频柔和渐变，改为在 ≤96 边长的低分辨率缓冲里逐像素解析同一
// 椭圆径向渐变并按 source-over 合成，再一次性双线性放大到组件尺寸：
// 每帧只算几千个像素 + 一次小图绘制（P95 目标 <1ms），视觉几乎一致。
type imageInkState struct {
	pix []uint32
	ref *render.ImageRef
}

func inkLowDims(sz geom.Size) (int, int) {
	div := float32(4)
	mx := sz.W
	if sz.H > mx {
		mx = sz.H
	}
	if mx/div > 96 {
		div = mx / 96
	}
	if div < 1 {
		div = 1
	}
	lw := int(math.Ceil(float64(sz.W / div)))
	lh := int(math.Ceil(float64(sz.H / div)))
	if lw < 1 {
		lw = 1
	}
	if lh < 1 {
		lh = 1
	}
	return lw, lh
}

func (st *imageInkState) draw(cv render.Canvas, sz geom.Size, now time.Duration, baseDur time.Duration) {
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	lw, lh := inkLowDims(sz)
	n := lw * lh
	if cap(st.pix) < n {
		st.pix = make([]uint32, n)
	} else {
		st.pix = st.pix[:n]
		for i := range st.pix {
			st.pix[i] = 0
		}
	}
	if st.ref == nil || st.ref.W != lw || st.ref.H != lh {
		st.ref = &render.ImageRef{W: lw, H: lh, Stride: lw, Pix: st.pix}
	} else {
		st.ref.Stride = lw
		st.ref.Pix = st.pix
	}
	if baseDur <= 0 {
		baseDur = 3 * time.Second
	}
	boxW, boxH := sz.W*1.5, sz.H*1.5
	cx, cy := sz.W/2, sz.H/2
	if now < 0 {
		now = 0
	}
	sx := sz.W / float32(lw)
	sy := sz.H / float32(lh)
	for _, l := range imageInkLayers {
		dur := time.Duration(float64(baseDur) * l.durMul)
		if dur <= 0 {
			continue
		}
		t := now - l.delay
		frac := float64(t%dur) / float64(dur)
		var p float32
		if frac < 0.5 {
			p = smooth01(float32(frac * 2))
		} else {
			p = smooth01(float32((1 - frac) * 2))
		}
		scale := l.startScale + (l.midScale-l.startScale)*p
		dx := cx + (l.midTx*p/100)*boxW
		dy := cy + (l.midTy*p/100)*boxH
		op := l.startOp + (l.midOp-l.startOp)*p
		if op <= 0 {
			continue
		}
		gcx := (l.gx - 0.5) * boxW
		gcy := (l.gy - 0.5) * boxH
		ecx := dx + scale*gcx
		ecy := dy + scale*gcy
		erx := scale * l.grx * boxW
		ery := scale * l.gry * boxH
		fade := l.fade
		if erx <= 0 || ery <= 0 || fade <= 0 {
			continue
		}
		// 只在椭圆外接框内做低分辨率求值。
		x0 := int(math.Floor(float64((ecx - erx*fade) / sx)))
		x1 := int(math.Ceil(float64((ecx + erx*fade) / sx)))
		y0 := int(math.Floor(float64((ecy - ery*fade) / sy)))
		y1 := int(math.Ceil(float64((ecy + ery*fade) / sy)))
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if x1 > lw {
			x1 = lw
		}
		if y1 > lh {
			y1 = lh
		}
		if x0 >= x1 || y0 >= y1 {
			continue
		}
		fade2 := fade * fade
		baseA := float32(l.color.A) * op
		rr, gg, bb := float32(l.color.R), float32(l.color.G), float32(l.color.B)
		for ly := y0; ly < y1; ly++ {
			py := (float32(ly) + 0.5) * sy
			vy := (py - ecy) / ery
			row := st.pix[ly*lw:]
			for lx := x0; lx < x1; lx++ {
				px := (float32(lx) + 0.5) * sx
				ux := (px - ecx) / erx
				d2 := ux*ux + vy*vy
				if d2 >= fade2 {
					continue
				}
				f := 1 - float32(math.Sqrt(float64(d2)))/fade
				sa := uint32(baseA*f + 0.5)
				if sa == 0 {
					continue
				}
				if sa > 255 {
					sa = 255
				}
				sr := uint32(rr*float32(sa)/255 + 0.5)
				sg := uint32(gg*float32(sa)/255 + 0.5)
				sb := uint32(bb*float32(sa)/255 + 0.5)
				idx := lx
				if sa >= 255 {
					row[idx] = 0xFF000000 | sr<<16 | sg<<8 | sb
					continue
				}
				d := row[idx]
				inv := 255 - sa
				da := d >> 24
				dr := (d >> 16) & 0xFF
				dg := (d >> 8) & 0xFF
				db := d & 0xFF
				oa := sa + da*inv/255
				or := sr + dr*inv/255
				og := sg + dg*inv/255
				ob := sb + db*inv/255
				if oa > 255 {
					oa = 255
				}
				row[idx] = oa<<24 | or<<16 | og<<8 | ob
			}
		}
	}
	cv.DrawImage(st.ref, geom.RectXYWH(0, 0, sz.W, sz.H), render.ImageBilinear)
}
