// Package tsf 是 Windows TSF（Text Services Framework）输入法后端。
//
// 模型对齐 Chromium/Edge 的 TSFBridge：
//   - 每 UI 线程一个 Method（借助 textinput.Pool）：ITfThreadMgr 线程级单例；
//   - 每窗口一个 binding：ITfDocumentMgr + ITfContext + 最小 ITextStoreACP；
//   - 组合经 ITfContextOwnerCompositionSink 跟踪，文本写入映射到 Client；
//   - 候选定位走 ITextStoreACP::GetTextExt，按契约返回**屏幕坐标**
//     （client DIP→像素→ClientToScreen）；窗口移动/DPI 变化经
//     ITextStoreACPSink::OnLayoutChange 通知 TIP 重新查询；
//   - 密码/敏感类型不聚焦文档（IME 不参与，按键直通引擎）。
//
// 存储为最小面：属性/格式化文本/嵌入对象未实现（E_NOTIMPL），单行/多行
// 纯文本输入为本后端的契约范围。
// 不依赖 LCL/场景树/输入层；只依赖 wg/textinput 契约与 wg/geom。
package tsf
