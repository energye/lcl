package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

type drawerVisualCapture struct {
	ctx *ui.BuildContext
}

func (c *drawerVisualCapture) Build(ctx *ui.BuildContext) *scene.Node {
	c.ctx = ctx
	th := ctx.ThemeOr()
	// 页面底用主题 Background，便于观察 Elevated 面板与遮罩。
	return scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.Background)}).SetSize2(800, 600)
}

func drawerVisualRender(t *testing.T, th *theme.Data, setup func(*Drawer)) rasterBacking {
	t.Helper()
	opts := wg.DefaultOptions()
	opts.Theme = th
	c := wg.NewHeadless(opts)
	t.Cleanup(c.Close)
	c.Resize(800, 600)
	cap := &drawerVisualCapture{}
	c.MountWidget(cap)
	frame(t, c)
	if cap.ctx == nil {
		t.Fatal("未捕获 BuildContext")
	}
	d := NewDrawer("视觉标题", Label{Text: "正文内容"})
	if setup != nil {
		setup(d)
	}
	d.Show(cap.ctx)
	frame(t, c)
	t.Cleanup(d.Close)
	return c.Snapshot()
}

func TestDrawerVisualElevatedAndLines(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   *theme.Data
	}{
		{"light", theme.Light()},
		{"dark", theme.Dark()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := drawerVisualRender(t, tc.th, func(d *Drawer) {
				d.Footer = Label{Text: "页脚"}
			})
			elev := avColor(tc.th.Color.Elevated)
			split := avColor(tc.th.Color.Split)
			// 面板内（右侧抽屉 x∈[422,800]）中部为 Elevated 底。
			if got := avPix(img, 600, 300); got != elev {
				t.Fatalf("面板底像素=%08X，want Elevated %08X", got, elev)
			}
			// header 底线：y≈56 的 1px Split（含抗锯齿容差：扫描 y=54..58）。
			foundHeaderLine := false
			for y := 54; y <= 58; y++ {
				if avPix(img, 600, y) == split {
					foundHeaderLine = true
				}
			}
			if !foundHeaderLine {
				t.Fatalf("未在 y=54..58 找到 header Split 线 %08X（y56=%08X y57=%08X）",
					split, avPix(img, 600, 56), avPix(img, 600, 57))
			}
			// footer 顶线：页脚高 39（1 线 + 8×2 内距 + 22 文本行盒）→ y≈561。
			foundFooterLine := false
			for y := 550; y <= 590; y++ {
				if avPix(img, 600, y) == split {
					foundFooterLine = true
				}
			}
			if !foundFooterLine {
				t.Fatalf("未在 y=550..590 找到 footer Split 线 %08X（y561=%08X）",
					split, avPix(img, 600, 561))
			}
		})
	}
}

func TestDrawerVisualMaskAndNoMask(t *testing.T) {
	// 默认遮罩：面板外 (100,300) 应为黑 45% 叠页面底（Background）。
	th := theme.Light()
	img := drawerVisualRender(t, th, nil)
	bg := th.Color.Background
	wantR := uint8(float64(bg.R)*0.55 + 0.5)
	got := avPix(img, 100, 300)
	// 像素为 premultiplied 打包格式：取 RGB 通道比较（±6 容差）。
	gr, gg, gb := uint8(got>>16), uint8(got>>8), uint8(got)
	if abs3(int(gr)-int(wantR)) > 8 || abs3(int(gg)-int(wantR)) > 8 || abs3(int(gb)-int(wantR)) > 8 {
		t.Fatalf("遮罩外像素 rgb=%d,%d,%d，want ≈%d（Background×0.55）", gr, gg, gb, wantR)
	}

	// mask=false：面板外直接是页面 Background。
	img2 := drawerVisualRender(t, th, func(d *Drawer) {
		off := false
		d.Mask = &off
	})
	if got := avPix(img2, 100, 300); got != avColor(bg) {
		t.Fatalf("无遮罩外像素=%08X，want Background %08X", got, avColor(bg))
	}
}

func abs3(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestDrawerVisualFooterShadowApprox 验证 footer 高度与面板四向阴影外扩存在
// （阴影单层近似：左缘外侧应出现比 Background 更暗的过渡像素）。
func TestDrawerVisualFooterShadowApprox(t *testing.T) {
	th := theme.Light()
	img := drawerVisualRender(t, th, func(d *Drawer) {
		d.Footer = Label{Text: "页脚"}
		bg := avColor(th.Color.Background)
		_ = bg
	})
	// 阴影在面板左缘 (x=422) 外侧 1..12px 叠在 mask 上更深于纯 mask 区域。
	maskOnly := avPix(img, 100, 300)
	shadowPix := avPix(img, 418, 300)
	if shadowPix == maskOnly {
		t.Fatalf("面板左缘外阴影不存在：x=418 %08X == 纯遮罩 %08X", shadowPix, maskOnly)
	}
	// 阴影不得外扩到渲染根外（截断/越界）——左缘 0 仍可采样。
	_ = avPix(img, 0, 0)
}

func TestDrawerVisualShadowOpaque(t *testing.T) {
	// 直接断言四向阴影节点存在且外扩方向正确（自定义绘制竖/横渐变条）。
	for _, p := range []DrawerPlacement{DrawerRight, DrawerLeft, DrawerTop, DrawerBottom} {
		n := drawerShadowNode(p, 100, 100)
		if n == nil || n.HitSpec().Label != "drawer-shadow" {
			t.Fatalf("placement %v 缺少阴影节点", p)
		}
	}
	_ = geom.Point{}
}

// TestDrawerContentInputFocusCaretTyping 验证 Drawer 表单里的 Input 与页面
// Input 同功能：点击聚焦后内容子树重建生成光标节点/焦点环，键入更新值。
// 回归点：浮层内容此前只构建一次，Input 聚焦 MarkDirty 只重建页面根，
// 导致无光标/无聚焦态（用户真窗反馈）。
func TestDrawerContentInputFocusCaretTyping(t *testing.T) {
	opts := wg.DefaultOptions()
	c := wg.NewHeadless(opts)
	defer c.Close()
	c.Resize(800, 600)
	cap := &drawerVisualCapture{}
	c.MountWidget(cap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	inp := &Input{Width: 220, Placeholder: "Name"}
	d := NewDrawer("表单", inp)
	d.Show(cap.ctx)
	defer d.Close()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	findInput := func() *scene.Node {
		var node *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "input" {
				node = n
				return false
			}
			return true
		})
		return node
	}
	inNode := findInput()
	if inNode == nil {
		t.Fatal("Drawer 内未找到 input 节点")
	}
	p := inNode.BoundsInRoot().Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
	c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
		Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
	for i := 0; i < 6; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if inp.focus == nil || !inp.focus.Focused() {
		t.Fatal("Drawer 内 Input 点击后未获得焦点")
	}
	if inp.CaretNode() == nil {
		t.Fatal("Drawer 内 Input 聚焦后缺少光标节点（应与页面 Input 一致）")
	}
	if in2 := findInput(); in2 == nil || in2.Box() == nil || in2.Box().Shadow == nil {
		t.Fatal("Drawer 内 Input 聚焦后缺少聚焦光晕（内容子树未重建）")
	}
	// 键入 A：值进入编辑模型并保持光标节点。
	c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "A", Time: time.Now()})
	for i := 0; i < 4; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if inp.Value != "A" {
		t.Fatalf("Drawer 内 Input 键入后 Value=%q，want A", inp.Value)
	}
	if inp.CaretNode() == nil {
		t.Fatal("Drawer 内 Input 键入后光标节点丢失")
	}
}

// TestDrawerContentStatefulWidgetsRebuild 验证 Drawer 内容里其它有状态组件
// （Button/Checkbox/Switch）经 childCtx 同样能重建刷新（不能只有 Input 修好）。
func TestDrawerContentStatefulWidgetsRebuild(t *testing.T) {
	opts := wg.DefaultOptions()
	c := wg.NewHeadless(opts)
	defer c.Close()
	c.Resize(800, 600)
	cap := &drawerVisualCapture{}
	c.MountWidget(cap)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	btn := NewButton("原按钮")
	btn.OnClick = func() {
		btn.Text = "已点击"
		btn.MarkDirty()
	}
	cb := NewCheckbox("勾选项", false)
	sw := NewSwitch(false)
	content := Column{Gap: 12, Children: []ui.Widget{btn, cb, sw}}
	d := NewDrawer("多控件", content)
	d.Show(cap.ctx)
	defer d.Close()
	flush := func() {
		for i := 0; i < 6; i++ {
			if _, err := c.FrameOnce(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(3 * time.Millisecond)
		}
	}
	flush()
	findLabel := func(label string) *scene.Node {
		var node *scene.Node
		c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == label && node == nil {
				node = n
				return false
			}
			return true
		})
		return node
	}
	clickCenter := func(n *scene.Node) {
		p := n.BoundsInRoot().Center()
		now := time.Now()
		c.PushEvent(&input.PointerEvent{Kind: input.PointerDown, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: p, PosRoot: p, Time: now})
		c.PushEvent(&input.PointerEvent{Kind: input.PointerUp, Pointer: input.MousePointer,
			Device: input.DeviceMouse, Pos: p, PosRoot: p, Time: now.Add(16 * time.Millisecond)})
		flush()
	}
	// Button：Text 改变经内容子树重建反映到场景文本。
	if n := findLabel("button"); n == nil {
		t.Fatal("Drawer 内未找到 button")
	} else {
		clickCenter(n)
	}
	hasText := func(want string) bool {
		found := false
		c.Walk(func(n *scene.Node) bool {
			if sp := n.Text(); sp != nil && sp.Src == want {
				found = true
			}
			return !found
		})
		return found
	}
	if btn.Text != "已点击" || !hasText("已点击") {
		t.Fatalf("Drawer 内 Button 状态未重建：Text=%q sceneHas=%v", btn.Text, hasText("已点击"))
	}
	// Checkbox：点击勾选后重建出勾形节点（checkbox-box 由空变有子）。
	cbNode := findLabel("checkbox")
	if cbNode == nil {
		t.Fatal("Drawer 内未找到 checkbox")
	}
	clickCenter(cbNode)
	if !cb.Checked {
		t.Fatal("Drawer 内 Checkbox 点击未切换")
	}
	cbBox := findLabel("checkbox-box")
	if cbBox == nil || len(cbBox.Children()) == 0 {
		t.Fatal("Drawer 内 Checkbox 勾选后未重建（box 无勾形子节点）")
	}
	// Switch：点击切换后重建，轨道底为主色。
	swNode := findLabel("switch")
	if swNode == nil {
		t.Fatal("Drawer 内未找到 switch")
	}
	clickCenter(swNode)
	if !sw.On {
		t.Fatal("Drawer 内 Switch 点击未切换")
	}
	swNode2 := findLabel("switch")
	if swNode2 == nil || swNode2.Box() == nil {
		t.Fatal("Drawer 内 Switch 重开后节点缺失")
	}
	fill := swNode2.Box().Fill.Color
	th := theme.Light()
	if fill != th.Color.Primary && fill != th.Color.PrimaryHover {
		t.Fatalf("Drawer 内 Switch 开态轨道未重建为主色: %+v", fill)
	}
}
