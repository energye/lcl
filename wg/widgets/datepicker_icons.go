package widgets

// DatePicker 图标基座：官方 @ant-design/icons 路径与标题栏几何。
//
// 图标均为 1:1 官方形状：
//   - CalendarOutlined：1024 视口填充分段路径（EvenOdd 镂空）；
//   - CloseCircleFilled：实心圆 + 背景色 X 洞（14px 下与官方镂空等价）；
//   - SwapRightOutlined：16 单位填充箭头；
//   - 头部导航：antd CSS（7×7 方形 border-top/left 1.5px 旋转 ±45°）
//     的等价折线尖角，super 双叠按官方 ::after 偏移 4→旋转后 5.66。

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// dpCalendarGlyph 是 antd CalendarOutlined（1024 视口）路径。
func dpCalendarGlyph(p *render.Path) {
	p.MoveTo(880, 184)
	p.LineTo(712, 184)
	p.LineTo(712, 120)
	p.CubicTo(712, 115.6, 708.4, 112, 704, 112)
	p.LineTo(648, 112)
	p.CubicTo(643.6, 112, 640, 115.6, 640, 120)
	p.LineTo(640, 184)
	p.LineTo(384, 184)
	p.LineTo(384, 120)
	p.CubicTo(384, 115.6, 380.4, 112, 376, 112)
	p.LineTo(320, 112)
	p.CubicTo(315.6, 112, 312, 115.6, 312, 120)
	p.LineTo(312, 184)
	p.LineTo(144, 184)
	p.CubicTo(126.3, 184, 112, 198.3, 112, 216)
	p.LineTo(112, 880)
	p.CubicTo(112, 897.7, 126.3, 912, 144, 912)
	p.LineTo(880, 912)
	p.CubicTo(897.7, 912, 912, 897.7, 912, 880)
	p.LineTo(912, 216)
	p.CubicTo(912, 198.3, 897.7, 184, 880, 184)
	p.Close()
	p.MoveTo(840, 840)
	p.LineTo(184, 840)
	p.LineTo(184, 460)
	p.LineTo(840, 460)
	p.LineTo(840, 840)
	p.Close()
	p.MoveTo(184, 392)
	p.LineTo(184, 256)
	p.LineTo(312, 256)
	p.LineTo(312, 304)
	p.CubicTo(312, 308.4, 315.6, 312, 320, 312)
	p.LineTo(376, 312)
	p.CubicTo(380.4, 312, 384, 308.4, 384, 304)
	p.LineTo(384, 256)
	p.LineTo(640, 256)
	p.LineTo(640, 304)
	p.CubicTo(640, 308.4, 643.6, 312, 648, 312)
	p.LineTo(704, 312)
	p.CubicTo(708.4, 312, 712, 308.4, 712, 304)
	p.LineTo(712, 256)
	p.LineTo(840, 256)
	p.LineTo(840, 392)
	p.LineTo(184, 392)
	p.Close()
}

// dpCalendarIcon 日历后缀图标（antd CalendarOutlined）。
func dpCalendarIcon(color geom.Color, size float32) *scene.Node {
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		p := render.NewPath()
		dpCalendarGlyph(p)
		k := sz.W / 1024
		p = p.Transform(geom.Scale(k, k))
		cv.FillPath(p, render.Fill(color))
	}).SetSize2(size, size)
	n.SetHit(scene.HitSpec{Label: "icon"})
	return n
}

// dpCloseCircleIcon 清除钮（antd CloseCircleFilled：实心圆 + 镂空 X）。
// X 用触发框底色描画——14px 下与官方镂空逐像素等价（底色=Surface）。
func dpCloseCircleIcon(th *theme.Data, size float32) *scene.Node {
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		c := th.Color.TextPlaceholder
		cv.FillPath(func() *render.Path {
			p := render.NewPath()
			p.AddCircle(sz.W/2, sz.H/2, sz.W/2)
			return p
		}(), render.Fill(c))
		// 官方 X：臂跨度 ±2.36（14 单位）、臂宽 ~1.8、圆头。
		d := sz.W * 2.36 / 14
		x := render.NewPath()
		x.MoveTo(sz.W/2-d, sz.H/2-d)
		x.LineTo(sz.W/2+d, sz.H/2+d)
		x.MoveTo(sz.W/2+d, sz.H/2-d)
		x.LineTo(sz.W/2-d, sz.H/2+d)
		cv.StrokePath(x, render.Stroke(th.Color.Surface, sz.W*1.8/14).
			WithCap(render.CapRound).WithJoin(render.JoinRound))
	}).SetSize2(size, size)
	n.SetHit(scene.HitSpec{Label: "icon"})
	return n
}

// dpSwapArrowIcon 范围分隔箭头（antd SwapRightOutlined 填充形态）。
type dpSwapArrowIcon struct {
	color *geom.Color
	node  *scene.Node
}

func newSwapArrow(color *geom.Color) *dpSwapArrowIcon {
	a := &dpSwapArrowIcon{color: color}
	a.node = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		c := *a.color
		k := sz.W / 16
		p := render.NewPath()
		// 杆 2.4..11.2、y 7.47..8.53；箭头 11.2→14.05 尖、6.35..9.65。
		p.MoveTo(2.4*k, 7.47*k)
		p.LineTo(11.2*k, 7.47*k)
		p.LineTo(11.2*k, 6.35*k)
		p.LineTo(14.05*k, 8.0*k)
		p.LineTo(11.2*k, 9.65*k)
		p.LineTo(11.2*k, 8.53*k)
		p.LineTo(2.4*k, 8.53*k)
		p.Close()
		cv.FillPath(p, render.Fill(c))
	}).SetSize2(16, 16)
	a.node.SetHit(scene.HitSpec{Label: "icon"})
	return a
}

// dpChevronIcon 头部导航箭头（antd 7×7 border-top/left 1.5 旋转 ±45° 的
// 精确中心线几何：prev 顶点在布局盒左侧外，next 为其 180° 点映射）。
type dpChevronIcon struct {
	color  *geom.Color
	dir    int // -1 左，+1 右
	double bool
	node   *scene.Node
}

func newChevronIcon(color *geom.Color, dir int, double bool) *dpChevronIcon {
	ic := &dpChevronIcon{color: color, dir: dir, double: double}
	ic.node = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		c := *ic.color
		lx := (sz.W - 7) / 2 // 7×7 布局盒居中（antd 旋转围绕其中心）
		ly := (sz.H - 7) / 2
		var pts [3][2]float32
		if dir < 0 {
			// rotate(-45°)：顶点 (lx-0.39, ly+3.5)，臂端 x=lx+4.03。
			pts = [3][2]float32{{lx + 4.03, ly - 0.92}, {lx - 0.39, ly + 3.5}, {lx + 4.03, ly + 7.92}}
		} else {
			// rotate(135°)：180° 点映射。
			pts = [3][2]float32{{lx + 2.97, ly - 0.92}, {lx + 7.39, ly + 3.5}, {lx + 2.97, ly + 7.92}}
		}
		paint := func(dx float32) {
			p := render.NewPath()
			p.MoveTo(pts[0][0]+dx, pts[0][1])
			p.LineTo(pts[1][0]+dx, pts[1][1])
			p.LineTo(pts[2][0]+dx, pts[2][1])
			cv.StrokePath(p, render.Stroke(c, 1.5).WithJoin(render.JoinMiter))
		}
		paint(0)
		if double {
			// antd ::after 局部 (4,4) 旋转后水平位移 5.66（朝内侧）。
			if dir < 0 {
				paint(5.66)
			} else {
				paint(-5.66)
			}
		}
	}).SetSize2(dpNavBtnW, dpHeaderH)
	ic.node.SetHit(scene.HitSpec{Label: "icon"})
	return ic
}

// dpRangeArrowNode 范围浮层箭头（antd .ant-picker-range-arrow ::before 的
// 圆丘 16×8，位于面板上方；x/面板左缘 28.5）。
func dpRangeArrowNode(th *theme.Data) *scene.Node {
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		k := sz.W / 16
		p := render.NewPath()
		p.MoveTo(0, 8*k)
		// 左下圆角（r4，90°→45°）。
		p.CubicTo(1.061*k, 8*k, 2.078*k, 7.578*k, 2.828*k, 6.828*k)
		p.LineTo(6.586*k, 3.071*k)
		// 顶部小圆角（r2，180°→0°，过顶）。
		p.CubicTo(6.586*k, 0.404*k, 9.414*k, 0.404*k, 9.414*k, 3.071*k)
		p.LineTo(13.172*k, 6.828*k)
		// 右下圆角（r4，135°→90°）。
		p.CubicTo(13.922*k, 7.578*k, 14.939*k, 8*k, 16*k, 8*k)
		p.Close()
		cv.FillPath(p, render.Fill(th.Color.Surface))
	}).SetSize2(16, 8)
	n.SetHit(scene.HitSpec{Label: "date-range-arrow"})
	return n
}
