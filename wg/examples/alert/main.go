package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

var alertShowIcon = true

// ── 操作 demo 状态（包级持有，跨重建保留；每个树位独立实例） ───────
var (
	actionStatus      = "操作状态：待操作"
	actionStatusLabel = doc.NewStatusLabel("", actionStatus)
	actionUndo        = &widgets.Button{Text: "撤销", Type: widgets.TypeText}
	actionDetail      = &widgets.Button{Text: "详情", Type: widgets.TypeDefault, Danger: true}
	actionAck         = &widgets.Button{Text: "知道了", Type: widgets.TypeText}
)

// ── 平滑地卸载 demo 状态 ───────────────────────────────────────────
var (
	smoothVisible  = true
	smoothState    = "点击关闭按钮查看平滑卸载效果"
	smoothBack     = widgets.NewButton("重新显示")
	smoothDemoInst = &smoothDemo{}
)

type smoothDemo struct {
	ui.Base
	alert *widgets.Alert
}

func (s *smoothDemo) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(s)
	col := scene.Flex(scene.Vertical, 10)
	if smoothVisible {
		if s.alert == nil {
			s.alert = newSmoothAlert()
		}
		col.Add(ctx.Build(s.alert))
		col.Add(ctx.Build(&widgets.Label{Text: smoothState, Size: ctx.ThemeOr().Font.SizeSM,
			Color: ctx.ThemeOr().Color.TextFaint}))
	} else {
		col.Add(ctx.Build(&widgets.Label{Text: smoothState}))
		col.Add(ctx.Build(smoothBack))
	}
	return col
}

func init() {
	actionUndo.OnClick = func() {
		actionStatus = "操作状态：已撤销"
		actionStatusLabel.SetText(actionStatus)
		actionUndo.MarkDirty()
	}
	actionDetail.OnClick = func() {
		actionStatus = "操作状态：已查看详情"
		actionStatusLabel.SetText(actionStatus)
		actionDetail.MarkDirty()
	}
	actionAck.OnClick = func() {
		actionStatus = "操作状态：已确认"
		actionStatusLabel.SetText(actionStatus)
		actionAck.MarkDirty()
	}
	smoothBack.OnClick = func() {
		smoothVisible = true
		smoothDemoInst.alert = nil
		smoothState = "点击关闭按钮查看平滑卸载效果"
		smoothDemoInst.MarkDirty()
	}
}

// newSmoothAlert 惰性创建平滑卸载 demo 的 Alert（afterClose 切换状态）。
func newSmoothAlert() *widgets.Alert {
	a := &widgets.Alert{
		Type:     widgets.AlertSuccess,
		Message:  "平滑卸载提示",
		Closable: true,
		Width:    420,
	}
	a.AfterClose = func() {
		smoothVisible = false
		smoothState = "提示已平滑卸载"
		// afterClose 可能晚于 finishClose 的标脏重建落帧，再标一次保证
		// 演示页切换到“已卸载 + 重新显示”。
		smoothDemoInst.alert = nil
		smoothDemoInst.MarkDirty()
	}
	return a
}

func main() {
	launcher.Main(doc.Meta{
		ID: "alert", Title: "Alert 提醒", Group: doc.GroupFeedback,
		What: []string{
			"四类型语义：info/success/warning/error 语义底 + 语义边框（colorXxxBg/Border）",
			"showIcon 左侧类型图标（antd showIcon）；message/description 两级文案（带描述 20×24 内距）",
			"banner 顶部公告（无边框/圆角，默认 warning 且默认显示图标）",
			"closable 可关闭（closeIcon/closeText）：300ms（motionDurationSlow）高度折叠+渐隐（EaseInOutCirc），onClose 立即回调、afterClose 动画结束回调",
			"action 自定义操作项（组合复用 Button）",
		},
		Demos: []doc.Demo{
			{Title: "基本", Note: "最简单的用法，适用于简短的警告提示", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(ctx.Build((&widgets.Alert{
					Type:    widgets.AlertSuccess,
					Message: "操作成功",
					Width:   420,
				})))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "四种样式", Note: "info/success/warning/error 四种语义样式", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				for _, a := range []struct {
					t widgets.AlertType
					m string
				}{
					{widgets.AlertSuccess, "成功样式"},
					{widgets.AlertInfo, "信息样式"},
					{widgets.AlertWarning, "警告样式"},
					{widgets.AlertError, "错误样式"},
				} {
					col.Add(ctx.Build((&widgets.Alert{Type: a.t, Message: a.m, Width: 420})))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "含有辅助性文字介绍", Note: "message + description 两级文案；带描述使用 20×24 内距", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				rows := []struct {
					t widgets.AlertType
					m string
					d string
				}{
					{widgets.AlertSuccess, "成功提示", "成功描述：操作已完成，结果已保存到草稿箱。"},
					{widgets.AlertInfo, "信息提示", "信息描述：这是一条包含辅助性说明的提示内容。"},
					{widgets.AlertWarning, "警告提示", "警告描述：当前配置存在风险，请确认后继续。"},
					{widgets.AlertError, "错误提示", "错误描述：请求失败，请检查网络连接后重试。"},
				}
				for _, r := range rows {
					col.Add(ctx.Build((&widgets.Alert{
						Type: r.t, Message: r.m, Description: r.d, Width: 420,
					})))
				}
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "图标", Note: "showIcon 显示类型图标；带描述时图标 24px，可自定义图标", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				for _, a := range []struct {
					t widgets.AlertType
					m string
				}{
					{widgets.AlertSuccess, "图标-成功"},
					{widgets.AlertInfo, "图标-信息"},
					{widgets.AlertWarning, "图标-警告"},
					{widgets.AlertError, "图标-错误"},
				} {
					col.Add(ctx.Build((&widgets.Alert{
						Type: a.t, Message: a.m, ShowIcon: &alertShowIcon, Width: 420,
					})))
				}
				col.Add(ctx.Build((&widgets.Alert{
					Type:        widgets.AlertSuccess,
					Message:     "图标与描述",
					Description: "带描述时图标 24px、内距 20×24，关闭按钮顶对齐。",
					ShowIcon:    &alertShowIcon,
					Closable:    true,
					Width:       420,
				})))
				col.Add(ctx.Build((&widgets.Alert{
					Type:     widgets.AlertInfo,
					Message:  "自定义图标",
					ShowIcon: &alertShowIcon,
					Icon:     "smile",
					Width:    420,
				})))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "顶部公告", Note: "banner 无边框/圆角；默认 warning 且默认显示图标", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(ctx.Build((&widgets.Alert{Message: "顶部公告：系统将于今晚 23:00 维护", Banner: true, Width: 640})))
				col.Add(ctx.Build((&widgets.Alert{
					Message: "超长公告：本次维护将升级数据存储与检索引擎，期间写入请求可能短暂排队，请提前保存工作内容。",
					Banner:  true, Closable: true, Width: 640,
				})))
				col.Add(ctx.Build((&widgets.Alert{
					Message: "无图标公告", Banner: true, ShowIcon: alertBool(false), Width: 640,
				})))
				col.Add(ctx.Build((&widgets.Alert{Type: widgets.AlertError, Message: "错误公告", Banner: true, Width: 640})))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "操作", Note: "action 自定义操作项，位于内容之后、关闭之前", Build: func(ctx *ui.BuildContext) ui.Widget {
				col := scene.Flex(scene.Vertical, 10)
				col.Add(ctx.Build((&widgets.Alert{
					Type: widgets.AlertSuccess, Message: "操作提示", ShowIcon: &alertShowIcon,
					Action: actionUndo, Closable: true, Width: 520,
				})))
				col.Add(ctx.Build((&widgets.Alert{
					Type: widgets.AlertError, Message: "错误详情", ShowIcon: &alertShowIcon,
					Description: "请求处理失败：上游服务暂不可用，请稍后重试。",
					Action:      actionDetail, Width: 520,
				})))
				col.Add(ctx.Build((&widgets.Alert{
					Type: widgets.AlertWarning, Message: "警告操作", Action: actionAck,
					Closable: true, Width: 520,
				})))
				col.Add(ctx.Build(actionStatusLabel))
				return doc.Node(func(*ui.BuildContext) *scene.Node { return col })
			}},
			{Title: "平滑地卸载", Note: "关闭时 300ms 高度折叠+渐隐，动画结束触发 afterClose", Build: func(ctx *ui.BuildContext) ui.Widget {
				return smoothDemoInst
			}},
		},
		API: []doc.APIRow{
			{Name: "Type", Type: "AlertType", Default: "Auto", Desc: "Info/Success/Warning/Error；零值未指定（banner 时 warning，否则 info）"},
			{Name: "Message/Description", Type: "string", Desc: "主文案 / 辅助性文字（antd message/description）"},
			{Name: "ShowIcon", Type: "*bool", Default: "nil", Desc: "显示类型图标；nil=未指定（banner 默认 true，否则 false）"},
			{Name: "Banner", Type: "bool", Default: "false", Desc: "顶部公告形态：无边框/圆角，默认 warning"},
			{Name: "Icon", Type: "string", Desc: "自定义图标名（antd icon），空=类型默认图标"},
			{Name: "Closable/CloseIcon/CloseText", Type: "bool / string / string", Desc: "可关闭与关闭图标/文字（文字优先）"},
			{Name: "Action", Type: "ui.Widget", Desc: "自定义操作项（内容之后、关闭之前）"},
			{Name: "OnClose/AfterClose", Type: "func()", Desc: "点击关闭立即回调 / 关闭动画结束回调"},
			{Name: "Width", Type: "float32", Default: "420", Desc: "提示条宽度（wg 布局必需）"},
		},
	})
}

func alertBool(v bool) *bool { return &v }
