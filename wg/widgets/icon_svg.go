package widgets

import (
	"math"
	"strconv"

	"github.com/energye/lcl/wg/render"
)

// svgPathScanner 按 SVG path 数据语法顺序读取命令/数值（含 arc 紧凑 flag，
// 如 `a32 32 0 00.6 45` 中 0/1 flag 可无分隔相邻）。
type svgPathScanner struct {
	s string
	i int
}

func (sc *svgPathScanner) skipSep() {
	for sc.i < len(sc.s) {
		switch sc.s[sc.i] {
		case ' ', '\t', '\n', '\r', ',':
			sc.i++
		default:
			return
		}
	}
}

func (sc *svgPathScanner) hasNumber() bool {
	sc.skipSep()
	if sc.i >= len(sc.s) {
		return false
	}
	c := sc.s[sc.i]
	return c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9')
}

func (sc *svgPathScanner) number() float32 {
	sc.skipSep()
	start := sc.i
	if sc.i < len(sc.s) && (sc.s[sc.i] == '+' || sc.s[sc.i] == '-') {
		sc.i++
	}
	for sc.i < len(sc.s) && sc.s[sc.i] >= '0' && sc.s[sc.i] <= '9' {
		sc.i++
	}
	if sc.i < len(sc.s) && sc.s[sc.i] == '.' {
		sc.i++
		for sc.i < len(sc.s) && sc.s[sc.i] >= '0' && sc.s[sc.i] <= '9' {
			sc.i++
		}
	}
	if sc.i < len(sc.s) && (sc.s[sc.i] == 'e' || sc.s[sc.i] == 'E') {
		j := sc.i + 1
		if j < len(sc.s) && (sc.s[j] == '+' || sc.s[j] == '-') {
			j++
		}
		if j < len(sc.s) && sc.s[j] >= '0' && sc.s[j] <= '9' {
			sc.i = j
			for sc.i < len(sc.s) && sc.s[sc.i] >= '0' && sc.s[sc.i] <= '9' {
				sc.i++
			}
		}
	}
	if sc.i == start {
		sc.i++
		return 0
	}
	v, err := strconv.ParseFloat(sc.s[start:sc.i], 64)
	if err != nil {
		return 0
	}
	return float32(v)
}

// flag 读取 arc 的单个 `0`/`1` 标志字符（SVG 允许两 flag 紧邻）。
func (sc *svgPathScanner) flag() bool {
	sc.skipSep()
	if sc.i >= len(sc.s) {
		return false
	}
	c := sc.s[sc.i]
	sc.i++
	return c == '1'
}

// svgArcToCubics 把 SVG 端点参数化椭圆弧转换为至多 90° 的三次贝塞尔段
// （SVG 规范 F.6.5/F.6.6；与 wg 空状态插图烘焙脚本同式）。
func svgArcToCubics(x1, y1, rx, ry, angleDeg float32, largeArc, sweep bool, x2, y2 float32) [][6]float32 {
	ax1, ay1 := float64(x1), float64(y1)
	ax2, ay2 := float64(x2), float64(y2)
	arx, ary := math.Abs(float64(rx)), math.Abs(float64(ry))
	if arx == 0 || ary == 0 {
		return [][6]float32{{x1, y1, x2, y2, x2, y2}}
	}
	phi := float64(angleDeg) * math.Pi / 180
	cosP, sinP := math.Cos(phi), math.Sin(phi)
	dx := (ax1 - ax2) / 2
	dy := (ay1 - ay2) / 2
	x1p := cosP*dx + sinP*dy
	y1p := -sinP*dx + cosP*dy
	rx2, ry2 := arx*arx, ary*ary
	x1p2, y1p2 := x1p*x1p, y1p*y1p
	lambda := x1p2/rx2 + y1p2/ry2
	if lambda > 1 {
		s := math.Sqrt(lambda)
		arx *= s
		ary *= s
		rx2 = arx * arx
		ry2 = ary * ary
	}
	sign := 1.0
	if largeArc == sweep {
		sign = -1
	}
	num := rx2*ry2 - rx2*y1p2 - ry2*x1p2
	if num < 0 {
		num = 0
	}
	coef := sign * math.Sqrt(num/(rx2*y1p2+ry2*x1p2))
	cxp := coef * (arx * y1p / ary)
	cyp := coef * (-ary * x1p / arx)
	cxs := cosP*cxp - sinP*cyp + (ax1+ax2)/2
	cys := sinP*cxp + cosP*cyp + (ay1+ay2)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		lensq := (ux*ux + uy*uy) * (vx*vx + vy*vy)
		var a float64
		if lensq > 0 {
			c := dot / math.Sqrt(lensq)
			if c > 1 {
				c = 1
			} else if c < -1 {
				c = -1
			}
			a = math.Acos(c)
		}
		if ux*vy-uy*vx < 0 {
			a = -a
		}
		return a
	}
	ux, uy := (x1p-cxp)/arx, (y1p-cyp)/ary
	vx, vy := (-x1p-cxp)/arx, (-y1p-cyp)/ary
	theta1 := ang(1, 0, ux, uy)
	dtheta := ang(ux, uy, vx, vy)
	if !sweep && dtheta > 0 {
		dtheta -= 2 * math.Pi
	}
	if sweep && dtheta < 0 {
		dtheta += 2 * math.Pi
	}
	segs := int(math.Ceil(math.Abs(dtheta) / (math.Pi / 2)))
	if segs < 1 {
		segs = 1
	}
	delta := dtheta / float64(segs)
	t := (4.0 / 3.0) * math.Tan(delta/4)
	pt := func(theta float64) (float64, float64) {
		ct, st := math.Cos(theta), math.Sin(theta)
		ex, ey := arx*ct, ary*st
		return cosP*ex - sinP*ey + cxs, sinP*ex + cosP*ey + cys
	}
	out := make([][6]float32, 0, segs)
	for i := 0; i < segs; i++ {
		th1 := theta1 + float64(i)*delta
		th2 := th1 + delta
		p1x, p1y := pt(th1)
		p2x, p2y := pt(th2)
		d1x, d1y := -arx*math.Sin(th1), ary*math.Cos(th1)
		d2x, d2y := -arx*math.Sin(th2), ary*math.Cos(th2)
		c1x := cosP*(d1x*t) - sinP*(d1y*t)
		c1y := sinP*(d1x*t) + cosP*(d1y*t)
		c2x := cosP*(-d2x*t) - sinP*(-d2y*t)
		c2y := sinP*(-d2x*t) + cosP*(-d2y*t)
		out = append(out, [6]float32{
			float32(p1x + c1x), float32(p1y + c1y),
			float32(p2x + c2x), float32(p2y + c2y),
			float32(p2x), float32(p2y),
		})
	}
	return out
}

// parseSVGPath 解析 SVG path `d` 为 render.Path（M/L/H/V/C/S/Q/T/A/Z，
// A/Q 转三次贝塞尔；填充由调用方决定）。非法/空输入返回空路径。
func parseSVGPath(d string) *render.Path {
	p := render.NewPath()
	sc := &svgPathScanner{s: d}
	var cmd byte
	var x, y, sx, sy float32
	var prevC2x, prevC2y, prevQx, prevQy float32
	var hasPrevC2, hasPrevQ bool
	resetSmooth := func() { hasPrevC2, hasPrevQ = false, false }
	for {
		sc.skipSep()
		if sc.i >= len(sc.s) {
			break
		}
		c := sc.s[sc.i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			cmd = c
			sc.i++
		} else if cmd == 0 {
			break
		}
		if cmd == 'Z' || cmd == 'z' {
			p.Close()
			x, y = sx, sy
			resetSmooth()
			cmd = 0
			continue
		}
		rel := cmd >= 'a' && cmd <= 'z'
		upper := cmd
		if rel {
			upper = cmd - 'a' + 'A'
		}
		switch upper {
		case 'M':
			nx, ny := sc.number(), sc.number()
			if rel {
				nx += x
				ny += y
			}
			x, y = nx, ny
			sx, sy = x, y
			p.MoveTo(x, y)
			resetSmooth()
			if sc.hasNumber() {
				if rel {
					cmd = 'l'
				} else {
					cmd = 'L'
				}
				for sc.hasNumber() {
					nx, ny = sc.number(), sc.number()
					if rel {
						nx += x
						ny += y
					}
					x, y = nx, ny
					p.LineTo(x, y)
				}
			} else {
				cmd = 0
			}
		case 'L':
			for sc.hasNumber() {
				nx, ny := sc.number(), sc.number()
				if rel {
					nx += x
					ny += y
				}
				x, y = nx, ny
				p.LineTo(x, y)
			}
			resetSmooth()
		case 'H':
			for sc.hasNumber() {
				nx := sc.number()
				if rel {
					nx += x
				}
				x = nx
				p.LineTo(x, y)
			}
			resetSmooth()
		case 'V':
			for sc.hasNumber() {
				ny := sc.number()
				if rel {
					ny += y
				}
				y = ny
				p.LineTo(x, y)
			}
			resetSmooth()
		case 'C':
			for sc.hasNumber() {
				c1x, c1y := sc.number(), sc.number()
				c2x, c2y := sc.number(), sc.number()
				nx, ny := sc.number(), sc.number()
				if rel {
					c1x += x
					c1y += y
					c2x += x
					c2y += y
					nx += x
					ny += y
				}
				p.CubicTo(c1x, c1y, c2x, c2y, nx, ny)
				prevC2x, prevC2y = c2x, c2y
				hasPrevC2, hasPrevQ = true, false
				x, y = nx, ny
			}
		case 'S':
			for sc.hasNumber() {
				c2x, c2y := sc.number(), sc.number()
				nx, ny := sc.number(), sc.number()
				if rel {
					c2x += x
					c2y += y
					nx += x
					ny += y
				}
				c1x, c1y := x, y
				if hasPrevC2 {
					c1x = 2*x - prevC2x
					c1y = 2*y - prevC2y
				}
				p.CubicTo(c1x, c1y, c2x, c2y, nx, ny)
				prevC2x, prevC2y = c2x, c2y
				hasPrevC2, hasPrevQ = true, false
				x, y = nx, ny
			}
		case 'Q':
			for sc.hasNumber() {
				qx, qy := sc.number(), sc.number()
				nx, ny := sc.number(), sc.number()
				if rel {
					qx += x
					qy += y
					nx += x
					ny += y
				}
				c1x := x + 2.0/3.0*(qx-x)
				c1y := y + 2.0/3.0*(qy-y)
				c2x := nx + 2.0/3.0*(qx-nx)
				c2y := ny + 2.0/3.0*(qy-ny)
				p.CubicTo(c1x, c1y, c2x, c2y, nx, ny)
				prevQx, prevQy = qx, qy
				hasPrevC2, hasPrevQ = false, true
				x, y = nx, ny
			}
		case 'T':
			for sc.hasNumber() {
				nx, ny := sc.number(), sc.number()
				if rel {
					nx += x
					ny += y
				}
				qx, qy := x, y
				if hasPrevQ {
					qx = 2*x - prevQx
					qy = 2*y - prevQy
				}
				c1x := x + 2.0/3.0*(qx-x)
				c1y := y + 2.0/3.0*(qy-y)
				c2x := nx + 2.0/3.0*(qx-nx)
				c2y := ny + 2.0/3.0*(qy-ny)
				p.CubicTo(c1x, c1y, c2x, c2y, nx, ny)
				prevQx, prevQy = qx, qy
				hasPrevC2, hasPrevQ = false, true
				x, y = nx, ny
			}
		case 'A':
			for sc.hasNumber() {
				rx, ry := sc.number(), sc.number()
				rot := sc.number()
				large := sc.flag()
				sweep := sc.flag()
				nx, ny := sc.number(), sc.number()
				if rel {
					nx += x
					ny += y
				}
				for _, seg := range svgArcToCubics(x, y, rx, ry, rot, large, sweep, nx, ny) {
					p.CubicTo(seg[0], seg[1], seg[2], seg[3], seg[4], seg[5])
				}
				x, y = nx, ny
				resetSmooth()
			}
		default:
			return p
		}
	}
	return p
}
