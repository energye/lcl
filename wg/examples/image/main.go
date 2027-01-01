package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// 真实图片资产：取自 antd 官方 Image demo（alipayobjects）并缩压为本地 JPEG；
// 经 render.DecodeImage 真实解码后交给 widgets.Image 显示（wg 组件不做 IO）。
//
//go:embed assets/photo-basic.jpg
var photoBasicJPEG []byte

//go:embed assets/photo-portrait.jpg
var photoPortraitJPEG []byte

//go:embed assets/photo-beach.jpg
var photoBeachJPEG []byte

//go:embed assets/photo-forest.jpg
var photoForestJPEG []byte

func mustDecodeImage(b []byte) image.Image {
	img, err := render.DecodeImage(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	return img
}

var (
	photoBasic    = mustDecodeImage(photoBasicJPEG)
	photoPortrait = mustDecodeImage(photoPortraitJPEG)
	photoBeach    = mustDecodeImage(photoBeachJPEG)
	photoForest   = mustDecodeImage(photoForestJPEG)
)

func f32(v float32) *float32 { return &v }

// ── 演示实例（包级持有，跨文档页重建保状态） ───────────────────────

// 基础/预览
var imgBasic = &widgets.Image{
	Src: photoBasic, Width: 200, Alt: "basic", HitLabel: "basic-img",
}

// 容错处理（错误源 → fallback 真实图）
var imgFallback = &widgets.Image{
	Src: nil, Fallback: photoPortrait, Width: 200, Height: 150, Alt: "fallback",
	HitLabel: "fallback-img",
}

// 占位（progress true / percent / render / 自定义节点 / Loading 覆盖）
var (
	imgProgressTrue = &widgets.Image{
		Src: nil, Width: 120, Height: 120, HitLabel: "ph-true",
		Placeholder: &widgets.ImagePlaceholder{Progress: &widgets.ImageProgressConfig{}},
	}
	imgProgressPct = &widgets.Image{
		Src: nil, Width: 120, Height: 120, HitLabel: "ph-pct",
		Placeholder: &widgets.ImagePlaceholder{Progress: &widgets.ImageProgressConfig{Percent: f32(50)}},
	}
	imgProgressRender = &widgets.Image{
		Src: nil, Width: 120, Height: 120, HitLabel: "ph-render",
		Placeholder: &widgets.ImagePlaceholder{Progress: &widgets.ImageProgressConfig{
			Percent: f32(75),
			Render:  customProgressRender,
		}},
	}
	imgPlaceholderNode = &widgets.Image{
		Src: nil, Width: 120, Height: 120, HitLabel: "ph-node",
		Placeholder: &widgets.ImagePlaceholder{Node: widgets.Label{Text: "自定义占位", Color: geom.RGBA(89, 89, 89)}},
	}
	imgLoadingOverlay = &widgets.Image{
		Src: photoBasic, Width: 120, Height: 120, HitLabel: "ph-loading", Loading: true,
		Placeholder: &widgets.ImagePlaceholder{Node: widgets.Label{Text: "加载中...", Color: geom.RGBA(255, 255, 255)}},
	}
)

func customProgressRender(progress ui.Widget, pct int) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 8)
		col.SetCrossAlign(scene.CrossCenter)
		if progress != nil {
			col.Add(ctx.Build(progress))
		}
		col.Add(ctx.Build(widgets.Label{
			Text:  fmt.Sprintf("Generating %d%%", pct),
			Size:  12,
			Color: geom.RGBA(89, 89, 89),
		}))
		return col
	})
}

// 多图预览 / 相册模式 / 自定义预览图
var (
	groupThumb1   = &widgets.Image{Src: photoBeach, Width: 200, Alt: "beach"}
	groupThumb2   = &widgets.Image{Src: photoForest, Width: 200, Alt: "forest"}
	imgGroupBasic = func() *widgets.ImageGroup {
		g := widgets.NewImageGroup(groupThumb1, groupThumb2)
		g.HitLabel = "group-basic"
		g.Preview = &widgets.ImagePreview{
			OnChange: func(current, prev int) { _ = current; _ = prev },
		}
		return g
	}()

	albumThumb    = &widgets.Image{Src: photoPortrait, Width: 200, Alt: "portrait"}
	imgGroupAlbum = func() *widgets.ImageGroup {
		g := widgets.NewImageGroup(albumThumb)
		g.HitLabel = "group-album"
		g.Items = []*widgets.Image{
			{Src: photoPortrait, Width: 200, Alt: "portrait"},
			{Src: photoBeach, Width: 200, Alt: "beach"},
			{Src: photoForest, Width: 200, Alt: "forest"},
		}
		return g
	}()

	imgPreviewSrc = &widgets.Image{
		Src: photoBeach, PreviewSrc: photoForest, Width: 200, Height: 150,
		Alt: "preview-src", HitLabel: "previewsrc-img",
	}
)

// 受控预览：open 受控 + scaleStep 可调（官方 controlled-preview）
type controlledPreviewDemo struct {
	ui.Base
	open bool
	step float32
}

func (d *controlledPreviewDemo) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(d)
	if d.step <= 0 {
		d.step = 0.5
	}
	open := d.open
	step := d.step
	img := &widgets.Image{
		Src: photoBasic, Width: 200, Height: 150, Alt: "controlled", HitLabel: "controlled-img",
		Preview: &widgets.ImagePreview{
			Open:      &open,
			ScaleStep: step,
			OnOpenChange: func(next bool, _ int) {
				d.open = next
				d.MarkDirty()
			},
		},
	}
	showBtn := widgets.Button{
		Text: "show image preview", Type: widgets.TypePrimary, HitLabel: "controlled-show",
		OnClick: func() { d.open = true; d.MarkDirty() },
	}
	stepBtn := widgets.Button{
		Text: fmt.Sprintf("scaleStep: %.1f", d.step), HitLabel: "controlled-step",
		OnClick: func() {
			switch d.step {
			case 0.5:
				d.step = 1
			case 1:
				d.step = 2
			default:
				d.step = 0.5
			}
			d.MarkDirty()
		},
	}
	bar := widgets.Flex{Gap: "8px", Align: widgets.FlexAlignCenter, Children: []ui.Widget{&showBtn, &stepBtn}}
	col := widgets.Flex{
		Vertical: true, Gap: "8px", Align: widgets.FlexAlignFlexStart,
		Children: []ui.Widget{bar, img},
	}
	return ctx.Build(col)
}

var controlledDemo = &controlledPreviewDemo{step: 0.5}

// 自定义工具栏（actionsRender）
var imgGroupToolbar = func() *widgets.ImageGroup {
	g := widgets.NewImageGroup(
		&widgets.Image{Src: photoBeach, Width: 150, Alt: "image-0"},
		&widgets.Image{Src: photoPortrait, Width: 150, Alt: "image-1"},
	)
	g.HitLabel = "group-toolbar"
	g.Preview = &widgets.ImagePreview{
		ActionsRender: func(original ui.Widget, info widgets.ImageToolbarInfo) ui.Widget {
			return customToolbar(info)
		},
	}
	return g
}()

func customToolbar(info widgets.ImageToolbarInfo) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		pill := scene.Flex(scene.Horizontal, 12)
		pill.SetPadding(geom.InLTRB(12, 0, 12, 0))
		pill.SetCrossAlign(scene.CrossCenter)
		pill.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBAa(0, 0, 0, 26)), Radius: 100})
		pill.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "image-actions"})
		add := func(w ui.Widget) {
			if w != nil {
				pill.Add(ctx.Build(w))
			}
		}
		add(info.Icons.PrevIcon)
		add(info.Icons.NextIcon)
		add(info.Icons.FlipYIcon)
		add(info.Icons.FlipXIcon)
		add(info.Icons.RotateLeftIcon)
		add(info.Icons.RotateRightIcon)
		add(info.Icons.ZoomOutIcon)
		add(info.Icons.ZoomInIcon)
		pill.Add(customIconAction(ctx, "undo", "image-action-reset", info.Actions.OnReset))
		return pill
	})
}

func customIconAction(ctx *ui.BuildContext, iconName, label string, fn func()) *scene.Node {
	n := scene.Stack()
	n.SetSize2(42, 42)
	ic := (&widgets.Icon{Name: iconName, Size: 18, Color: widgetsImageTokenOpColor()}).Build(ctx)
	ic.SetPositionKeepSize(true)
	ic.SetStackPosition(geom.Pt(12, 12))
	n.Add(ic)
	n.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: label, Cursor: scene.CursorPointer})
	if ctx.Input != nil {
		ctx.Input.Set(n, input.Handler{Pointer: func(ev *input.PointerEvent) bool {
			if ev != nil && ev.Down() && fn != nil {
				fn()
				return true
			}
			return false
		}})
	}
	return n
}

func widgetsImageTokenOpColor() geom.Color { return geom.RGBAa(255, 255, 255, 166) }

// 自定义预览内容（imageRender）与工具条隐藏
var imgRenderCustom = &widgets.Image{
	Src: photoBasic, Width: 200, Alt: "render-custom", HitLabel: "render-custom-img",
	Preview: &widgets.ImagePreview{
		ImageRender: func(original ui.Widget, info widgets.ImageRenderInfo) ui.Widget {
			return widgets.Label{Text: "自定义预览内容", Color: geom.RGBA(255, 255, 255), Size: 20}
		},
		ActionsRender: func(original ui.Widget, info widgets.ImageToolbarInfo) ui.Widget { return nil },
	},
}

// 预览遮罩（blur / dimmed / no mask）
var (
	imgMaskBlur = &widgets.Image{
		Src: photoBasic, Width: 100, Height: 100, HitLabel: "mask-blur",
		Preview: &widgets.ImagePreview{
			Mask:  &widgets.ImageMask{Blur: true},
			Cover: widgets.Label{Text: "模糊", Color: geom.RGBA(255, 255, 255)},
		},
	}
	imgMaskDim = &widgets.Image{
		Src: photoPortrait, Width: 100, Height: 100, HitLabel: "mask-dim",
		Preview: &widgets.ImagePreview{
			Cover: widgets.Label{Text: "暗色遮罩", Color: geom.RGBA(255, 255, 255)},
		},
	}
	imgMaskNone = &widgets.Image{
		Src: photoBeach, Width: 100, Height: 100, HitLabel: "mask-none",
		Preview: &widgets.ImagePreview{
			Mask:  &widgets.ImageMask{Enabled: boolFalse()},
			Cover: widgets.Label{Text: "无遮罩", Color: geom.RGBA(255, 255, 255)},
		},
	}
	imgCoverText = &widgets.Image{
		Src: photoBasic, Width: 96, Height: 96, HitLabel: "cover-text",
		Preview: &widgets.ImagePreview{
			Cover: widgets.Label{Text: "Preview", Color: geom.RGBA(255, 255, 255)},
		},
	}
	imgCoverCenter = &widgets.Image{
		Src: photoBasic, Width: 96, Height: 96, HitLabel: "cover-center",
		Preview: &widgets.ImagePreview{
			Cover:          widgets.Label{Text: "center", Color: geom.RGBA(255, 255, 255)},
			CoverPlacement: widgets.ImageCoverCenter,
		},
	}
	imgCoverTop = &widgets.Image{
		Src: photoBasic, Width: 96, Height: 96, HitLabel: "cover-top",
		Preview: &widgets.ImagePreview{
			Cover:          widgets.Label{Text: "top", Color: geom.RGBA(255, 255, 255)},
			CoverPlacement: widgets.ImageCoverTop,
		},
	}
	imgCoverBottom = &widgets.Image{
		Src: photoBasic, Width: 96, Height: 96, HitLabel: "cover-bottom",
		Preview: &widgets.ImagePreview{
			Cover:          widgets.Label{Text: "bottom", Color: geom.RGBA(255, 255, 255)},
			CoverPlacement: widgets.ImageCoverBottom,
		},
	}
)

func boolFalse() *bool { return new(bool) }

// 自定义计数 / 组件 Token
var imgGroupCount = func() *widgets.ImageGroup {
	g := widgets.NewImageGroup(
		&widgets.Image{Src: photoBeach, Width: 150, Alt: "image-0"},
		&widgets.Image{Src: photoPortrait, Width: 150, Alt: "image-1"},
		&widgets.Image{Src: photoForest, Width: 150, Alt: "image-2"},
	)
	g.HitLabel = "group-count"
	g.Preview = &widgets.ImagePreview{
		CountRender: func(current, total int) string {
			return fmt.Sprintf("Current %d / Total %d", current, total)
		},
	}
	return g
}()

var imgGroupToken = func() *widgets.ImageGroup {
	g := widgets.NewImageGroup(
		&widgets.Image{Src: photoForest, Width: 150, Alt: "image-0"},
		&widgets.Image{Src: photoBasic, Width: 150, Alt: "image-1"},
	)
	g.HitLabel = "group-token"
	g.Tokens = &widgets.ImageTokens{
		PreviewOperationSize:          20,
		PreviewOperationColor:         geom.Hex(0x222222),
		PreviewOperationColorDisabled: geom.Hex(0xB20000),
	}
	g.Preview = &widgets.ImagePreview{
		CountRender: func(current, total int) string {
			return fmt.Sprintf("Current %d / Total %d", current, total)
		},
	}
	return g
}()

// 图片信息（preview-imgInfo：imageRender/actionsRender 获取 ImgInfo）
var imgInfoDemo = &widgets.Image{
	Src: photoBasic, Width: 200, Height: 200, Alt: "test", HitLabel: "imginfo-img",
	Preview: &widgets.ImagePreview{
		ImageRender: func(original ui.Widget, info widgets.ImageRenderInfo) ui.Widget {
			return widgets.Label{
				Text:  fmt.Sprintf(`{"alt":%q,"width":%.0f,"height":%.0f}`, info.Image.Alt, info.Image.Width, info.Image.Height),
				Color: geom.RGBA(255, 255, 255), Size: 16,
			}
		},
		ActionsRender: func(original ui.Widget, info widgets.ImageToolbarInfo) ui.Widget {
			return widgets.Label{
				Text:  fmt.Sprintf("current=%d total=%d scale=%.1f", info.Current, info.Total, info.Transform.Scale),
				Color: geom.RGBA(255, 255, 255),
			}
		},
	},
}

// 嵌套：Modal 内含 Image / PreviewGroup
var (
	nestedImage = &widgets.Image{Src: photoBasic, Width: 200, Alt: "nested", HitLabel: "nested-img"}
	nestedGroup = func() *widgets.ImageGroup {
		g := widgets.NewImageGroup(
			&widgets.Image{Src: photoBeach, Width: 120, Alt: "nested-1"},
			&widgets.Image{Src: photoPortrait, Width: 120, Alt: "nested-2"},
		)
		g.HitLabel = "nested-group"
		return g
	}()
	nestedContent = doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		col := scene.Flex(scene.Vertical, 12)
		col.Add(ctx.Build(nestedImage))
		col.Add(ctx.Build(nestedGroup))
		return col
	})
	nestedModal = widgets.NewModal("嵌套预览", nestedContent)
)

func main() {
	launcher.Main(doc.Meta{
		ID: "image", Title: "Image 图片", Group: doc.GroupData,
		What: []string{
			"真实位图显示：示例内嵌官方 demo 真实照片（JPEG），经 render.DecodeImage 解码后显示（wg 组件不做网络/文件 IO）",
			"antd 6.7.5 语义：缩略图尺寸/比例、加载失败 fallback、hover cover（默认暗蒙层/自定义内容/center·top·bottom）、placeholder 进度占位（水墨动画/百分比/自定义渲染/自定义节点/Loading 覆盖）",
			"点击预览：全屏遮罩（mask enabled/blur/closable）、关闭钮/Esc/点遮罩关闭、缩放（按钮/滚轮/双击、min/max/scaleStep）、旋转/翻转/复位、拖拽移动与回弹、键盘 ←→ 线性切图",
			"ImageGroup（antd PreviewGroup）：多图/相册模式（Items）、计数 current / total、CountRender、线性切换、OnChange/OnOpenChange/Current 受控、ImageRender/ActionsRender、组件 Token",
			"wg 映射：src/fallback 等图片地址 → image.Image（宿主注入/解码助手）；CSS 类/DOM 属性与富 ReactNode 记 N/A（详见对齐卡）",
		},
		Demos: []doc.Demo{
			{Title: "基本用法", Note: "200 宽真实图片；单击打开全屏预览（默认工具条：翻转/旋转/缩放）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					return c.Build(imgBasic)
				})
			}},
			{Title: "渐进加载", Note: "placeholder：progress true 水墨 / percent 50% / 自定义 render / 自定义占位节点 / Loading 覆盖层", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Flex{
					Wrap: widgets.FlexWrapOn, Gap: "16px", Align: widgets.FlexAlignCenter,
					Children: []ui.Widget{imgProgressTrue, imgProgressPct, imgProgressRender, imgPlaceholderNode, imgLoadingOverlay},
				}
			}},
			{Title: "容错处理", Note: "Src 无效时显示 Fallback 真实图（antd fallback）；仍可预览", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					return c.Build(imgFallback)
				})
			}},
			{Title: "多图预览", Note: "ImageGroup：两张真实图，点击打开组预览，左右切换线性不循环，底部计数 1 / 2", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgGroupBasic) })
			}},
			{Title: "相册模式", Note: "PreviewGroup items：单缩略图打开预览，可切换 3 张图（1 / 3）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgGroupAlbum) })
			}},
			{Title: "自定义预览图片", Note: "缩略图与预览图不同（PreviewSrc）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgPreviewSrc) })
			}},
			{Title: "受控预览", Note: "preview.open 受控 + OnOpenChange；按钮打开预览，scaleStep 按钮切换 0.5/1/2", Build: func(ctx *ui.BuildContext) ui.Widget {
				return controlledDemo
			}},
			{Title: "自定义工具栏", Note: "preview.actionsRender：自定义工具栏（前后切换/翻转/旋转/缩放/复位）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgGroupToolbar) })
			}},
			{Title: "自定义预览内容", Note: "preview.imageRender 替换预览体；actionsRender 返回 nil 隐藏工具条", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgRenderCustom) })
			}},
			{Title: "预览遮罩", Note: "preview.mask：blur 背景模糊（backdrop-filter blur 4px）/ 默认暗遮罩 / mask=false", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Flex{
					Gap: "16px", Align: widgets.FlexAlignCenter,
					Children: []ui.Widget{imgMaskBlur, imgMaskDim, imgMaskNone},
				}
			}},
			{Title: "自定义预览文本", Note: "preview.cover 自定义遮罩内容（hover 缩略图显示）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgCoverText) })
			}},
			{Title: "遮罩位置", Note: "preview.cover.placement：center / top / bottom（top/bottom 高度随内容）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return widgets.Flex{
					Gap: "16px", Align: widgets.FlexAlignCenter,
					Children: []ui.Widget{imgCoverCenter, imgCoverTop, imgCoverBottom},
				}
			}},
			{Title: "嵌套", Note: "Modal 内嵌 Image 与 PreviewGroup：预览浮层叠在 Modal 之上", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node {
					btn := widgets.Button{
						Text: "showModal", HitLabel: "nested-open",
						OnClick: func() { nestedModal.Show(c) },
					}
					return c.Build(&btn)
				})
			}},
			{Title: "自定义计数", Note: "preview.countRender：Current n / Total m（1-based current）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgGroupCount) })
			}},
			{Title: "组件 Token", Note: "ImageTokens：previewOperationSize=20 / 颜色 #222 / 禁用色 #b20000（按钮 44×44，actions 372 宽）", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgGroupToken) })
			}},
			{Title: "图片信息", Note: "imageRender/actionsRender 读取 ImgInfo（alt/width/height）与 transform/count", Build: func(ctx *ui.BuildContext) ui.Widget {
				return doc.Node(func(c *ui.BuildContext) *scene.Node { return c.Build(imgInfoDemo) })
			}},
		},
		API: []doc.APIRow{
			{Name: "NewImage", Type: "func(src image.Image, w, h float32) *Image", Desc: "构造：真实位图由宿主注入（render.DecodeImage/LoadImageFile 可解码 PNG/JPEG/GIF/WebP）"},
			{Name: "Src", Type: "image.Image", Desc: "图像源（nil = 加载失败态）"},
			{Name: "Fallback", Type: "image.Image", Desc: "加载失败容错图（antd fallback）"},
			{Name: "PreviewSrc", Type: "image.Image", Desc: "自定义预览图（antd preview.src）"},
			{Name: "Alt", Type: "string", Desc: "图像描述（antd alt）"},
			{Name: "Width / Height", Type: "float32", Desc: "显示尺寸；单边按比例，均 0 用自然尺寸"},
			{Name: "Radius", Type: "float32", Default: "0", Desc: "缩略图圆角（wg 扩展；antd 默认无圆角）"},
			{Name: "NoPreview", Type: "bool", Default: "false", Desc: "禁用预览（antd preview=false）"},
			{Name: "Preview", Type: "*ImagePreview", Default: "nil=默认启用", Desc: "预览配置（antd preview: 布尔/对象）"},
			{Name: "Placeholder", Type: "*ImagePlaceholder", Default: "nil", Desc: "占位：Node 自定义占位 / Progress &ImageProgressConfig{}（true）/ {Percent,Render}（antd placeholder）"},
			{Name: "Loading", Type: "bool", Default: "false", Desc: "加载态（wg 扩展）：Src 非 nil + 占位 Node 时叠加占位遮罩"},
			{Name: "OnError", Type: "func()", Default: "nil", Desc: "进入加载失败态回调（antd onError）"},
			{Name: "Tokens", Type: "*ImageTokens", Default: "nil", Desc: "组件 token：预览操作图标尺寸/色/悬停色/禁用色/占位动画时长"},
			{Name: "HitLabel", Type: "string", Default: "image", Desc: "缩略图命中标签（wg 扩展）"},
			{Name: "ImagePreview.Open / Visible", Type: "*bool", Default: "nil", Desc: "受控打开（Visible 为 deprecated 别名）"},
			{Name: "ImagePreview.OnOpenChange", Type: "func(open bool, current int)", Desc: "打开状态回调（OnVisibleChange 为 deprecated 别名）"},
			{Name: "ImagePreview.Current / OnChange", Type: "*int / func(cur, prev int)", Desc: "组当前索引受控与切换回调（antd PreviewGroupType）"},
			{Name: "ImagePreview.CountRender", Type: "func(current, total int) string", Desc: "自定义计数（1-based current）"},
			{Name: "ImagePreview.CloseIcon / HideClose", Type: "string / bool", Desc: "自定义关闭图标名 / 隐藏关闭钮（closeIcon=false）"},
			{Name: "ImagePreview.Cover / CoverPlacement / HideCover", Type: "ui.Widget / ImageCoverPlacement / bool", Desc: "自定义 cover 遮罩内容/位置/隐藏（cover=false）"},
			{Name: "ImagePreview.ActionsRender / ToolbarRender", Type: "func(original ui.Widget, info ImageToolbarInfo) ui.Widget", Desc: "自定义工具栏（ToolbarRender 为 deprecated 别名）"},
			{Name: "ImagePreview.ImageRender", Type: "func(original ui.Widget, info ImageRenderInfo) ui.Widget", Desc: "自定义预览内容"},
			{Name: "ImagePreview.Mask", Type: "*ImageMask{Enabled,Blur,Closable}", Desc: "遮罩配置（enabled/背景模糊字段/closable）"},
			{Name: "ImagePreview.FocusTrap / Movable / Wheel", Type: "*bool", Default: "true", Desc: "焦点捕获/可拖拽/滚轮缩放"},
			{Name: "ImagePreview.MinScale / MaxScale / ScaleStep", Type: "float32", Default: "1 / 50 / 0.5", Desc: "缩放范围与步进（放大 1+step）"},
			{Name: "ImagePreview.OnTransform", Type: "func(ImageTransform, ImageTransformAction)", Desc: "变换回调"},
			{Name: "ImageTransform / Action", Type: "struct / string 常量", Desc: "X/Y/Rotate/Scale/FlipX/FlipY；flipY/flipX/rotateLeft/rotateRight/zoomIn/zoomOut/close/prev/next/wheel/doubleClick/move/dragRebound/reset"},
			{Name: "NewImageGroup", Type: "func(thumbs ...*Image) *ImageGroup", Desc: "antd Image.PreviewGroup：多图预览组"},
			{Name: "ImageGroup.Thumbs / Gap", Type: "[]*Image / float32", Desc: "缩略图与间距（wg 布局扩展）"},
			{Name: "ImageGroup.Items", Type: "[]*Image", Desc: "预览项列表（antd items；非空优先，相册模式）"},
			{Name: "ImageGroup.Fallback", Type: "image.Image", Desc: "组预览容错图"},
			{Name: "ImageGroup.NoPreview / Tokens / HitLabel", Type: "bool / *ImageTokens / string", Desc: "禁用组预览 / 组件 token / 命中标签扩展"},
			{Name: "DecodeImage / LoadImageFile", Type: "func(io.Reader|string)", Desc: "真实图片解码助手（PNG/JPEG/GIF/WebP）"},
			{Name: "className / styles / classNames / wrapperStyle", Type: "N/A", Desc: "CSS 类/样式体系（wg 无 CSS）"},
			{Name: "img DOM 属性 / getContainer / 富 ReactNode", Type: "N/A", Desc: "DOM 属性与挂载容器；富 Node 以 ui.Widget/字符串/位图映射"},
		},
	})
}
