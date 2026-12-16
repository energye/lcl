// Package defaults 是平台默认壳工厂（platform.Open 的落地实现）。
//
// 拆包的由来（C17 无环）：壳实现（platform/win32、platform/lcl）import
// platform 接口包；接口包无法反向 import 壳。因此"按 GOOS 选默认壳"的
// 便捷工厂放在本包，由宿主程序（examples/launcher、应用 main）显式 import。
//
// 优先级（plan §3.2）：显式注入 > --host/环境变量 > 平台默认；
// LCL 永不隐式默认（必须 lclhost.Wrap(form) 显式构造）。
package defaults

import "github.com/energye/lcl/wg/platform"

// Open 返回当前平台的默认 App 与 Services。
//
// Windows：win32 原生壳（P1 起默认；LCL 经 --host=lcl/lclhost.Wrap 逃生）。
// 其余平台：ErrNoBackend（Linux/Apple/Android 壳后续轮次落地）。
func Open() (platform.App, platform.Services, error) {
	return open()
}
