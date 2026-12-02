// Package textinput 是 wg 的通用文本输入服务契约。
//
// 分层（04-UI-INTERACTION.md §B7，任务 ime-platform-service）：
//
//	Client     可编辑的渲染组件（输入框、表格单元格、树重命名、画布编辑区…）
//	Method     平台后端（Windows TSF/IMM、GTK、Wayland、X11、macOS、fake）
//	Service    每 UI 线程一个；按窗口建 Session；焦点切换只切文档/文本存储
//	Session    每窗口一个；当前 Client、输入类型、光标矩形
//
// 三条硬边界：
//   - 本包不得 import LCL、场景树（wg/scene）或 wg/input；只允许纯引擎类型
//     （wg/geom）。
//   - 所有回调都在 UI 线程；异步后端（Android、部分 Wayland）在 Method 内排队。
//   - 坐标只有 DIP；DIP→像素、屏幕坐标换算由 Method 负责。
//
// 组合与撤销：组合串是预编辑，不产生独立撤销点；提交才入撤销栈。
package textinput
