# Win32 Presenter FillRect DLL 绑定根修 · 进度

## 2026-12-24 · 修复与回归

- 根因确认：`FillRect` 属于 user32.dll（winuser.h），两处呈现误绑 gdi32.dll；
  仅当 transition exact present 存在填边矩形时触发（resize / 视口与帧尺寸
  不一致的悬停重绘）→ `LazyProc.Call` `mustFind` panic。
- 修复：
  - `wg/platform/win32/api_windows.go`：`procFillRect` 改 `user32.NewProc("FillRect")`。
  - `wg/platform/lcl/present_windows.go`：新增 `userPresent`，
    `procPresentFillRect` 改 user32。
- 回归测试（修复前 `TestPresenterExactFillRegion` 必 panic/失败）：
  - `TestWin32ProcBindingsResolve`（win32）
  - `TestPresenterExactFillRegion`（内存 DC 实跑 fill path：拷贝像素 + 右/底填边色）
  - `TestPresentWin32ProcBindingsResolve`（lcl）
- 验证：`go test ./wg/platform/win32 ./wg/platform/lcl -run 'TestWin32ProcBindingsResolve|TestPresenterExactFillRegion|TestPresentWin32ProcBindingsResolve' -count=1` PASS。
- 状态：等待与 Empty 任务一起停真窗复验后走 verify/全量门禁。
