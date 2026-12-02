// Package imm 是 Windows IMM32 输入法后端（迁移期回退/兼容第三方 IMM-IME）。
//
// 只依赖标准库与 wg/textinput 契约，不 import LCL/场景树/输入层。
// 平台事实（沿用 host/ime_windows.go 的实测结论）：
//   - HIMC 按次获取，不长期缓存（切换输入法/失焦会换上下文）；
//   - WM_IME_* 必须继续给 DefWindowProc（系统维护组合窗/候选窗），
//     组合窗/候选窗位置在默认处理之后重新压制；
//   - 候选窗坐标是客户区**像素**，Client 上报的是 DIP，后端负责换算；
//   - 透传的完成消息会让系统逐码元补发 WM_CHAR，结果串写入 Client 后
//     必须抑制这些补发。
package imm
