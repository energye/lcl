package widgets

import (
	"time"

	"github.com/energye/lcl/wg/ui"
)

// uiPost 把"到点后要改界面"的回调送回 UI 线程（BuildContext.PostUI）。
//
// 绝不能在定时器 goroutine 直接改组件/场景：与帧线程并发读写节点表会
// fatal: concurrent map read and map write（TextArea 真窗实证）。headless
// rig（ctx 无 PostUI）内联执行——单线程测试下等价，真实宿主永远走投递。
func uiPost(ctx *ui.BuildContext, fn func()) {
	if fn == nil {
		return
	}
	if ctx != nil && ctx.PostUI != nil {
		ctx.PostUI(fn)
		return
	}
	fn()
}

// uiTimer 排定一次性延时回调：到点后经 PostUI 在 UI 线程执行 fn。
//
// slot 跨 Build 持有定时器：重排先停旧定时器；回调带代数守卫，丢弃
// "已取消/已换代但仍被投递"的过期触发。ctx 无 PostUI（headless rig、
// 无帧泵）时不排定——延时回调不能像 uiPost 那样在定时器 goroutine
// 内联执行，停留语义由测试直接驱动 tick。
func uiTimer(ctx *ui.BuildContext, slot **time.Timer, d time.Duration, fn func()) {
	if ctx == nil || ctx.PostUI == nil {
		if *slot != nil {
			(*slot).Stop()
			*slot = nil
		}
		return
	}
	post := ctx.PostUI // 排定时捕获，定时器 goroutine 不读 ctx 字段
	if *slot != nil {
		(*slot).Stop()
	}
	var tm *time.Timer
	tm = time.AfterFunc(d, func() {
		post(func() {
			if *slot != tm {
				return
			}
			*slot = nil
			fn()
		})
	})
	*slot = tm
}
