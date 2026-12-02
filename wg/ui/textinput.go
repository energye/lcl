package ui

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/textinput"
)

// TextInputConnector 是容器级文本输入入口（BuildContext.TextInput）。
//
// 任意具备编辑语义的渲染组件用它接入平台输入法；与 widgets.Input 的
// SetTextEditor 并存（后者是迁移期旧路径）。Focus/Blur/SetCaret 都必须在
// UI 线程调用；SetCaret 的 owner 语义与 ReportIMECaret 相同（按登记者归属）。
type TextInputConnector interface {
	// Focus 让 client 接管本窗口的输入法会话（自动失焦旧 client）。
	Focus(c textinput.Client, t textinput.InputType)
	// Blur 若 client 当前聚焦则失焦（取消组合，不提交）。
	Blur(c textinput.Client)
	// SetCaret 上报 client 的光标矩形（相对节点 n 的局部坐标）。
	SetCaret(owner any, n *scene.Node, local geom.Rect)
}
