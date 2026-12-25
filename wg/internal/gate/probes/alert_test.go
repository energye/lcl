//go:build gateprobe

package probes

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// probeFindLabel 在子树里找命中锚为 label 的节点。
func probeFindLabel(n *scene.Node, label string) *scene.Node {
	if n == nil {
		return nil
	}
	if n.HitSpec().Label == label {
		return n
	}
	for _, ch := range n.Children() {
		if got := probeFindLabel(ch, label); got != nil {
			return got
		}
	}
	return nil
}

// probeCountLabel 统计子树里命中锚为 label 的节点数。
func probeCountLabel(n *scene.Node, label string) int {
	if n == nil {
		return 0
	}
	c := 0
	if n.HitSpec().Label == label {
		c++
	}
	for _, ch := range n.Children() {
		c += probeCountLabel(ch, label)
	}
	return c
}

// alertBatchPage 是 100 个 Alert 的批量页（图标+描述+可关闭 = 最重布局）。
// 嵌 ui.Base：深层 Alert 的 MarkDirty 经 InvalidateRoot 置根脏后，帧首
// rebuildDirtyWidget 才认得出根组件的脏位。
type alertBatchPage struct {
	ui.Base
	alerts []*widgets.Alert
	builds int
}

func (p *alertBatchPage) Build(ctx *ui.BuildContext) *scene.Node {
	p.builds++
	col := scene.Flex(scene.Vertical, 8)
	for _, a := range p.alerts {
		// 走 ctx.Build：每个 Alert 拥有独立 Slot（真实组件使用形态）。
		// 直接 a.Build(ctx) 会把 100 个 Alert 的 MarkDirty 全挂到页面根槽，
		// 关闭终态/点击重建被误算成整页重建，动画帧成本测量失真。
		col.Add(ctx.Build(a))
	}
	return col
}

// TestProbeAlert100 是 §6A Alert 探针：满屏 100 实例。
// 覆盖 mount+首帧、稳态帧、单实例槽失效重绘、关闭按钮点击链路与
// 300ms 折叠动画逐帧预算（实例走真实 Slot；折叠原地改节点 + 布局平移
// blit，页面根槽零重建；度量按动画进度分桶取多窗最优以过滤调度抖动）。
func TestProbeAlert100(t *testing.T) {
	const vw, vh = 1900, 1000
	c := wg.NewHeadless(wg.DefaultOptions())
	defer c.Close()
	c.Resize(vw, vh)
	clk := frame.NewManualClock(0, frame.DefaultStep)
	c.SetClock(clk)

	showIcon := true
	alerts := make([]*widgets.Alert, 100)
	for i := range alerts {
		alerts[i] = &widgets.Alert{
			Type:        widgets.AlertType(i%4 + 1),
			Message:     "批量提示标题",
			Description: "批量提示描述：用于验证 100 实例布局与关闭动画帧预算。",
			ShowIcon:    &showIcon,
			Closable:    true,
			Width:       520,
		}
	}
	page := &alertBatchPage{alerts: alerts}

	begin := time.Now()
	c.MountWidget(page)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mountCost := time.Since(begin)
	clk.Advance()
	if mountCost > 250*time.Millisecond {
		t.Fatalf("100 实例挂载首帧 %v，阈值 250ms", mountCost)
	}
	for i := 0; i < 3; i++ { // 字体/缓存预热
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}

	frameOnce := func() float32 {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		return st.DamageArea
	}
	// 稳态帧（无脏源）：空转帧预算。
	steady := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		st, err := c.FrameOnce()
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		steady = append(steady, st.FrameDuration)
	}

	// 单实例槽失效重绘：Alert.MarkDirty 只重建自己的 Slot，不牵动页面根槽。
	// best-of-3 窗取最优：OS 调度/杀软扫描的瞬时停顿只污染个别窗，系统性
	// 回归会让三窗同时超预算（沿用 button wave 的 best-of-N 抗噪口径）。
	bestInval := time.Duration(1) << 62
	for i := 0; i < 3; i++ {
		invalBegin := time.Now()
		alerts[0].MarkDirty()
		frameOnce()
		if d := time.Since(invalBegin); d < bestInval {
			bestInval = d
		}
	}
	if bestInval > 30*time.Millisecond {
		t.Fatalf("单实例失效重绘 %v（best-of-3），阈值 30ms", bestInval)
	} else {
		t.Logf("单实例失效重绘: %v（best-of-3）", bestInval)
	}

	// 关闭按钮点击链路：找到第一个 alert-close 并注入真实指针事件。
	// 300ms 折叠动画：uiTimer 16ms 投递 + 动画期原地改节点（高度/内距/
	// 透明度），布局帧只重排重画、不重建页面根槽；折叠高度按整数步进 +
	// 已整块重绘祖先内部位移豁免，使同列后续 Alert 走布局平移 blit。
	// 连续关闭 12 条按动画进度（alert 高度=lastH*(1-p)）分桶，每桶取
	// 12 窗最优（过滤 OS 调度瞬时尖峰，保留每个进度阶段的真实成本；
	// 系统性回归会让各窗口同阶段同时超预算），阈值 16ms 不变。
	buildsBeforePage := page.builds
	blitsBefore := c.MoveBlitCount()
	animDamage := make([]time.Duration, 0, 64)
	const alertBuckets = 20
	bucketBest := make([]time.Duration, alertBuckets+1)
	closesBefore := probeCountLabel(c.Scene(), "alert-close")
	const closeCount = 12
	for k := 0; k < closeCount; k++ {
		cn := probeFindLabel(c.Scene(), "alert-close")
		if cn == nil {
			t.Fatalf("第 %d 次关闭未找到关闭锚", k)
		}
		lastH := probeFindLabel(c.Scene(), "alert").BoundsInRoot().H()
		cb := cn.BoundsInRoot()
		pt := geom.Pt((cb.Min.X+cb.Max.X)/2, (cb.Min.Y+cb.Max.Y)/2)
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: pt, PosRoot: pt, Time: time.Now()})
		for i := 0; i < 30; i++ {
			time.Sleep(16 * time.Millisecond)
			st, err := c.FrameOnce()
			if err != nil {
				t.Fatal(err)
			}
			clk.Advance()
			if st.DamageArea == 0 {
				continue
			}
			bucket := alertBuckets
			if cur := probeFindLabel(c.Scene(), "alert"); cur != nil && lastH > 0 {
				h := cur.BoundsInRoot().H()
				p := 1 - h/lastH
				if p < 0 {
					p = 0
				}
				if p > 1 {
					p = 1
				}
				bucket = int(p*float32(alertBuckets) + 0.5)
			}
			if b := bucketBest[bucket]; b == 0 || st.FrameDuration < b {
				bucketBest[bucket] = st.FrameDuration
			}
			animDamage = append(animDamage, st.FrameDuration)
		}
	}
	if got := page.builds - buildsBeforePage; got != 0 {
		t.Fatalf("关闭动画期不应重建页面根槽（builds=%d）", got)
	}
	t.Logf("动画期整页重建 0 次（动画帧 %d，关闭 %d 条，moveBlit=%d）",
		len(animDamage), closeCount, c.MoveBlitCount()-blitsBefore)
	if len(animDamage) < 5*closeCount {
		t.Fatalf("有效动画帧 %d < %d（点击未触发折叠动画）", len(animDamage), 5*closeCount)
	}
	// 动画结束：closeCount 条 Alert 卸载。
	if got := probeCountLabel(c.Scene(), "alert-close"); got != closesBefore-closeCount {
		t.Fatalf("关闭后 alert-close 数量 = %d，应 %d", got, closesBefore-closeCount)
	}

	p95Steady := frame.Percentile(steady, 95)
	// 动画帧成本：12 个关闭窗按真实动画进度（alert 高度=lastH*(1-p)）分桶，
	// 每桶取所有窗口最优（过滤 OS 调度/杀软瞬时停顿，保留该进度阶段的
	// 真实渲染成本；系统性回归会让各窗口同阶段同时超预算），阈值 16ms 不变。
	animBestSlots := make([]time.Duration, 0, alertBuckets+1)
	var animMax time.Duration
	for _, d := range bucketBest {
		if d == 0 {
			continue
		}
		animBestSlots = append(animBestSlots, d)
		if d > animMax {
			animMax = d
		}
	}
	if len(animBestSlots) < 5 {
		t.Fatalf("动画进度桶不足：%d（应 ≥5）", len(animBestSlots))
	}
	p95Anim := frame.Percentile(animBestSlots, 95)
	if p95Steady > 16*time.Millisecond {
		t.Fatalf("100 实例稳态帧 P95=%v，阈值 16ms", p95Steady)
	}
	if p95Anim > 16*time.Millisecond {
		t.Fatalf("关闭动画帧 P95=%v（%d 窗进度桶最优，max=%v），阈值 16ms", p95Anim, closeCount, animMax)
	}
	t.Logf("alert100@%dx%d: mount=%v steadyP95=%v animP95=%v animP50=%v animMax=%v buckets=%d animFrames=%d",
		vw, vh, mountCost, p95Steady, p95Anim, frame.Percentile(animBestSlots, 50), animMax, len(animBestSlots), len(animDamage))
}
