package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	frameclk "github.com/energye/lcl/wg/frame"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// waveNode 返回按钮节点上的波纹绘制节点（label=wave 的自绘节点）。
func waveNode(n *scene.Node) *scene.Node {
	var found *scene.Node
	n.Walk(func(c *scene.Node) bool {
		if found != nil {
			return false
		}
		if c.Kind() == scene.KindCustomPaint && c.HitSpec().Label == "wave" {
			found = c
			return false
		}
		return true
	})
	return found
}

// wavePage 在首帧 Build 时登记一次波纹（start 由帧时钟给出），用于像素
// 与 Ticker 生命周期测试。
type wavePage struct {
	ui.Base
	b       *Button
	start   time.Duration // 相对帧时钟的起点偏移（负 = 已过去）
	started bool
}

func (p *wavePage) Build(ctx *ui.BuildContext) *scene.Node {
	if !p.started {
		p.started = true
		p.b.wave.pressAt(ui.Now(ctx)+p.start, false)
	}
	st := scene.Stack()
	n := p.b.Build(ctx)
	n.SetStackPosition(geom.Pt(8, 8)).SetPositionKeepSize(true)
	st.Add(n)
	return st
}

func waveSnapshot(t *testing.T, start time.Duration) rasterBacking {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(160, 80)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	c.SetClock(clk)
	c.MountWidget(&wavePage{b: &Button{Text: "P", Size: ui.SizeMedium, Type: TypePrimary}, start: start})
	frame(t, c)
	return c.Snapshot()
}

// TestWaveRingPixels 波纹像素语义：点击后 150ms 按钮左侧 6px 带出现主色
// 光晕；波纹过期（>1.2s）后完全消失（含伤害外扩清理）。
func TestWaveRingPixels(t *testing.T) {
	// 窗口底 = 主题 colorBgLayout（#F5F5F5，2026-12-13 起零值
	// Options.Background 跟随主题）。
	const bgTone = 245
	// 按钮在 (8,8) 32 高；左缘 x=8。spread≈4.7px@150ms → x=6 在环带内。
	img := waveSnapshot(t, -150*time.Millisecond)
	r, g, b := btnRGB(avPix(img, 6, 24))
	if r > bgTone-6 || b < bgTone {
		t.Fatalf("波纹带像素 = (%d,%d,%d)，期望主色光晕（r 明显低于底色 %d）", r, g, b, bgTone)
	}
	// 环外（左缘再远 7px）保持页面底色。
	if r2, g2, b2 := btnRGB(avPix(img, 1, 24)); r2 != bgTone || g2 != bgTone || b2 != bgTone {
		t.Fatalf("环带外像素 = (%d,%d,%d)，期望页面底色 %d", r2, g2, b2, bgTone)
	}
	// 过期：>1.2s 截断后无任何墨迹。
	img2 := waveSnapshot(t, -1500*time.Millisecond)
	if r2, g2, b2 := btnRGB(avPix(img2, 6, 24)); r2 != bgTone || g2 != bgTone || b2 != bgTone {
		t.Fatalf("过期波纹仍有残留 = (%d,%d,%d)", r2, g2, b2)
	}
}

// TestWaveNoWaveSwitch NoWave 主题关闭波纹（antd ConfigProvider wave.disabled
// 等价开关）。
func TestWaveNoWaveSwitch(t *testing.T) {
	th := theme.Default()
	th.NoWave = true
	r := newControlRig()
	r.ctx.Theme = th
	clicks := 0
	b := NewButton("P")
	b.OnClick = func() { clicks++ }
	r.mount(b)
	r.click(20, 16)
	if b.wave.activeCount() != 0 {
		t.Fatalf("NoWave 下波纹数 = %d，期望 0", b.wave.activeCount())
	}
	if clicks != 1 {
		t.Fatalf("NoWave 不应影响点击，实际 %d", clicks)
	}
}

// TestWaveButtonExclusions Button Wave 排除项：text/link 变体、disabled、
// loading（antd Wave disabled={innerLoading}）。
func TestWaveButtonExclusions(t *testing.T) {
	r := newControlRig()
	cases := []struct {
		name string
		b    *Button
	}{
		{"text", &Button{Text: "T", Size: ui.SizeMedium, Type: TypeText}},
		{"link", &Button{Text: "L", Size: ui.SizeMedium, Type: TypeLink}},
		{"disabled", &Button{Text: "D", Size: ui.SizeMedium, Disabled: true}},
		{"loading", &Button{Text: "G", Size: ui.SizeMedium, Loading: true}},
	}
	for _, c := range cases {
		r.mount(c.b)
		r.click(20, 16)
		if c.b.wave.activeCount() != 0 {
			t.Errorf("%s 不应出现波纹，active=%d", c.name, c.b.wave.activeCount())
		}
	}
	// 普通按钮出现波纹。
	p := NewButton("P")
	r.mount(p)
	r.click(20, 16)
	if p.wave.activeCount() != 1 {
		t.Fatalf("普通按钮波纹数 = %d，期望 1", p.wave.activeCount())
	}
}

// TestWaveControlTriggers Checkbox（仅勾上）/ Radio（每次点击）/
// Switch 的波纹触发语义。
func TestWaveControlTriggers(t *testing.T) {
	r := newControlRig()
	cb := NewCheckbox("c", false)
	r.mount(cb)
	r.click(8, 8)
	if !cb.Checked || cb.wave.activeCount() != 1 {
		t.Fatalf("勾上：checked=%v wave=%d，期望 1", cb.Checked, cb.wave.activeCount())
	}
	before := cb.wave.activeCount()
	r.click(8, 8)
	if cb.Checked {
		t.Fatal("第二次点击应取消勾选")
	}
	if cb.wave.activeCount() != before {
		t.Fatalf("取消勾选不应新增波纹：%d → %d", before, cb.wave.activeCount())
	}

	rd := NewRadio("r", false)
	r.mount(rd)
	r.click(8, 8)
	if !rd.Checked || rd.wave.activeCount() != 1 {
		t.Fatalf("Radio 首次点击 wave=%d，期望 1", rd.wave.activeCount())
	}
	r.click(8, 8) // 已选中：状态不变但波纹照常
	if rd.wave.activeCount() != 2 {
		t.Fatalf("Radio 重复点击 wave=%d，期望 2", rd.wave.activeCount())
	}

	sw := NewSwitch(false)
	r.mount(sw)
	r.click(22, 11)
	if !sw.On || sw.wave.activeCount() != 1 {
		t.Fatalf("Switch 切换 wave=%d，期望 1", sw.wave.activeCount())
	}

	g := &RadioGroup{Options: []string{"A", "B"}, Value: "A", OptionType: RadioOptionButton}
	gn := r.mount(g)
	_ = gn
	// 点击第二个按钮（索引 1）：波纹计数 +1。
	r.click(gn.BoundsInRoot().Max.X-10, 16)
	if g.btnWave("B").activeCount() != 1 {
		t.Fatalf("Radio.Button 波纹数 = %d，期望 1", g.btnWave("B").activeCount())
	}
}

// TestWaveTickerLifecycle Ticker 生命周期：波纹节点存在期间逐帧重绘，
// 结束（1.2s 截断）时注销回调、重建移除节点，窗口回到零帧静止（C14）。
func TestWaveTickerLifecycle(t *testing.T) {
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(160, 80)
	clk := frameclk.NewManualClock(0, frameclk.DefaultStep)
	c.SetClock(clk)
	btn := &Button{Text: "P", Size: ui.SizeMedium, Type: TypePrimary}
	c.MountWidget(&wavePage{b: btn, start: 0})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	clk.Advance()
	if _, ok := locateWave(c); !ok {
		t.Fatal("首帧应含波纹节点")
	}
	// 推进到 1.4s：波纹结束 → 回调注销 + 重建移除节点 → 窗口静止。
	for i := 0; i < 100; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
		if i > 20 {
			if _, ok := locateWave(c); !ok {
				break
			}
		}
	}
	if _, ok := locateWave(c); ok {
		t.Fatal("1.2s 后波纹节点应被移除")
	}
	// 结束帧可能遗留一次呈现请求；补泵两帧后必须回到零帧（C14）。
	for i := 0; i < 3 && c.FramePending(); i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		clk.Advance()
	}
	if c.FramePending() {
		t.Fatal("波纹结束后窗口应回到零帧静止（C14）")
	}
}

func locateWave(c *wg.Container) (*scene.Node, bool) {
	var found *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if found != nil {
			return false
		}
		if n.Kind() == scene.KindCustomPaint && n.HitSpec().Label == "wave" {
			found = n
			return false
		}
		return true
	})
	return found, found != nil
}
