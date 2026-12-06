package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// clickProbe 是可命中的固定尺寸探针，记录按下次数。
type clickProbe struct {
	w, h   float32
	label  string
	clicks int
	node   *scene.Node
}

func (p *clickProbe) Build(ctx *ui.BuildContext) *scene.Node {
	p.node = scene.Box(scene.BoxSpec{}).SetSize2(p.w, p.h)
	p.node.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: p.label})
	if ctx.Input != nil {
		ctx.Input.Set(p.node, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if ev.Kind == input.PointerDown {
				p.clicks++
			}
			return true
		}})
	}
	return p.node
}

func affixClickAt(t *testing.T, c *wg.Container, p geom.Point) {
	t.Helper()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Pos: p, PosRoot: p, Time: now.Add(10 * time.Millisecond)})
}

// TestAffixFixedContentHitAndZ 固定内容必须可点击，且命中优先于其下方的
// 流内容（固定层在内容之上）。
func TestAffixFixedContentHitAndZ(t *testing.T) {
	top := float32(50)
	pinned := &clickProbe{w: 100, h: 20, label: "affix-btn"}
	under := &clickProbe{w: 100, h: 20, label: "under-btn"}
	a := NewAffix(pinned)
	a.OffsetTop = &top
	page := &multiWidget{parts: []ui.Widget{
		&labelSpacer{h: 350}, a, under, &labelSpacer{h: 600},
	}}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, page)
	vp := sc.view.BoundsInRoot()

	// 未固定基线：点击 under 生效，证明 under 自身可命中。
	scrollTo(t, c, sc, 300) // 占位顶 = 视口顶 + 50（等于边界，不固定）
	if a.Affixed() {
		t.Fatal("边界处不应固定")
	}
	affixClickAt(t, c, geom.Pt(vp.Min.X+20, vp.Min.Y+76)) // under: 内容 y=70..90
	frame(t, c)
	if under.clicks != 1 || pinned.clicks != 0 {
		t.Fatalf("基线命中异常: under=%d affix=%d", under.clicks, pinned.clicks)
	}

	// 固定后：同一区域被固定内容覆盖，点击必须落在固定内容上。
	scrollTo(t, c, sc, 320) // 占位顶 = 视口顶 + 30 → 固定
	frame(t, c)
	if !a.Affixed() {
		t.Fatal("应固定")
	}
	affixClickAt(t, c, geom.Pt(vp.Min.X+20, vp.Min.Y+60)) // 固定项 y=50..70；under 也在该区域
	frame(t, c)
	if pinned.clicks != 1 || under.clicks != 1 {
		t.Fatalf("固定内容命中/层级错误: affix=%d under=%d", pinned.clicks, under.clicks)
	}
}

// TestAffixWheelOverFixedScrolls 指针停在固定内容上滚轮仍应滚动视口
// （事件冒泡到滚动容器，与 antd fixed 元素一致）。
func TestAffixWheelOverFixedScrolls(t *testing.T) {
	top := float32(50)
	a := NewAffix(&clickProbe{w: 100, h: 20, label: "affix-w"})
	a.OffsetTop = &top
	page := &multiWidget{parts: []ui.Widget{
		&labelSpacer{h: 350}, a, &labelSpacer{h: 600},
	}}
	c, sc := mountFixed(t, scene.Vertical, 300, 200, page)
	scrollTo(t, c, sc, 320)
	frame(t, c)
	if !a.Affixed() {
		t.Fatal("应固定")
	}
	vp := sc.view.BoundsInRoot()
	off := sc.Offset
	c.PushEvent(&input.WheelEvent{Pos: geom.Pt(vp.Min.X+20, vp.Min.Y+60), Delta: geom.Pt(0, 120), Time: time.Now()})
	frame(t, c)
	if sc.Offset <= off {
		t.Fatalf("指针在固定内容上滚轮未滚动视口: %.0f → %.0f", off, sc.Offset)
	}
}
