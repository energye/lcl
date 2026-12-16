// Package imm 是 Windows IMM32 输入法后端（Win7/8.x 默认；Win10 可强制回退）。
//
// 只依赖标准库与 wg/textinput 契约，不 import LCL/场景树/输入层。
// 平台事实（沿用 canvas_ime 的实测结论）：
//   - HIMC 按次获取，不长期缓存（切换输入法/失焦会换上下文）；
//   - WM_IME_* 必须继续给 DefWindowProc（系统维护组合窗/候选窗），
//     组合窗/候选窗位置在默认处理之后重新压制；
//   - 候选窗坐标是客户区**像素**，Client 上报的是 DIP，后端负责换算；
//   - 上屏语义对齐 canvas_ime：GCS_RESULTSTR 只观测不插入，文本由系统
//     随后补发的 WM_CHAR 流落到 Client（自提交+抑制在 Win7 会双份）。
package imm
