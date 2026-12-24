package widgets

import (
	"strings"
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

func emptyStrPtr(s string) *string { return &s }

// emptyBuild 把 Empty 放进指定宽（<=0 无界）的纵向列中布局，返回列与子树。
func emptyBuild(t *testing.T, th *theme.Data, e Empty, parentW float32) (*scene.Node, *scene.Node) {
	t.Helper()
	col := scene.Flex(scene.Vertical, 0)
	if parentW > 0 {
		col.SetWidth(parentW)
	}
	n := e.Build(&ui.BuildContext{Theme: th})
	col.Add(n)
	col.Layout(scene.Unbounded())
	return col, n
}

func emptyNode(n *scene.Node, label string) *scene.Node {
	var out *scene.Node
	n.Walk(func(x *scene.Node) bool {
		if out == nil && x.HitSpec().Label == label {
			out = x
		}
		return true
	})
	return out
}

func emptyNear(a, b, tol float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= tol
}

func TestEmptyDefaultLayout(t *testing.T) {
	th := theme.Light()
	_, outer := emptyBuild(t, th, Empty{}, 600)
	root := emptyNode(outer, "empty")
	img := emptyNode(outer, "empty-image")
	desc := emptyNode(outer, "empty-description")
	if root == nil || img == nil || desc == nil {
		t.Fatalf("锚缺失: root=%v image=%v desc=%v", root != nil, img != nil, desc != nil)
	}
	rb := root.BoundsInRoot()
	if !emptyNear(rb.W(), 584, 0.01) || !emptyNear(rb.H(), 130, 0.01) {
		t.Fatalf("根内容盒 = %.2v×%.2v，应 584×130", rb.W(), rb.H())
	}
	if !emptyNear(rb.Min.X, 8, 0.01) {
		t.Fatalf("根左缘 = %.2f，应 8（margin-inline 8）", rb.Min.X)
	}
	ib := img.BoundsInRoot()
	if !emptyNear(ib.W(), 584, 0.01) || !emptyNear(ib.H(), 100, 0.01) || !emptyNear(ib.Min.Y, rb.Min.Y, 0.01) {
		t.Fatalf("图区 = %+v，应 584×100 贴根顶", ib)
	}
	db := desc.BoundsInRoot()
	if !emptyNear(db.W(), 584, 0.01) || !emptyNear(db.H(), 22, 0.01) || !emptyNear(db.Min.Y-rb.Min.Y, 108, 0.01) {
		t.Fatalf("描述盒 = %+v（相对根 y=%.2f），应 584×22 / y=108", db, db.Min.Y-rb.Min.Y)
	}
	sp := desc.Text()
	if sp == nil || sp.Src != "暂无数据" {
		t.Fatalf("默认描述 = %+v，应「暂无数据」", sp)
	}
	if sp.Color != th.Color.TextDescription {
		t.Fatalf("描述色 = %+v，应 TextDescription %+v", sp.Color, th.Color.TextDescription)
	}
	if sp.Layout == nil || sp.Layout.Align != text.AlignCenter || !emptyNear(sp.Layout.LineHeight, 22, 0.01) {
		t.Fatalf("描述排版 = align %v lineHeight %v，应 AlignCenter/22", sp.Layout.Align, sp.Layout.LineHeight)
	}
	if len(sp.Layout.Lines) != 1 {
		t.Fatalf("默认文案行数 = %d，应 1", len(sp.Layout.Lines))
	}
	if sp.Layout.Size.W > 584 {
		t.Fatalf("默认文案行宽 %.2f 超过根宽", sp.Layout.Size.W)
	}
	if !emptyNear(desc.Size().W, 584, 0.01) {
		t.Fatalf("描述节点宽 = %.2f，应为根宽 584（对齐生效盒）", desc.Size().W)
	}
}

func TestEmptySimpleLayout(t *testing.T) {
	th := theme.Light()
	col, outer := emptyBuild(t, th, Empty{Image: EmptyImageSimple}, 600)
	root := emptyNode(outer, "empty")
	img := emptyNode(outer, "empty-image")
	desc := emptyNode(outer, "empty-description")
	rb := root.BoundsInRoot()
	if !emptyNear(rb.W(), 584, 0.01) || !emptyNear(rb.H(), 70, 0.01) {
		t.Fatalf("simple 根 = %.2v×%.2v，应 584×70（40 图 + 8 + 22）", rb.W(), rb.H())
	}
	if !emptyNear(rb.Min.Y, 32, 0.01) {
		t.Fatalf("simple 根顶 = %.2f，应 32（.ant-empty-normal margin-block）", rb.Min.Y)
	}
	if !emptyNear(col.Size().H, 134, 0.01) {
		t.Fatalf("simple 占用高 = %.2f，应 32+70+32=134", col.Size().H)
	}
	if ib := img.BoundsInRoot(); !emptyNear(ib.H(), 40, 0.01) || !emptyNear(ib.W(), 584, 0.01) {
		t.Fatalf("simple 图区 = %+v，应 584×40", ib)
	}
	if !emptyNear(desc.BoundsInRoot().Min.Y-rb.Min.Y, 48, 0.01) {
		t.Fatalf("simple 描述相对根 y=%.2f，应 48（40 图 + 8）", desc.BoundsInRoot().Min.Y-rb.Min.Y)
	}
}

func TestEmptyDescriptionTriState(t *testing.T) {
	th := theme.Light()
	cases := []struct {
		name    string
		desc    *string
		wantTxt string
		wantH   float32
	}{
		{"nil默认", nil, "暂无数据", 130},
		{"空串隐藏", emptyStrPtr(""), "", 100},
		{"空白隐藏", emptyStrPtr("  \n\t "), "", 100},
		{"自定义", emptyStrPtr("空空如也"), "空空如也", 130},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, outer := emptyBuild(t, th, Empty{Description: c.desc}, 600)
			root := emptyNode(outer, "empty")
			desc := emptyNode(outer, "empty-description")
			if !emptyNear(root.BoundsInRoot().H(), c.wantH, 0.01) {
				t.Fatalf("根高 = %.2f，应 %.0f", root.BoundsInRoot().H(), c.wantH)
			}
			if c.wantTxt == "" {
				if desc != nil {
					t.Fatalf("隐藏态仍渲染描述节点")
				}
				return
			}
			if desc == nil || desc.Text() == nil || desc.Text().Src != c.wantTxt {
				t.Fatalf("描述节点 = %+v，应文本 %q", desc, c.wantTxt)
			}
		})
	}
}

func TestEmptyDescriptionWrapCentered(t *testing.T) {
	th := theme.Light()
	long := strings.Repeat("长描述文本", 8)
	_, outer := emptyBuild(t, th, Empty{Description: &long}, 300)
	root := emptyNode(outer, "empty")
	desc := emptyNode(outer, "empty-description")
	if !emptyNear(root.BoundsInRoot().W(), 284, 0.01) {
		t.Fatalf("窄父级根宽 = %.2f，应 284", root.BoundsInRoot().W())
	}
	sp := desc.Text()
	lay := sp.Layout
	if len(lay.Lines) < 2 {
		t.Fatalf("长描述未换行: 行数 %d", len(lay.Lines))
	}
	if !emptyNear(desc.BoundsInRoot().H(), float32(len(lay.Lines))*22, 0.01) {
		t.Fatalf("长描述高 = %.2f，应 %d 行 ×22", desc.BoundsInRoot().H(), len(lay.Lines))
	}
	for i := range lay.Lines {
		if x := lay.LineX(i); x < -0.01 || x+lay.Lines[i].Width > 284+0.01 {
			t.Fatalf("第 %d 行居中越界: x=%.2f w=%.2f", i, x, lay.Lines[i].Width)
		}
		if lay.Lines[i].Width > 284+0.01 {
			t.Fatalf("第 %d 行宽 %.2f 超根宽", i, lay.Lines[i].Width)
		}
	}
}

func TestEmptyFooterLayout(t *testing.T) {
	th := theme.Light()
	child := Spacer{Width: 64, Height: 32}
	cases := []struct {
		name      string
		e         Empty
		wantRootH float32
		wantFootY float32
	}{
		{"描述+底部", Empty{Child: child}, 178, 146},
		{"无描述+底部", Empty{Description: emptyStrPtr(""), Child: child}, 148, 116},
		{"simple+底部", Empty{Image: EmptyImageSimple, Child: child}, 118, 86},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, outer := emptyBuild(t, th, c.e, 600)
			root := emptyNode(outer, "empty")
			foot := emptyNode(outer, "empty-footer")
			if foot == nil {
				t.Fatalf("缺 empty-footer")
			}
			rb := root.BoundsInRoot()
			fb := foot.BoundsInRoot()
			if !emptyNear(rb.H(), c.wantRootH, 0.01) {
				t.Fatalf("根高 = %.2f，应 %.0f", rb.H(), c.wantRootH)
			}
			if !emptyNear(fb.Min.Y-rb.Min.Y, c.wantFootY, 0.01) {
				t.Fatalf("footer 相对根 y = %.2f，应 %.0f", fb.Min.Y-rb.Min.Y, c.wantFootY)
			}
			if !emptyNear(fb.H(), 32, 0.01) || !emptyNear(fb.W(), 584, 0.01) {
				t.Fatalf("footer 盒 = %.0f×%.0f，应 584×32", fb.W(), fb.H())
			}
			ch := foot.Children()[0].BoundsInRoot()
			if !emptyNear(ch.Min.X-rb.Min.X, (584-64)/2, 0.01) {
				t.Fatalf("底部内容未水平居中: x=%.2f", ch.Min.X-rb.Min.X)
			}
		})
	}
	// Button 作为 children：文本存在且 centered footer。
	_, outer := emptyBuild(t, th, Empty{Child: NewButton("立即创建")}, 600)
	if ft := emptyNode(outer, "empty-footer"); ft == nil || !strings.Contains(emptyTextAll(ft), "立即创建") {
		t.Fatalf("Button children 未渲染进 footer")
	}
}

func emptyTextAll(n *scene.Node) string {
	var sb strings.Builder
	n.Walk(func(x *scene.Node) bool {
		if sp := x.Text(); sp != nil {
			sb.WriteString(sp.Src)
		}
		return true
	})
	return sb.String()
}

func TestEmptyImageHeightWidthAndUnbounded(t *testing.T) {
	th := theme.Light()
	// ImageHeight 覆盖（simple 60 → 图 60 + 8 + 22 = 90）
	col, outer := emptyBuild(t, th, Empty{Image: EmptyImageSimple, ImageHeight: 60}, 600)
	root := emptyNode(outer, "empty")
	img := emptyNode(outer, "empty-image")
	if !emptyNear(root.BoundsInRoot().H(), 90, 0.01) || !emptyNear(img.BoundsInRoot().H(), 60, 0.01) {
		t.Fatalf("ImageHeight=60 根高 %.0f 图高 %.0f，应 90/60", root.BoundsInRoot().H(), img.BoundsInRoot().H())
	}
	if !emptyNear(col.Size().H, 154, 0.01) {
		t.Fatalf("ImageHeight=60 simple 占用高 = %.0f，应 32+90+32=154", col.Size().H)
	}
	// Width 显式：根内容宽 = Width，外层含左右 8。
	_, outer = emptyBuild(t, th, Empty{Width: 300}, 600)
	root = emptyNode(outer, "empty")
	if !emptyNear(root.BoundsInRoot().W(), 300, 0.01) {
		t.Fatalf("Width=300 根宽 = %.0f", root.BoundsInRoot().W())
	}
	if !emptyNear(outer.Size().W, 316, 0.01) {
		t.Fatalf("Width=300 外层宽 = %.0f，应 316", outer.Size().W)
	}
	// 无界父级收缩：默认图 max-content = 184，simple = 64。
	_, outer = emptyBuild(t, th, Empty{}, 0)
	root = emptyNode(outer, "empty")
	if !emptyNear(root.Size().W, 184, 0.01) || !emptyNear(outer.Size().W, 200, 0.01) {
		t.Fatalf("无界默认收缩 root=%.0f outer=%.0f，应 184/200", root.Size().W, outer.Size().W)
	}
	_, outer = emptyBuild(t, th, Empty{Image: EmptyImageSimple}, 0)
	root = emptyNode(outer, "empty")
	if !emptyNear(root.Size().W, 64, 0.01) || !emptyNear(outer.Size().W, 80, 0.01) {
		t.Fatalf("无界 simple 收缩 root=%.0f outer=%.0f，应 64/80", root.Size().W, outer.Size().W)
	}
}

func TestEmptyDarkTheme(t *testing.T) {
	th := theme.Dark()
	_, outer := emptyBuild(t, th, Empty{}, 600)
	img := emptyNode(outer, "empty-image")
	if img == nil || !emptyNear(img.Opacity(), 0.65, 0.001) {
		t.Fatalf("暗色默认图 opacity = %v，应 0.65", img.Opacity())
	}
	desc := emptyNode(outer, "empty-description")
	if desc.Text().Color != th.Color.TextDescription {
		t.Fatalf("暗色描述色 = %+v，应 %+v", desc.Text().Color, th.Color.TextDescription)
	}
	// simple 图不套 opacity，颜色由暗色公式合成。
	_, outer = emptyBuild(t, th, Empty{Image: EmptyImageSimple}, 600)
	img = emptyNode(outer, "empty-image")
	if !emptyNear(img.Opacity(), 1, 0.001) {
		t.Fatalf("暗色 simple 图 opacity = %v，应 1", img.Opacity())
	}
}

func TestEmptyCustomSrc(t *testing.T) {
	th := theme.Light()
	src := newTestImage(16)
	_, outer := emptyBuild(t, th, Empty{Src: src}, 600)
	img := emptyNode(outer, "empty-image")
	if img == nil || !emptyNear(img.BoundsInRoot().H(), 100, 0.01) {
		t.Fatalf("Src 图区 = %+v，应高 100", img)
	}
	// 自定义图不套 simple normal 边距（Image 字段被 Src 覆盖）。
	if y := emptyNode(outer, "empty").BoundsInRoot().Min.Y; !emptyNear(y, 0, 0.01) {
		t.Fatalf("Src 根顶 = %.0f，应 0（无 normal 边距）", y)
	}
}

func TestEmptyListIntegration(t *testing.T) {
	l := NewList()
	l.EmptyText = "暂无数据"
	n := l.Build(&ui.BuildContext{Theme: theme.Light()})
	col := scene.Flex(scene.Vertical, 0)
	col.SetWidth(400)
	col.Add(n)
	col.Layout(scene.Unbounded())
	root := emptyNode(n, "empty")
	if root == nil {
		t.Fatalf("List 空态未组合 Empty")
	}
	if !emptyNear(root.BoundsInRoot().W(), 300, 0.01) {
		t.Fatalf("List 空态 Empty 根宽 = %.0f，应保持 300", root.BoundsInRoot().W())
	}
	if !strings.Contains(emptyTextAll(root), "暂无数据") {
		t.Fatalf("List 空态文案缺失")
	}
	if img := emptyNode(n, "empty-image"); img == nil || !emptyNear(img.BoundsInRoot().H(), 40, 0.01) {
		t.Fatalf("List 空态应为 simple 图（图高 40）")
	}
}
