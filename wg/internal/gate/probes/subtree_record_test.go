//go:build gateprobe

package probes

import (
	"fmt"
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	framepkg "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TestProbeSubtreeRecordReuse 验证子树录制复用（dirty-subtree picture cache）：
//  1. 像素等价：同一确定性动画序列，缓存开/关两容器 backing 逐帧逐字节一致；
//  2. 效能：best-of-5 × 16 帧合计 ≤16ms（均帧 ≤1ms），且录制指令数
//     On ≤ 0.5×Off（负载无关的结构性证据）；
//  3. 基线（DisableSubtreeCache）不复用。
//
// 动画节点用计数器驱动（ticker 每帧自增换色），避免墙钟相位差异。
func TestProbeSubtreeRecordReuse(t *testing.T) {
	mk := func(disable bool) (*wg.Container, *framepkg.ManualClock, *reuseOraclePage) {
		opts := wg.DefaultOptions()
		opts.DisableSubtreeCache = disable
		c := wg.NewHeadless(opts)
		c.Resize(1080, 1100)
		clk := framepkg.NewManualClock(0, framepkg.DefaultStep)
		c.SetClock(clk)
		page := &reuseOraclePage{}
		c.MountWidget(page)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return c, clk, page
	}
	cOn, clkOn, pOn := mk(false)
	defer cOn.Close()
	cOff, clkOff, _ := mk(true)
	defer cOff.Close()
	for i := 0; i < 3; i++ { // 预热（字体/图集）
		for _, x := range []struct {
			c   *wg.Container
			clk *framepkg.ManualClock
		}{{cOn, clkOn}, {cOff, clkOff}} {
			if _, err := x.c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			x.clk.Advance()
		}
	}

	var minSum time.Duration
	var minBaseSum time.Duration
	var onRec, offRec int
	// 性能断言分两层：
	//   ① 绝对墙钟：best-of-5 × 16 帧合计 ≤16ms（均帧 ≤1ms）。单独看它
	//      对系统负载不敏感（量级差足够大）；
	//   ② 结构性：录制的指令数（RecordedCmds）On ≤ 0.5×Off——"脏帧只重录
	//      脏路径"的**负载无关**证据。此前用墙钟比值（≤0.7）在门禁环境
	//      flake（同树实测 0.34–0.77 摆动：动画侧帧太小、噪声占比高）。
	const framesPerPass = 16
	for pass := 0; pass < 5; pass++ { // best-of-5 抗调度噪声
		var animDur, baseDur []time.Duration
		reuseFrames := 0
		recOn, recOff := 0, 0
		for i := 0; i < framesPerPass; i++ {
			t0 := time.Now()
			stOn, err := cOn.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			animDur = append(animDur, time.Since(t0))
			clkOn.Advance()
			if stOn.ReusedSubtrees > 0 {
				reuseFrames++
			}
			recOn += stOn.RecordedCmds
			t0 = time.Now()
			stOff, err := cOff.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			baseDur = append(baseDur, time.Since(t0))
			clkOff.Advance()
			if stOff.ReusedCmds != 0 {
				t.Fatalf("基线容器（DisableSubtreeCache）不应复用，ReusedCmds=%d", stOff.ReusedCmds)
			}
			recOff += stOff.RecordedCmds
			a, b := pixBytes(cOn), pixBytes(cOff)
			if len(a) != len(b) {
				t.Fatalf("第 %d 帧 backing 尺寸不一致", i)
			}
			for j := range a {
				if a[j] != b[j] {
					t.Fatalf("第 %d 帧第 %d 字节不一致：%d vs %d（复用流与整树回放不等价）", i, j, a[j], b[j])
				}
			}
		}
		if reuseFrames < 12 {
			t.Fatalf("复用命中帧数 %d/%d，期望 ≥12", reuseFrames, framesPerPass)
		}
		var sumOn, sumBase time.Duration
		for _, d := range animDur {
			sumOn += d
		}
		for _, d := range baseDur {
			sumBase += d
		}
		if pass == 0 || sumOn < minSum {
			minSum, minBaseSum = sumOn, sumBase
			onRec, offRec = recOn, recOff
		}
	}
	if minSum > 16*time.Millisecond {
		t.Fatalf("大页动画 16 帧合计=%v > 16ms（均帧>1ms；nodes=%d，基线合计=%v）", minSum, pOn.nodes, minBaseSum)
	}
	if offRec <= 0 || onRec*2 > offRec {
		t.Fatalf("录制指令数未收敛：On=%d Off=%d（期望 On ≤ 0.5×Off）", onRec, offRec)
	}
	t.Logf("nodes=%d animSum16=%v baseSum16=%v recOn=%d recOff=%d",
		pOn.nodes, minSum, minBaseSum, onRec, offRec)
}

func pixBytes(c *wg.Container) []byte {
	b := c.Backing()
	if b == nil {
		return nil
	}
	row := b.Row(0)
	out := make([]byte, 0, b.W()*b.H()*4)
	for y := 0; y < b.H(); y++ {
		row = b.Row(y)
		for _, px := range row {
			out = append(out, byte(px), byte(px>>8), byte(px>>16), byte(px>>24))
		}
	}
	return out
}

type reuseOraclePage struct {
	ui.Base
	ticks int
	nodes int
	anim  *scene.Node
}

func (p *reuseOraclePage) Build(ctx *ui.BuildContext) *scene.Node {
	th := ctx.ThemeOr()
	font := ui.FontOf(th, th.Font.SizeBase)
	col := scene.Flex(scene.Vertical, 4)
	// 确定性动画节点（置于滚动视口顶部，保证每帧可见）：ticker 自增换色。
	p.anim = scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		colr := th.Color.Primary
		if p.ticks%2 != 0 {
			colr = th.Color.Danger
		}
		cv.FillRect(geom.RectXYWH(0, 0, sz.W, sz.H), render.Fill(colr))
	}).SetSize2(24, 24)
	p.anim.SetHit(scene.HitSpec{Label: "anim-node"})
	col.Add(p.anim)
	// 10 个「分区」（各 40 行 × 3 文本 ≈160 节点，模拟 doc 卡片/区块）；
	// 动画节点只影响所在分区，其余分区应整棵命中复用。
	for k := 0; k < 10; k++ {
		sec := scene.Flex(scene.Vertical, 4)
		if k == 0 {
			sec.Add(p.anim)
		}
		for i := 0; i < 40; i++ {
			row := scene.Flex(scene.Horizontal, 8)
			for j := 0; j < 3; j++ {
				s := fmt.Sprintf("第 %d 行 单元格 %d 内容文本 ABC", i, j)
				l := text.LayoutText(s, font, text.Options{})
				row.Add(scene.Text(scene.TextSpec{Src: s, Layout: l, LayoutFont: font, Color: th.Color.Text}))
			}
			sec.Add(row)
		}
		col.Add(sec)
	}
	scr := &widgets.Scroll{Axis: scene.Vertical, Width: 1000, Height: 1000}
	scr.Child = nodeWidget{n: col}
	root := scene.Box(scene.BoxSpec{}, scr.Build(ctx))
	root.SetPadding(geom.InLTRB(20, 20, 20, 20))
	p.nodes = root.Count()
	if ctx.Ticker != nil {
		ctx.Ticker(p, func(time.Duration) {
			p.ticks++
			p.anim.MarkNeedsPaint()
		})
	}
	return root
}
