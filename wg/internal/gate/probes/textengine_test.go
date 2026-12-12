//go:build gateprobe

package probes

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/raster"
	"github.com/energye/lcl/wg/raster/textdraw"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/text"
)

// TestProbeTextEngine 覆盖文字子系统引擎化（07-TEXT-ENGINE.md）：
//
//  1. 静态守卫：wg/text 无 syscall/gdi32/user32/unsafe/lcl 引用；
//  2. 排版：UAX14 断行不超宽、行文本是 rune 精确子串、PaintHeight 覆盖字形单元；
//  3. 字形：引擎文字通道出墨迹、裁剪严格、像素确定；
//  4. 图集：重复渲染命中、半透明目标合成满足预乘不变式。
func TestProbeTextEngine(t *testing.T) {
	checkTextPackagePlatformFree(t)
	font := registerProbeFont(t)

	// 排版
	s := "The quick brown fox jumps over the lazy dog"
	lay := text.LayoutText(s, font, text.Options{MaxWidth: 90})
	if len(lay.Lines) < 2 {
		t.Fatalf("应换行，实际 %d 行", len(lay.Lines))
	}
	for i, line := range lay.Lines {
		if line.Width > 90.01 {
			t.Fatalf("第 %d 行宽 %v 超过上限", i, line.Width)
		}
		if !strings.Contains(s, line.Text) {
			t.Fatalf("行文本不是原串子串: %q", line.Text)
		}
		if line.Text != "" && len(line.Glyphs) == 0 {
			t.Fatalf("第 %d 行没有字形", i)
		}
	}
	if lay.PaintHeight() < lay.Size.H {
		t.Fatalf("PaintHeight %v 小于行盒 %v", lay.PaintHeight(), lay.Size.H)
	}

	// 字形：两个独立 painter 输出像素必须一致（确定性）
	const w, h = 240, 40
	renderOne := func() *raster.Backing {
		dst := raster.NewBacking(w, h)
		dst.Fill(geom.RGBA(255, 255, 255))
		dl := render.NewDisplayList(8)
		rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, w, h), true)
		l := text.LayoutText("Probe WG 引擎", font, text.Options{})
		rec.DrawText(l, geom.Pt(4, 4), geom.RGBA(20, 30, 40))
		p := textdraw.New()
		if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, w, h), true); n == 0 {
			t.Fatal("文字通道没有绘制")
		}
		if hits, misses, bytes := p.TextCacheStats(); misses == 0 || bytes <= 0 {
			t.Fatalf("图集未生效: hits=%d misses=%d bytes=%d", hits, misses, bytes)
		}
		return dst
	}
	a := renderOne()
	b := renderOne()
	for i := range a.Pix() {
		if a.Pix()[i] != b.Pix()[i] {
			t.Fatalf("两次渲染像素不一致 @%d: %08X vs %08X", i, a.Pix()[i], b.Pix()[i])
		}
	}
	// 平滑 AA 守卫：在透明底上读 alpha（=覆盖率），必须含中间覆盖率与满覆盖；
	// 防止再次用硬阈值二值化。
	aaDst := raster.NewBacking(w, h)
	aaDL := render.NewDisplayList(8)
	aaRec := render.NewRecorderAt(aaDL, geom.Identity, geom.RectXYWH(0, 0, w, h), true)
	aaRec.DrawText(text.LayoutText("Probe WG 引擎", font, text.Options{}), geom.Pt(4, 4), geom.RGBA(20, 30, 40))
	textdraw.New().PaintText(aaDst, aaRec.Finish(), geom.RectXYWH(0, 0, w, h), true)
	mid, full := 0, 0
	for _, px := range aaDst.Pix() {
		al := int(px >> 24)
		if al > 0 && al < 255 {
			mid++
		} else if al == 255 {
			full++
		}
	}
	if ink := mid + full; ink == 0 || full == 0 || float64(mid) < float64(ink)*0.2 {
		t.Fatalf("AA 覆盖率不连续（mid=%d full=%d）：疑被硬阈值二值化", mid, full)
	}

	// ClearType 式次像素守卫（系统 TTF/TTC 字体应出 R/G/B 彩边）。
	sysLay := text.LayoutText("Aa中", text.DefaultFont(14), text.Options{})
	if len(sysLay.Lines) > 0 && len(sysLay.Lines[0].Glyphs) > 0 {
		lcdDst := raster.NewBacking(120, 40)
		lcdDst.Fill(geom.RGBA(255, 255, 255))
		lcdDL := render.NewDisplayList(4)
		lcdRec := render.NewRecorderAt(lcdDL, geom.Identity, geom.RectXYWH(0, 0, 120, 40), true)
		lcdRec.DrawText(sysLay, geom.Pt(4, 4), geom.RGBA(0, 0, 0))
		textdraw.New().PaintText(lcdDst, lcdRec.Finish(), geom.RectXYWH(0, 0, 120, 40), true)
		fringe := 0
		for _, px := range lcdDst.Pix() {
			r, g, b := (px>>16)&0xFF, (px>>8)&0xFF, px&0xFF
			if r != g || g != b {
				fringe++
			}
		}
		if fringe == 0 {
			t.Fatal("系统 TTF 字体没有次像素彩边（LCD 路径未生效）")
		}
	}

	// 长段落断行：二分选断点不得超宽（负推进回退路径不影响此断言）。
	long := strings.Repeat("word ", 200)
	ll := text.LayoutText(long, font, text.Options{MaxWidth: 120})
	if len(ll.Lines) < 5 {
		t.Fatalf("长段落应换多行，实际 %d 行", len(ll.Lines))
	}
	for i, line := range ll.Lines {
		if line.Width > 120.01 {
			t.Fatalf("长段落第 %d 行宽 %v 超过上限", i, line.Width)
		}
	}

	// 裁剪：命令矩形之外必须保持底色
	dst := raster.NewBacking(w, h)
	dst.Fill(geom.RGBA(255, 255, 255))
	dl := render.NewDisplayList(8)
	rec := render.NewRecorderAt(dl, geom.Identity, geom.RectXYWH(0, 0, w, h), true)
	rec.DrawText(text.LayoutText("Clipped", font, text.Options{}), geom.Pt(0, 2), geom.RGBA(0, 0, 0))
	p := textdraw.New()
	if n := p.PaintText(dst, rec.Finish(), geom.RectXYWH(0, 0, 30, 20), true); n == 0 {
		t.Fatal("裁剪场景没有绘制")
	}
	for y := 0; y < h; y++ {
		row := dst.Row(y)
		for x := 0; x < w; x++ {
			if (x >= 30 || y >= 20) && row[x] != 0xFFFFFFFF {
				t.Fatalf("裁剪外墨迹 @(%d,%d)=%08X", x, y, row[x])
			}
		}
	}

	// 旋转：命令矩阵的线性部分参与包围盒与字形光栅（Recorder.MapRect +
	// textdraw 变换路径）。
	rdst := raster.NewBacking(80, 200)
	rdst.Fill(geom.RGBA(255, 255, 255))
	rm := geom.Matrix{A: 0, B: 1, C: -1, D: 0}
	rdl := render.NewDisplayList(4)
	rrec := render.NewRecorderAt(rdl, rm, geom.RectXYWH(0, 0, 80, 200), true)
	rrec.DrawText(text.LayoutText("Rotate", font, text.Options{}), geom.Pt(60, -40), geom.RGBA(0, 0, 0))
	rp := textdraw.New()
	if n := rp.PaintText(rdst, rrec.Finish(), geom.RectXYWH(0, 0, 80, 200), true); n == 0 {
		t.Fatal("旋转文字没有绘制")
	}
	minX, minY, maxX, maxY := 80, 200, -1, -1
	for y := 0; y < 200; y++ {
		row := rdst.Row(y)
		for x := 0; x < 80; x++ {
			if row[x] != 0xFFFFFFFF {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < 0 || maxY-minY <= maxX-minX {
		t.Fatalf("旋转后墨迹应纵向更长: bbox=(%d,%d)-(%d,%d)", minX, minY, maxX, maxY)
	}

	// 半透明目标：预乘不变式
	alphaDst := raster.NewBacking(120, 30)
	for i := range alphaDst.Pix() {
		alphaDst.Pix()[i] = 0x80808080
	}
	adl := render.NewDisplayList(4)
	arec := render.NewRecorderAt(adl, geom.Identity, geom.RectXYWH(0, 0, 120, 30), true)
	arec.DrawText(text.LayoutText("Alpha", font, text.Options{}), geom.Pt(2, 2), geom.RGBA(0, 0, 0))
	ap := textdraw.New()
	ap.PaintText(alphaDst, arec.Finish(), geom.RectXYWH(0, 0, 120, 30), true)
	for i, px := range alphaDst.Pix() {
		al := px >> 24
		if px&0xFF > al || (px>>8)&0xFF > al || (px>>16)&0xFF > al {
			t.Fatalf("预乘不变式被破坏 @%d: %08X", i, px)
		}
	}
}

func registerProbeFont(t *testing.T) text.Font {
	t.Helper()
	path := filepath.Join("..", "..", "..", "third_party", "go-text", "typesetting", "font", "testdata", "Roboto-Regular.ttf")
	if err := text.RegisterFontFile("probe-roboto", path); err != nil {
		t.Fatalf("注册探针字体失败: %v", err)
	}
	return text.DefaultFont(14).WithFamily("probe-roboto")
}

// checkTextPackagePlatformFree 静态守卫：wg/text 不得出现平台调用。
func checkTextPackagePlatformFree(t *testing.T) {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "text")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取 text 目录失败: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		af, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", path, err)
		}
		for _, spec := range af.Imports {
			imp := strings.Trim(spec.Path.Value, `"`)
			switch {
			case imp == "syscall" || imp == "unsafe":
				t.Fatalf("%s import 了 %q（平台语义必须留在 host）", f.Name(), imp)
			case strings.HasPrefix(imp, "github.com/energye/lcl"):
				if imp == "github.com/energye/lcl/wg/geom" ||
					strings.HasPrefix(imp, "github.com/energye/lcl/wg/third_party/") {
					continue
				}
				t.Fatalf("%s import 了 %q（text 只允许 geom 与内嵌 typesetting）", f.Name(), imp)
			}
		}
	}
}
