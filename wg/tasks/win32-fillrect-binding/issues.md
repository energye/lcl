# Win32 Presenter FillRect DLL 绑定 · 已知问题

## OPEN

（暂无）

## CLOSED

- ~~WIN32-FILLRECT-DLL~~：`FillRect` 误绑 gdi32.dll，过渡帧背景填边 panic。
  - 修复：win32 后端 `user32`、lcl 呈现 `userPresent`；两处同时改。
  - 证据：`TestWin32ProcBindingsResolve`、`TestPresenterExactFillRegion`
    （真实内存 DC 填边像素校验）、`TestPresentWin32ProcBindingsResolve`。
