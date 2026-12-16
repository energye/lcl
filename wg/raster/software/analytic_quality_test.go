package software

// 解析 SDF 覆盖率质量契约（2026-12-16 通用圆/圆角根修）：
// 圆环/圆弧/圆角矩形在任意缩放与分数落点下的**覆盖率面积**反解几何
// 半径均匀（亚像素、栅格无关），且整周无断口——不再折线近似（旧实现
// 弦高 0.4–0.7px 的多边形观感/内沿台阶）。

import (
	"math"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/render"
)

// wedgeCoverage 统计角度楔 [a0,a1)（度）与半径范围 [rMin,rMax) 内
// 覆盖率总和（alpha/255）。
func wedgeCoverage(b *raster.Backing, cx, cy, rMin, rMax, a0, a1 float64) float64 {
	sum := 0.0
	x0 := int(math.Floor(cx - rMax - 1))
	x1 := int(math.Ceil(cx + rMax + 1))
	y0 := int(math.Floor(cy - rMax - 1))
	y1 := int(math.Ceil(cy + rMax + 1))
	for y := y0; y < y1; y++ {
		if y < 0 || y >= b.H() {
			continue
		}
		row := b.Row(y)
		for x := x0; x < x1; x++ {
			if x < 0 || x >= b.W() {
				continue
			}
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			r := math.Hypot(dx, dy)
			if r < rMin || r >= rMax {
				continue
			}
			deg := math.Atan2(dy, dx) * 180 / math.Pi
			if deg < 0 {
				deg += 360
			}
			lo := math.Mod(a0, 360)
			if lo < 0 {
				lo += 360
			}
			hi := math.Mod(a1, 360)
			if hi < 0 {
				hi += 360
			}
			in := false
			if lo <= hi {
				in = deg >= lo && deg < hi
			} else {
				in = deg >= lo || deg < hi
			}
			if !in {
				continue
			}
			sum += float64(row[x]>>24) / 255
		}
	}
	return sum
}

func drawDL(t *testing.T, scale float32, size int, rec *render.Recorder) *raster.Backing {
	t.Helper()
	be := New(Options{})
	dl := rec.Finish()
	b := raster.NewBacking(size, size)
	if b == nil {
		t.Fatal("backing")
	}
	be.DrawScaled(b, dl, b.Bounds(), scale, 0, 0)
	return b
}

// estRingOuter 用四个 60° 楔（避开接缝）反解外半径，返回最小/最大估计。
func estRingOuter(b *raster.Backing, cx, cy, rIn, rOut float64, sc float64) (float32, float32) {
	minE, maxE := math.MaxFloat64, -1.0
	for _, a0 := range []float64{10, 100, 190, 280} {
		a1 := a0 + 60
		area := wedgeCoverage(b, cx, cy, rIn-2, rOut+2, a0, a1)
		dTheta := (a1 - a0) * math.Pi / 180
		est := math.Sqrt(rIn*rIn + 2*area/dTheta)
		if est < minE {
			minE = est
		}
		if est > maxE {
			maxE = est
		}
	}
	return float32(minE), float32(maxE)
}

// TestAnalyticCircleQuality 锁定解析圆/圆角的半径均匀与闭合。
func TestAnalyticCircleQuality(t *testing.T) {
	for _, sc := range []float32{1, 1.25, 1.5, 2} {
		const size = 240
		// ① 整圆环带（进度环形态，分数圆心）。
		cx, cy := 120.3, 119.7
		rOut, rIn := 80.0, 74.0
		rec := render.NewRecorder(nil)
		rec.FillPath(render.NewPath().AddArcBand(float32(cx), float32(cy), float32(rOut), float32(rOut),
			float32(rIn), float32(rIn), 0, 2*float32(math.Pi)), render.Fill(geom.RGBA(22, 119, 255)))
		b := drawDL(t, sc, int(size*sc), rec)
		lo, hi := estRingOuter(b, cx*float64(sc), cy*float64(sc), rIn*float64(sc), rOut*float64(sc), float64(sc))
		if w := hi - lo; w > 0.30*sc {
			t.Fatalf("S=%v 圆环外沿不均匀：等效外径 %.2f..%.2f（跨度 %.2fpx）", sc, lo, hi, w)
		}
		// 接缝闭合：0° 楔必须与其它楔同半径。
		areaSeam := wedgeCoverage(b, cx*float64(sc), cy*float64(sc), (rIn-2)*float64(sc), (rOut+2)*float64(sc), -8, 8)
		dTheta := 16 * math.Pi / 180
		seam := math.Sqrt(math.Pow(rIn*float64(sc), 2) + 2*areaSeam/dTheta)
		if math.Abs(seam-float64(hi)) > 0.30*float64(sc) {
			t.Fatalf("S=%v 圆环接缝缺口/凸起：接缝等效外径 %.2f vs %.2f", sc, seam, hi)
		}

		// ② 圆角矩形描边（滑块圆球形态：radius=半边长 → 正圆）。
		rec2 := render.NewRecorder(nil)
		kcx, kcy := 100.4, 100.6
		kR, kw := 20.0, 8.0
		knob := geom.RectXYWH(float32(kcx-kR), float32(kcy-kR), 2*float32(kR), 2*float32(kR))
		rec2.StrokePath(render.NewPath().AddRRect(knob, float32(kR)), render.Stroke(geom.RGBA(22, 119, 255), float32(kw)))
		b2 := drawDL(t, sc, int(size*sc), rec2)
		minE, maxE := math.MaxFloat64, -1.0
		for _, a0 := range []float64{10, 100, 190, 280} {
			area := wedgeCoverage(b2, kcx*float64(sc), kcy*float64(sc), (kR-kw/2-2)*float64(sc), (kR+kw/2+2)*float64(sc), a0, a0+60)
			dT := 60 * math.Pi / 180
			est := area / (2 * dT * (kw / 2 * float64(sc)))
			if est < minE {
				minE = est
			}
			if est > maxE {
				maxE = est
			}
		}
		if w := maxE - minE; w > 0.30*float64(sc) {
			t.Fatalf("S=%v 描边圆（圆角矩形半径=半边长）外沿不均匀：%.2f..%.2f", sc, minE, maxE)
		}

		// ③ 扇形（饼块）：外弧半径按面积反解均匀、两端无缺口。
		rec3 := render.NewRecorder(nil)
		rec3.FillPath(render.NewPath().AddSector(120, 120, 90, 90, -math.Pi/2, math.Pi*0.8),
			render.Fill(geom.RGBA(22, 119, 255)))
		b3 := drawDL(t, sc, int(size*sc), rec3)
		for _, a0 := range []float64{-80, -50, -20} {
			area := wedgeCoverage(b3, 120*float64(sc), 120*float64(sc), 0, 92*float64(sc), a0, a0+20)
			dT := 20 * math.Pi / 180
			est := math.Sqrt(2 * area / dT)
			if math.Abs(est-90*float64(sc)) > 0.6*float64(sc) {
				t.Fatalf("S=%v 扇形外弧半径 %.2f，期望 ≈%.2f", sc, est, 90*float64(sc))
			}
		}
	}
}

// TestAnalyticArcCaps 锁定圆弧描边端点 Cap 语义（面积反解）：
// Butt 止于切界线；Square 两端各延伸 hw×2hw；Round 两端各加半圆。
func TestAnalyticArcCaps(t *testing.T) {
	for _, sc := range []float32{1, 1.5} {
		r0, hw := float32(30), float32(3)
		for _, tc := range []struct {
			name         string
			cap          render.Cap
			sweep, start float64
		}{
			{"butt", render.CapButt, 4.2, 0.4},
			{"round", render.CapRound, 4.2, 0.4},
			{"square", render.CapSquare, 4.2, 0.4},
			{"butt-neg", render.CapButt, -2.5, 1.2},
			{"round-neg", render.CapRound, -2.5, 1.2},
			{"square-neg", render.CapSquare, -2.5, 1.2},
			{"round-half", render.CapRound, math.Pi, 0},
			{"butt-small", render.CapButt, 0.4, -1.0},
			{"square-small", render.CapSquare, 0.4, -1.0},
		} {
			rec := render.NewRecorder(nil)
			p := render.NewPath().AddArc(geom.RectXYWH(60-r0, 60-r0, 2*r0, 2*r0), float32(tc.start), float32(tc.sweep))
			rec.StrokePath(p, render.Stroke(geom.RGBA(22, 119, 255), float32(2*hw)).WithCap(tc.cap))
			b := drawDL(t, sc, int(120*sc), rec)
			sum := 0.0
			for y := 0; y < b.H(); y++ {
				for x := 0; x < b.W(); x++ {
					sum += float64(b.Row(y)[x]>>24) / 255
				}
			}
			r64, w64 := float64(r0)*float64(sc), float64(hw)*float64(sc)
			base := math.Abs(tc.sweep) * 2 * r64 * w64
			extra := 0.0
			switch tc.cap {
			case render.CapRound:
				extra = math.Pi * w64 * w64
			case render.CapSquare:
				extra = 4 * w64 * w64
			}
			expect := base + extra
			if errPct := math.Abs(sum-expect) / expect * 100; errPct > 1 {
				t.Fatalf("S=%v %s 覆盖面积 %.1f，期望 %.1f（偏差 %.2f%%）", sc, tc.name, sum, expect, errPct)
			}
		}
	}
}
