package wg

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// blitStripes 是带文字的多行色块（滚动 blit 的像素压力内容）。
type blitStripes struct {
	rows int
	h    float32
	w    float32
	base uint8
}

func (s blitStripes) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	w := s.w
	if w <= 0 {
		w = 180
	}
	for i := 0; i < s.rows; i++ {
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(s.base, uint8(60+3*i), 180))})
		box.SetSize2(w, s.h)
		box.SetPadding(geom.InLTRB(6, 4, 0, 0))
		box.Add((&widgets.Label{Text: fmt.Sprintf("行 %02d 文本", i+1)}).Build(ctx))
		col.Add(box)
	}
	return col
}

// blitAffixChild 是固定内容（色块+文字）。
type blitAffixChild struct{}

func (blitAffixChild) Build(ctx *ui.BuildContext) *scene.Node {
	box := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(30, 120, 220))}).SetSize2(150, 28)
	box.SetPadding(geom.InLTRB(6, 3, 0, 0))
	box.Add((&widgets.Label{Text: "钉住内容"}).Build(ctx))
	return box
}

type affixBlitPage struct {
	aff *widgets.Affix
	w   float32
}

func (p *affixBlitPage) Build(ctx *ui.BuildContext) *scene.Node {
	col := scene.Flex(scene.Vertical, 0)
	col.Add(blitStripes{rows: 10, h: 40, w: p.w, base: 40}.Build(ctx))
	col.Add(p.aff.Build(ctx))
	col.Add(blitStripes{rows: 20, h: 40, w: p.w, base: 150}.Build(ctx))
	return col
}

// affixCompareBlitFrames 逐帧逐字节比较开/关 blit 两遍序列，失败带差异包围盒。
func affixCompareBlitFrames(t *testing.T, withBlit, noBlit [][]byte, imgW int) {
	t.Helper()
	if len(withBlit) != len(noBlit) || len(withBlit) == 0 {
		t.Fatalf("帧数不一致: blit=%d noBlit=%d", len(withBlit), len(noBlit))
	}
	for i := range withBlit {
		a, b := withBlit[i], noBlit[i]
		if len(a) != len(b) {
			t.Fatalf("第 %d 帧字节数不一致", i)
		}
		diff, first := 0, -1
		minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
		for j := 0; j < len(a); j += 4 {
			if a[j] == b[j] && a[j+1] == b[j+1] && a[j+2] == b[j+2] && a[j+3] == b[j+3] {
				continue
			}
			diff++
			if first < 0 {
				first = j
			}
			px := j / 4
			x, y := px%imgW, px/imgW
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
		if diff != 0 {
			t.Fatalf("第 %d 帧 blit 与全量重画不一致: %d 像素不同（首个 @%d, bbox=(%d,%d)-(%d,%d)）",
				i, diff, first, minX, minY, maxX, maxY)
		}
	}
}

// TestAffixScrollBlitPixelEqual 固定层与滚动 blit 的硬门禁：开/关 blit 的
// 全序列逐帧逐字节一致（含跨越阈值固定、继续滚动、回滚还原），DPI 1/1.25/1.5。
// 修复前：① 固定层像素被 blit 搬走（拖影）；② 落点旧像素不清（残影）。
func TestAffixScrollBlitPixelEqual(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("scale%.2f", scale), func(t *testing.T) {
			run := func(disableBlit bool) ([][]byte, int, bool) {
				opts := DefaultOptions()
				opts.Scale = scale
				c := NewHeadless(opts)
				defer c.Close()
				c.Resize(500, 400)
				c.disableScrollBlit = disableBlit

				top := float32(50)
				aff := widgets.NewAffix(blitAffixChild{})
				aff.OffsetTop = &top
				s := &widgets.Scroll{Axis: scene.Vertical, Width: 300, Height: 200,
					Child: &affixBlitPage{aff: aff}}
				c.MountWidget(&ipPage{child: s})
				if _, err := c.FrameOnce(); err != nil {
					t.Fatal(err)
				}
				var frames [][]byte
				sawBlit := false
				small := float32(300 * 200 * scale * scale) // 视口像素面积的一半
				pt := geom.Pt(80, 60)
				push := func(dy float32) {
					c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(0, dy), Time: time.Now()})
					st, err := c.FrameOnce()
					if err != nil {
						t.Fatal(err)
					}
					if !disableBlit && st.DamageArea > 0 && st.DamageArea < small*0.5 {
						sawBlit = true
					}
					frames = append(frames, backingBytes(c.Backing()))
				}
				for i := 0; i < 16; i++ { // 向下 640：跨阈值固定后继续滚动
					push(40)
				}
				for i := 0; i < 16; i++ { // 回滚 640：还原后继续滚动
					push(-40)
				}
				b := c.Backing()
				return frames, b.W(), sawBlit
			}

			withBlit, imgW, sawBlit := run(false)
			noBlit, _, _ := run(true)
			affixCompareBlitFrames(t, withBlit, noBlit, imgW)
			if scale == 1 && !sawBlit {
				t.Fatal("未观察到 blit 小伤害帧（用例退化成全量重画对比）")
			}
		})
	}
}

// TestAffixBothScrollBlitPixelEqual 双轴滚动：固定后横向 blit 同样必须
// 原位重画 + 清理落点旧像素（水平锚点冻结）。
func TestAffixBothScrollBlitPixelEqual(t *testing.T) {
	run := func(disableBlit bool) ([][]byte, int) {
		c := NewHeadless(DefaultOptions())
		defer c.Close()
		c.Resize(500, 400)
		c.disableScrollBlit = disableBlit

		top := float32(50)
		aff := widgets.NewAffix(blitAffixChild{})
		aff.OffsetTop = &top
		s := &widgets.Scroll{Axis: scene.Both, Width: 300, Height: 200,
			Child: &affixBlitPage{aff: aff, w: 480}}
		c.MountWidget(&ipPage{child: s})
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		var frames [][]byte
		pt := geom.Pt(80, 60)
		push := func(dx, dy float32) {
			c.PushEvent(&input.WheelEvent{Pos: pt, Delta: geom.Pt(dx, dy), Time: time.Now()})
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			frames = append(frames, backingBytes(c.Backing()))
		}
		for i := 0; i < 16; i++ { // 先纵向跨阈值固定并继续滚动
			push(0, 40)
		}
		for i := 0; i < 8; i++ { // 再横向滚动（固定项水平锚点冻结）
			push(40, 0)
		}
		for i := 0; i < 8; i++ {
			push(-40, 0)
		}
		b := c.Backing()
		return frames, b.W()
	}

	withBlit, imgW := run(false)
	noBlit, _ := run(true)
	affixCompareBlitFrames(t, withBlit, noBlit, imgW)
}
