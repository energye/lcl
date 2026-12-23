package widgets

import (
	"testing"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// TestButtonHoverInPlaceVisual 锁定按钮 hover 原地刷：不触发根组件重建，
// 底色/文字/图标颜色一起切到 hover 样式，移出恢复。
func TestButtonHoverInPlaceVisual(t *testing.T) {
	th := theme.Light()
	b := &Button{Text: "Hover", Type: TypePrimary, Size: ui.SizeMedium, Icon: &Icon{Name: "plus"}}
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(800, 600)
	p := &ddHeavyPage{child: b, x: 80, y: 80}
	c.MountWidget(p)
	frame(t, c)
	frame(t, c)
	if p.builds != 1 {
		t.Fatalf("初始 Build 次数=%d", p.builds)
	}
	btn := ddFind(c, "button")
	ddMove(c, btn.BoundsInRoot().Center())
	frame(t, c)
	if p.builds != 1 || ddFind(c, "button") != btn {
		t.Fatalf("按钮 hover 重建了整树：builds=%d 节点更换=%v", p.builds, ddFind(c, "button") != btn)
	}
	if btn.Box() == nil || btn.Box().Fill.Color != th.Color.PrimaryHover {
		t.Fatalf("hover 底色=%+v，期望 PrimaryHover %v", btn.Box(), th.Color.PrimaryHover)
	}
	lab := ddFindIn(btn, "button-label")
	if lab == nil || lab.Text() == nil || lab.Text().Color != th.Color.OnPrimary {
		t.Fatalf("hover 文字色异常：%+v", lab)
	}
	if b.visIcon == nil || b.visIcon.Color != th.Color.OnPrimary {
		t.Fatalf("hover 图标颜色未更新：%+v", b.visIcon)
	}
	ddMove(c, geom.Pt(700, 550))
	frame(t, c)
	if p.builds != 1 {
		t.Fatalf("hover 移出重建了整树：builds=%d", p.builds)
	}
	if btn.Box() == nil || btn.Box().Fill.Color != th.Color.Primary {
		t.Fatalf("移出底色=%+v，期望 Primary %v", btn.Box(), th.Color.Primary)
	}
}

// TestDropdownButtonHoverPreservesCorners 组合按钮悬停原地刷不得丢掉
// DropdownButton 写入的分角圆角。
func TestDropdownButtonHoverPreservesCorners(t *testing.T) {
	th := theme.Light()
	db := NewDropdownButton("Submit", &MenuItem{Key: "1", Label: "项"})
	db.Type = TypePrimary
	db.Trigger = []DropdownTrigger{DropdownClick}
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(800, 600)
	p := &ddHeavyPage{child: db, x: 80, y: 80}
	c.MountWidget(p)
	frame(t, c)
	frame(t, c)
	right := ddFind(c, "dropdown-trigger")
	if right == nil || right.Box() == nil || right.Box().Corners == nil {
		t.Fatal("右钮初始应有分角圆角")
	}
	ddMove(c, right.BoundsInRoot().Center())
	frame(t, c)
	if p.builds != 1 {
		t.Fatalf("右钮 hover 重建了整树：builds=%d", p.builds)
	}
	if right.Box() == nil || right.Box().Corners == nil ||
		right.Box().Corners.TR <= 0 || right.Box().Corners.BR <= 0 ||
		right.Box().Corners.TL != 0 || right.Box().Corners.BL != 0 {
		t.Fatalf("hover 后分角圆角丢失/变形：%+v", right.Box())
	}
	if right.Box().Fill.Color != th.Color.PrimaryHover {
		t.Fatalf("右钮 hover 底色=%v，期望 PrimaryHover", right.Box().Fill.Color)
	}
}
