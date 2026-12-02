// Package tsf 是 Windows TSF（Text Services Framework）输入法后端。
//
// 模型对齐 Chromium/Edge 的 TSFBridge：
//   - 每 UI 线程一个 Method（借助 textinput.Pool）：ITfThreadMgr 线程级单例；
//   - 每窗口一个 binding：ITfDocumentMgr + ITfContext + 最小 ITextStoreACP；
//   - 组合经 ITfContextOwnerCompositionSink 跟踪，文本写入映射到 Client；
//   - 候选定位走 GetTextExt（Client 只上报 DIP，后端换算像素）；
//   - 密码/敏感类型不聚焦文档（IME 不参与，按键直通引擎）。
//
// 不依赖 LCL/场景树/输入层；只依赖 wg/textinput 契约与 wg/geom。
package tsf
