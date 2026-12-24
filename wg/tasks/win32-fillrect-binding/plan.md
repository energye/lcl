# Win32 Presenter FillRect DLL 绑定根修

> 现象：真窗鼠标悬停/左上缩放窗口时 panic：
> `panic: Failed to find FillRect procedure in gdi32.dll: The specified procedure could not be found.`
> 栈：`win32.(*Presenter).submitRegion`（presenter.go:417）→ FillRect。
>
> 根因：`FillRect` 在 Win32 中声明于 `winuser.h`、导出自 **user32.dll**；
> 两处呈现绑定误写到 `gdi32.NewProc("FillRect")`：
> - `wg/platform/win32/api_windows.go`
> - `wg/platform/lcl/present_windows.go`
>
> 触发条件：`scale && !stretch && len(plan.Fill) > 0`——窗口尺寸与当前帧尺寸
> 不同的过渡帧（缩放/悬停重绘等）走精确模式（1:1 交集 + 背景填边）时调用
> `FillRect`。此前该路径在测试中未被真实调用，LazyProc 到首调才 `mustFind`。
>
> 修复：
> - `wg/platform/win32/api_windows.go`：`procFillRect = user32.NewProc("FillRect")`。
> - `wg/platform/lcl/present_windows.go`：新增 `userPresent user32.dll`，
>   `procPresentFillRect = userPresent.NewProc("FillRect")`。
>
> 回归：
> - `wg/platform/win32/api_windows_test.go`：`TestWin32ProcBindingsResolve`
>   （锁定 user32/关键 proc Find）。
> - `wg/platform/win32/presenter_windows_test.go`：`TestPresenterExactFillRegion`
>   （真实内存 DC 执行 `submitRegion`：帧 40×30 / 客户区 60×40 → 1:1 拷贝 +
>   右/底填边色逐像素校验；修复前此项直接 panic）。
> - `wg/platform/lcl/present_procs_windows_test.go`：
>   `TestPresentWin32ProcBindingsResolve`（lcl 呈现 proc Find）。
>
> 范围：不改呈现语义/性能路径（仅 DLL 归属）；win32 与 lcl 双壳同步修复。
