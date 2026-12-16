package launcher

import (
	"github.com/energye/lcl/wg/platform"
	"github.com/energye/lcl/wg/platform/default"
)

// openDefaultApp 经平台默认工厂（platform/default：Windows=win32 原生壳）
// 打开应用。默认壳是"显式注入 > --host/环境变量 > 平台默认"的最后一环。
func openDefaultApp() (platform.App, platform.Services, error) {
	app, svc, err := defaults.Open()
	if err != nil {
		return nil, nil, err
	}
	if app == nil {
		return nil, nil, platform.ErrNoBackend
	}
	return app, svc, nil
}

// win32Spec 构造 Win32 壳窗口规格（与 LCL 窗体参数同口径）。
func win32Spec(title string, w, h int, maximized bool) platform.Spec {
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 800
	}
	return platform.Spec{Title: title, Width: int32(w), Height: int32(h), Maximized: maximized}
}
