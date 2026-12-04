package main

import (
	"fmt"
	"strings"
	"sync"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// TextArea 样板：多行编辑 + 万行虚拟化（任务 input-editing-foundation M3）。
// 编辑模型走 input.TextEditor（间隙缓冲+补丁撤销）；控件只布局视口行。

var (
	taSmall = &widgets.TextArea{
		Placeholder: "输入多行文本：Enter 换行、Shift+方向扩选、Ctrl+C/V/X、Ctrl+Z/Y",
		Width:       600,
		Height:      120,
	}
	taBig = &widgets.TextArea{
		Value:  bigDoc(),
		Width:  600,
		Height: 160,
	}
	bigOnce sync.Once
	bigText string
)

// bigDoc 造**长行**压测文档（只在样例初始化时生成一次）：3000 行，
// 每行约 4500 字（≈1350 万字符）。长行是滚动增量重绘/排版的压力源：
// 控件只排版可视前缀，模型仍保留整行。
func bigDoc() string {
	bigOnce.Do(func() {
		const perLine = 4500
		unit := "长行文本虚拟化布局abcdefg0123456789;"
		body := strings.Repeat(unit, perLine/len([]rune(unit)))
		var sb strings.Builder
		for i := 0; i < 3000; i++ {
			fmt.Fprintf(&sb, "第 %05d 行：", i+1)
			sb.WriteString(body)
			sb.WriteByte('\n')
		}
		bigText = sb.String()
	})
	return bigText
}

// stageWidth 返回演示舞台的可用内容宽：版心 min(视口-80, 1200)（下限
// 640），减卡片内边距 16×2 与舞台内边距 16×2。
//
// 控件内部（视口/滚动条）按 Width 绝对定位，声明值必须与实际可用宽
// 一致——超出舞台被布局钳制时内部会越界（滚动条画到控件外）。
func stageWidth(ctx *ui.BuildContext) float32 {
	cw := ctx.ViewportSize().W - 80
	if cw > 1200 {
		cw = 1200
	}
	if cw < 640 {
		cw = 640
	}
	w := cw - 64
	if w < 320 {
		w = 320
	}
	return w
}

var demoMeta = doc.Meta{
	ID: "textarea", Title: "多行文本编辑（万行虚拟化）", Group: doc.GroupInput,
	What: []string{
		"行高统一、内容总高=行数×行高；只布局视口行（行节点池=可见行+2 预取）",
		"长行/万行文档逐键/滚动只更新视口行与可视前缀，不整页重建、不做全量 shaping",
		"跨行选区/导航：Up/Down/PageUp/PageDown、Home/End（行内）、Shift 扩选、双击选词、三击选行",
		"IME 组合与候选锚点复用既有管线；组合串下划线按行渲染",
	},
	Demos: []doc.Demo{
		{Title: "多行输入：聚焦与换行", Note: "Enter 换行；Shift+方向跨行扩选；拖选/双击/三击；Ctrl+C/V/X、Ctrl+Z/Y", Build: func(ctx *ui.BuildContext) ui.Widget {
			w := stageWidth(ctx)
			if w > 760 {
				w = 760
			}
			col := scene.Flex(scene.Vertical, 10)
			col.Add(widgets.Label{Text: "点击文本框后输入；组合串、选区高亮、插入符均为引擎自绘", Size: 12}.Build(ctx))
			taSmall.Width, taSmall.Height = w, 140
			col.Add(taSmall.Build(ctx))
			return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
		}},
		{Title: "长行文档：千万字符级虚拟化滚动", Note: "3000 行 × 每行约 4500 字（≈1350 万字符）；滚轮/滚动条/光标导航只排版可视前缀", Build: func(ctx *ui.BuildContext) ui.Widget {
			vp := ctx.ViewportSize()
			w := stageWidth(ctx)
			h := vp.H - 24
			if h < 160+28 {
				h = 160 + 28
			}
			col := scene.Flex(scene.Vertical, 8)
			col.Add(widgets.Label{Text: "3000 行 × 每行约 4500 字：滚动只排版可视前缀（§6A 探针另含 10000 行短行场景）", Size: 12}.Build(ctx))
			taBig.Width, taBig.Height = w, h-28
			col.Add(taBig.Build(ctx))
			return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
		}},
	},
	API: []doc.APIRow{
		{Name: "widgets.TextArea", Type: "struct", Desc: "多行编辑控件（虚拟化视口行、滚动、跨行选择）"},
		{Name: "TextArea.Value / OnChanged", Type: "string / func(string)", Desc: "受控值与变更回调"},
		{Name: "TextArea.Editor", Type: "*input.TextEditor", Desc: "编辑模型（间隙缓冲+补丁撤销）"},
		{Name: "input.TextEditor.Up/Down/Home/End 语义", Type: "navKey", Desc: "行内 Home/End、Ctrl 文档首尾、Shift 扩选"},
		{Name: "ImeAnchor", Type: "ReportIMECaret/ReportCaret", Desc: "候选窗锚点与插入符闪烁走既有管线"},
		{Name: "TextArea.MaxLength", Type: "int", Desc: "总字符数上限（超出截断）"},
	},
}

func main() {
	launcher.Main(demoMeta)
}
