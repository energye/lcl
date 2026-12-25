package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func TestFloatButtonGroupStaticCircle(t *testing.T) {
	g := &FloatButtonGroup{Children: []ui.Widget{
		&FloatButton{Icon: "plus"},
		&FloatButton{Icon: "minus"},
		&FloatButton{Icon: "close"},
	}}
	c, _, _ := fbStage(t, theme.Light(), g, 400, 300)
	root := fbFind(c, "float-button-group")
	if root == nil {
		t.Fatal("未找到 float-button-group")
	}
	b := root.BoundsInRoot()
	fbNear(t, "组 x", b.Min.X, 400-24-40)
	fbNear(t, "组 y", b.Min.Y, 300-48-152)
	fbNear(t, "组宽", b.W(), 40)
	fbNear(t, "组高", b.H(), 152)
	items := fbAll(c, "float-button")
	if len(items) != 3 {
		t.Fatalf("子按钮数 = %d，期望 3", len(items))
	}
	for i, it := range items {
		ib := it.BoundsInRoot()
		fbNear(t, "子按钮 x", ib.Min.X, b.Min.X)
		fbNear(t, "子按钮 y", ib.Min.Y, b.Min.Y+float32(i)*56)
		fbNear(t, "子按钮宽", ib.W(), 40)
		fbNear(t, "子按钮高", ib.H(), 40)
	}
	if root.Box() != nil && root.Box().Shadow != nil {
		t.Fatal("circle 组不应有容器阴影")
	}
}

func TestFloatButtonGroupStaticSquare(t *testing.T) {
	g := &FloatButtonGroup{Shape: FloatShapeSquare, Children: []ui.Widget{
		&FloatButton{Icon: "plus"},
		&FloatButton{Icon: "minus"},
		&FloatButton{Icon: "close"},
		&FloatButton{Icon: "edit"},
	}}
	c, _, _ := fbStage(t, theme.Light(), g, 400, 300)
	root := fbFind(c, "float-button-group")
	b := root.BoundsInRoot()
	fbNear(t, "方组高", b.H(), 163)
	fbNear(t, "方组 y", b.Min.Y, 300-48-163)
	fbNear(t, "方组宽", b.W(), 40)
	if root.Box() == nil || root.Box().Radius != 8 || root.Box().Shadow == nil {
		t.Fatalf("方组容器应 radius 8 + 阴影: %+v", root.Box())
	}
	items := fbAll(c, "float-button")
	if len(items) != 4 {
		t.Fatalf("子按钮数 = %d，期望 4", len(items))
	}
	wantH := []float32{41, 41, 41, 40}
	for i, it := range items {
		ib := it.BoundsInRoot()
		fbNear(t, "方项高", ib.H(), wantH[i])
		body := it.Children()[0]
		fbNear(t, "body 宽", body.Size().W, 32)
		fbNear(t, "body 高", body.Size().H, 32)
		box := it.Box()
		if box == nil || box.Shadow != nil {
			t.Fatalf("面板项不应自带阴影: %+v", box)
		}
		if i == 0 {
			if box.Corners == nil || box.Corners.TL != 8 || box.Corners.TR != 8 || box.Corners.BL != 0 {
				t.Fatalf("首项角 = %+v", box.Corners)
			}
		}
		if i == 3 {
			if box.Corners == nil || box.Corners.BL != 8 || box.Corners.BR != 8 || box.Corners.TL != 0 {
				t.Fatalf("末项角 = %+v", box.Corners)
			}
		}
		if i < 3 {
			if len(it.Children()) != 2 {
				t.Fatalf("非末项应有分隔线，children=%d", len(it.Children()))
			}
			sep := it.Children()[1]
			if sep.Size().H != 1 || sep.Size().W != 40 {
				t.Fatalf("分隔线尺寸 = %v", sep.Size())
			}
		} else if len(it.Children()) != 1 {
			t.Fatalf("末项不应有分隔线，children=%d", len(it.Children()))
		}
	}
}

func TestFloatButtonGroupShapeOverride(t *testing.T) {
	// 组 shape=square 覆盖子项 shape=circle → 子项按方组面板（body 32×32）渲染。
	child := &FloatButton{Shape: FloatShapeCircle, Icon: "plus"}
	g := &FloatButtonGroup{Shape: FloatShapeSquare, Children: []ui.Widget{child}}
	c, _, _ := fbStage(t, theme.Light(), g, 400, 300)
	items := fbAll(c, "float-button")
	if len(items) != 1 {
		t.Fatalf("子按钮数 = %d", len(items))
	}
	body := items[0].Children()[0]
	fbNear(t, "组覆盖 shape 后 body 宽", body.Size().W, 32)
	fbNear(t, "组覆盖 shape 后 body 高", body.Size().H, 32)
	// 单个子项既是首项也是末项：四角均 8
	box := items[0].Box()
	if box.Corners == nil || box.Corners.TL != 8 || box.Corners.BR != 8 || box.Corners.BL != 8 || box.Corners.TR != 8 {
		t.Fatalf("单子项四角 = %+v", box.Corners)
	}
}

func TestFloatButtonGroupMenuClick(t *testing.T) {
	childClicks := 0
	triggerClicks := 0
	var changes []bool
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerClick,
		Type:    FloatPrimary,
		Icon:    "customer-service",
		Children: []ui.Widget{
			&FloatButton{Icon: "plus", OnClick: func() { childClicks++ }},
			&FloatButton{Icon: "minus", OnClick: func() { childClicks++ }},
		},
		OnOpenChange: func(open bool) { changes = append(changes, open) },
		OnClick:      func() { triggerClicks++ },
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	trig := fbFind(c, "float-button-group-trigger")
	if trig == nil {
		t.Fatal("未找到菜单触发按钮")
	}
	tb := trig.BoundsInRoot()
	fbNear(t, "trigger x", tb.Min.X, 400-24-40)
	fbNear(t, "trigger y", tb.Min.Y, 300-48-40)
	fbClick(t, c, tb.Center())
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	wrap := fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("点击触发后 wrap 未出现")
	}
	wb := wrap.BoundsInRoot()
	fbNear(t, "wrap 宽", wb.W(), 40)
	fbNear(t, "wrap 高", wb.H(), 96)
	fbNear(t, "wrap x", wb.Min.X, tb.Min.X)
	fbNear(t, "wrap 底", wb.Max.Y, tb.Min.Y-16)
	if len(changes) != 1 || !changes[0] {
		t.Fatalf("onOpenChange = %v，期望 [true]", changes)
	}
	if triggerClicks != 1 {
		t.Fatalf("onClick = %d，期望 1", triggerClicks)
	}
	// 点组内子按钮：回调触发、菜单不关闭
	items := fbAll(c, "float-button")
	if len(items) != 2 {
		t.Fatalf("菜单子项数 = %d，期望 2", len(items))
	}
	fbClick(t, c, items[0].BoundsInRoot().Center())
	for i := 0; i < 4; i++ {
		fbFrame(t, c, clk)
	}
	if childClicks != 1 {
		t.Fatalf("子项点击 = %d，期望 1", childClicks)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("点击组内子项不应关闭菜单")
	}
	// 点外部：关闭并穿透（状态回调一次 false）
	off := geom.Pt(10, 10)
	fbClick(t, c, off)
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if len(changes) != 2 || changes[1] {
		t.Fatalf("外点关闭 onOpenChange = %v", changes)
	}
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("外点后菜单应关闭")
	}
	// 再次点击 trigger 打开；点击 trigger 自身关闭（catcher 锚内不误关）
	trig = fbFind(c, "float-button-group-trigger")
	fbClick(t, c, trig.BoundsInRoot().Center())
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("再次点击应打开菜单")
	}
	trig = fbFind(c, "float-button-group-trigger")
	fbClick(t, c, trig.BoundsInRoot().Center())
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("点击 trigger 应关闭菜单")
	}
	if len(changes) != 4 || !changes[2] || changes[3] {
		t.Fatalf("开合回调序列 = %v", changes)
	}
}

func TestFloatButtonGroupMenuHover(t *testing.T) {
	var changes []bool
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerHover,
		Type:    FloatPrimary,
		Icon:    "customer-service",
		Children: []ui.Widget{
			&FloatButton{Icon: "plus"},
			&FloatButton{Icon: "minus"},
		},
		OnOpenChange: func(open bool) { changes = append(changes, open) },
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	tb := fbFind(c, "float-button-group-trigger").BoundsInRoot()
	fbMove(t, c, tb.Center())
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	wrap := fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("hover 进入 trigger 应展开")
	}
	// 移到 wrap 内子项：保持展开
	items := fbAll(c, "float-button")
	fbMove(t, c, items[0].BoundsInRoot().Center())
	for i := 0; i < 5; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("移到菜单项不应关闭")
	}
	// 移到 trigger 与 wrap 之间的 16px 间隙（桥接热区）：保持展开
	gap := geom.Pt(tb.Center().X, tb.Min.Y-8)
	fbMove(t, c, gap)
	for i := 0; i < 5; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("移到间隙桥接区不应关闭")
	}
	// 移出：关闭
	fbMove(t, c, geom.Pt(10, 10))
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("hover 离开后应关闭")
	}
	if len(changes) != 2 || !changes[0] || changes[1] {
		t.Fatalf("hover onOpenChange = %v", changes)
	}
}

func TestFloatButtonGroupControlled(t *testing.T) {
	open := true
	var changes []bool
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerClick,
		Open:    &open,
		Icon:    "customer-service",
		Children: []ui.Widget{
			&FloatButton{Icon: "plus"},
			&FloatButton{Icon: "minus"},
		},
		OnOpenChange: func(o bool) { changes = append(changes, o) },
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("受控 open=true 应展开")
	}
	trig := fbFind(c, "float-button-group-trigger")
	fbClick(t, c, trig.BoundsInRoot().Center())
	for i := 0; i < 8; i++ {
		fbFrame(t, c, clk)
	}
	if len(changes) != 1 || changes[0] {
		t.Fatalf("受控点击回调 = %v，期望 [false]", changes)
	}
	if fbFind(c, "float-button-group-wrap") == nil {
		t.Fatal("受控未更新 Open 前不应关闭")
	}
	open = false
	g.MarkDirty()
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("Open=false 后应关闭")
	}
}

func TestFloatButtonGroupPlacement(t *testing.T) {
	cases := []struct {
		name      string
		placement FloatButtonGroupPlacement
		check     func(t *testing.T, wb, tb geom.Rect)
	}{
		{"top", FloatGroupPlacementTop, func(t *testing.T, wb, tb geom.Rect) {
			fbNear(t, "top wrap 底", wb.Max.Y, tb.Min.Y-16)
			fbNear(t, "top wrap x", wb.Min.X, tb.Min.X)
		}},
		{"bottom", FloatGroupPlacementBottom, func(t *testing.T, wb, tb geom.Rect) {
			fbNear(t, "bottom wrap 顶", wb.Min.Y, tb.Min.Y+40+16)
			fbNear(t, "bottom wrap x", wb.Min.X, tb.Min.X)
		}},
		{"left", FloatGroupPlacementLeft, func(t *testing.T, wb, tb geom.Rect) {
			fbNear(t, "left wrap 右", wb.Max.X, tb.Min.X-16)
			fbNear(t, "left wrap y", wb.Min.Y, tb.Min.Y)
		}},
		{"right", FloatGroupPlacementRight, func(t *testing.T, wb, tb geom.Rect) {
			fbNear(t, "right wrap 左", wb.Min.X, tb.Min.X+40+16)
			fbNear(t, "right wrap y", wb.Min.Y, tb.Min.Y)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			open := true
			g := &FloatButtonGroup{
				Trigger: FloatGroupTriggerClick, Placement: tc.placement, Open: &open,
				Type: FloatPrimary, Icon: "customer-service",
				Children: []ui.Widget{
					&FloatButton{Icon: "plus"},
					&FloatButton{Icon: "minus"},
				},
			}
			c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
			for i := 0; i < 30; i++ {
				fbFrame(t, c, clk)
			}
			wrap := fbFind(c, "float-button-group-wrap")
			if wrap == nil {
				t.Fatal("wrap 未出现")
			}
			tb := fbFind(c, "float-button-group-trigger").BoundsInRoot()
			tc.check(t, wrap.BoundsInRoot(), tb)
		})
	}
	// 方形菜单面板：wrap radius 8 + 阴影；水平方向分隔线在右侧（首项宽 41）
	open := true
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerClick, Placement: FloatGroupPlacementLeft, Open: &open,
		Shape: FloatShapeSquare, Icon: "customer-service",
		Children: []ui.Widget{
			&FloatButton{Icon: "plus"},
			&FloatButton{Icon: "minus"},
		},
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	for i := 0; i < 30; i++ {
		fbFrame(t, c, clk)
	}
	wrap := fbFind(c, "float-button-group-wrap")
	if wrap == nil || wrap.Box() == nil || wrap.Box().Radius != 8 || wrap.Box().Shadow == nil {
		t.Fatalf("方形菜单 wrap 样式异常: %+v", wrap.Box())
	}
	items := fbAll(c, "float-button")
	if len(items) != 2 {
		t.Fatalf("菜单项数 = %d", len(items))
	}
	fbNear(t, "左向面板首项宽", items[0].BoundsInRoot().W(), 41)
	fbNear(t, "左向面板末项宽", items[1].BoundsInRoot().W(), 40)
	if len(items[0].Children()) != 2 || items[0].Children()[1].Size().W != 1 {
		t.Fatal("左向面板首项应有右侧 1px 分隔线")
	}
}

func TestFloatButtonGroupAnimation(t *testing.T) {
	open := true
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerClick, Open: &open, Type: FloatPrimary, Icon: "customer-service",
		Children: []ui.Widget{&FloatButton{Icon: "plus"}, &FloatButton{Icon: "minus"}},
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	// 初始 Build（appear）：动画起点 opacity 0、位移 +40（top 自下而上）
	wrap := fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("open=true 初始应构建 wrap")
	}
	fbNear(t, "appear 初始 opacity", wrap.Opacity(), 0)
	tb := fbFind(c, "float-button-group-trigger").BoundsInRoot()
	wb0 := wrap.BoundsInRoot()
	fbNear(t, "appear 初始 y 偏移", wb0.Max.Y, tb.Min.Y-16+40)
	for i := 0; i < 10; i++ {
		fbFrame(t, c, clk)
	}
	wrap = fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("动画中 wrap 不应消失")
	}
	op := wrap.Opacity()
	if op <= 0.05 || op >= 0.98 {
		t.Fatalf("动画中途 opacity = %.3f，应在 (0.05,0.98)", op)
	}
	for i := 0; i < 20; i++ {
		fbFrame(t, c, clk)
	}
	wrap = fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("动画结束 wrap 应保留")
	}
	fbNear(t, "终态 opacity", wrap.Opacity(), 1)
	wb1 := wrap.BoundsInRoot()
	fbNear(t, "终态 wrap 底", wb1.Max.Y, tb.Min.Y-16)
	// 关闭：leave 动画期间保留 wrap（不可点），结束后移除
	open = false
	g.MarkDirty()
	fbFrame(t, c, clk)
	wrap = fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("leave 动画起始 wrap 应保留")
	}
	for i := 0; i < 10; i++ {
		fbFrame(t, c, clk)
	}
	wrap = fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("leave 动画中途 wrap 不应消失")
	}
	if wrap.Enabled() {
		t.Fatal("leave 动画期间 wrap 应 pointer-events none")
	}
	op = wrap.Opacity()
	if op <= 0.02 || op >= 0.98 {
		t.Fatalf("leave 中途 opacity = %.3f", op)
	}
	for i := 0; i < 20; i++ {
		fbFrame(t, c, clk)
	}
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("leave 动画结束 wrap 应移除")
	}
}

func TestFloatButtonGroupReduceMotion(t *testing.T) {
	open := true
	g := &FloatButtonGroup{
		Trigger: FloatGroupTriggerClick, Open: &open, Type: FloatPrimary, Icon: "customer-service",
		Children: []ui.Widget{&FloatButton{Icon: "plus"}, &FloatButton{Icon: "minus"}},
	}
	c, _, clk := fbStage(t, theme.Light(), g, 400, 300)
	c.SetReduceMotion(true)
	clk.Advance()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	wrap := fbFind(c, "float-button-group-wrap")
	if wrap == nil {
		t.Fatal("reduce motion 下 open 应直接展开")
	}
	fbNear(t, "reduce motion opacity", wrap.Opacity(), 1)
	open = false
	g.MarkDirty()
	fbFrame(t, c, clk)
	if fbFind(c, "float-button-group-wrap") != nil {
		t.Fatal("reduce motion 下关闭应直落（无 leave 帧）")
	}
}
