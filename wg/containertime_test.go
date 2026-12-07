package wg

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// timeProbe 每帧经 AfterLayout 记录帧时钟快照与媒体偏好（动画相位数据源）。
type timeProbe struct {
	dirty  bool
	builds int
	rm     bool
	ctx    *ui.BuildContext
	nows   []time.Duration
}

func (p *timeProbe) Dirty() bool   { return p.dirty }
func (p *timeProbe) SetDirtyOnly() { p.dirty = true }
func (p *timeProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.dirty = false
	p.builds++
	p.ctx = ctx
	p.rm = ctx.Media.ReduceMotion
	if ctx.AfterLayout != nil {
		ctx.AfterLayout(p, func() {
			// 同一帧内两次读取必须同值（帧快照语义）。
			p.nows = append(p.nows, ui.Now(ctx), ui.Now(ctx))
		})
	}
	return scene.Box(scene.BoxSpec{}).SetSize2(40, 20)
}

// TestFrameNowStablePerFrame 帧时钟快照：每帧取一次，帧内恒定；manual
// 时钟可完全确定复现（不再由各组件各自 time.Now 漂移）。
func TestFrameNowStablePerFrame(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(200, 100)
	mc := frame.NewManualClock(100*time.Millisecond, frame.DefaultStep)
	c.clock = mc
	p := &timeProbe{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	mc.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(p.nows) != 4 {
		t.Fatalf("钩子采样 %d 次，应 4（2 帧 × 2）", len(p.nows))
	}
	if p.nows[0] != 100*time.Millisecond || p.nows[1] != 100*time.Millisecond {
		t.Fatalf("首帧快照 = %v/%v，应同为 100ms", p.nows[0], p.nows[1])
	}
	want := 100*time.Millisecond + frame.DefaultStep
	if p.nows[2] != want || p.nows[3] != want {
		t.Fatalf("第二帧快照 = %v/%v，应同为 %v", p.nows[2], p.nows[3], want)
	}
}

// TestReduceMotionEnvOverride WG_REDUCE_MOTION=1 强制减少动效：
// MediaQuery 置位且 ctx.Motion 归零（等价 antd motion:false）。
func TestReduceMotionEnvOverride(t *testing.T) {
	t.Setenv("WG_REDUCE_MOTION", "1")
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(200, 100)
	if !c.ReduceMotion() {
		t.Fatal("WG_REDUCE_MOTION=1 未生效")
	}
	p := &timeProbe{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if !p.rm {
		t.Fatal("BuildContext.Media.ReduceMotion 未置位")
	}
	if got := p.ctx.Motion(200 * time.Millisecond); got != 0 {
		t.Fatalf("ctx.Motion(200ms) = %v，应归零", got)
	}
}

// TestSetReduceMotionRebuilds 运行期切换偏好必须重建内容树（组件重新
// 读取 ctx.Motion），并在下一次 Build 生效。
func TestSetReduceMotionRebuilds(t *testing.T) {
	t.Setenv("WG_REDUCE_MOTION", "0")
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(200, 100)
	p := &timeProbe{}
	c.MountWidget(p)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.rm || p.builds != 1 {
		t.Fatalf("初始 rm=%v builds=%d，应 false/1", p.rm, p.builds)
	}
	c.SetReduceMotion(true)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if !p.rm || p.builds != 2 {
		t.Fatalf("切换后 rm=%v builds=%d，应 true/2（触发重建）", p.rm, p.builds)
	}
	c.SetReduceMotion(false)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if p.rm || p.builds != 3 {
		t.Fatalf("切回后 rm=%v builds=%d，应 false/3", p.rm, p.builds)
	}
}

// tickerProbe 逐帧回调只标子节点脏：伤害区应收敛到子节点矩形，
// 且动画期零重建（tickerProbe 是重页动画的正确驱动通道）。
type tickerProbe struct {
	dirty  bool
	builds int
	nows   []time.Duration
	target *scene.Node
}

func (p *tickerProbe) Dirty() bool   { return p.dirty }
func (p *tickerProbe) SetDirtyOnly() { p.dirty = true }
func (p *tickerProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.dirty = false
	p.builds++
	root := scene.Stack().SetSize2(400, 300)
	child := scene.Box(scene.BoxSpec{}).SetSize2(40, 40)
	child.SetPositionKeepSize(true)
	child.SetStackPosition(geom.Pt(10, 10))
	root.Add(child)
	p.target = child
	if ctx.Ticker != nil {
		ctx.Ticker(p, func(now time.Duration) {
			p.nows = append(p.nows, now)
			if p.target != nil {
				p.target.MarkNeedsPaint()
			}
			if len(p.nows) >= 3 {
				ctx.Ticker(p, nil) // 动画结束即注销（无 60Hz 空转）
			}
		})
	}
	return root
}

// TestTickerSelectiveDamage 逐帧回调在帧内执行、拿帧时钟快照；只重画
// 回调标记的节点（伤害区=子节点矩形），动画期不重建。
func TestTickerSelectiveDamage(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)
	mc := frame.NewManualClock(0, frame.DefaultStep)
	c.clock = mc
	p := &tickerProbe{}
	c.MountWidget(p)                         // Mount 即 Build：登记 ticker（不在帧内）
	if _, err := c.FrameOnce(); err != nil { // 第 1 帧：ticker 首拍 now=0
		t.Fatal(err)
	}
	if len(p.nows) != 1 || p.nows[0] != 0 {
		t.Fatalf("ticker 首拍 = %v，应 [0]", p.nows)
	}
	mc.Advance()
	st, err := c.FrameOnce() // 第 2 帧：ticker 标子节点脏
	if err != nil {
		t.Fatal(err)
	}
	if len(p.nows) != 2 || p.nows[1] != frame.DefaultStep {
		t.Fatalf("ticker 帧时钟 = %v，应 [0 %v]", p.nows, frame.DefaultStep)
	}
	if st.DamageArea > 5000 {
		t.Fatalf("伤害区 = %v，应收敛到子节点矩形（~1764）", st.DamageArea)
	}
	mc.Advance()
	if _, err := c.FrameOnce(); err != nil { // 第 3 帧：第 3 次回调后注销
		t.Fatal(err)
	}
	if len(p.nows) != 3 {
		t.Fatalf("回调次数 = %d，应 3", len(p.nows))
	}
	mc.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if len(p.nows) != 3 {
		t.Fatalf("注销后仍回调：%d 次", len(p.nows))
	}
	if p.builds != 1 {
		t.Fatalf("动画期重建 %d 次，必须 paint-only", p.builds)
	}
}
