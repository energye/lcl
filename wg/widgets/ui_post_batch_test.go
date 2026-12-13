package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/overlay"
)

// 定时器统一契约（反馈 widget-timer-ui-post-batch）：所有 time.AfterFunc /
// 延时回调只能经 uiPost（BuildContext.PostUI）在 UI 线程执行；定时器
// goroutine 直接改组件/场景会与帧线程并发（TextArea P0 实证）。
// 以下逐控件锁"只投递"：回调执行前组件状态不变，执行后才生效。

func postChanRig() (*controlRig, chan func()) {
	r := newControlRig()
	ch := make(chan func(), 16)
	r.ctx.PostUI = func(fn func()) { ch <- fn }
	return r, ch
}

func waitPost(t *testing.T, ch chan func()) func() {
	t.Helper()
	select {
	case fn := <-ch:
		return fn
	case <-time.After(3 * time.Second):
		t.Fatal("回调未投递到 UI 线程（定时器线程直接执行）")
		return nil
	}
}

// TestCascaderTogglePostsToUI 多选勾选后的浮层刷新只投递。
func TestCascaderTogglePostsToUI(t *testing.T) {
	r, ch := postChanRig()
	c := NewCascader()
	c.Options = []*CascaderOption{{Value: "a", Label: "A"}}
	c.Multiple = true
	c.panelOpen = true // 只有面板打开时 toggle 才安排"分发后刷新"
	r.mount(c)
	c.togglePath(r.ctx, []string{"a"})
	fn := waitPost(t, ch)
	fn() // panelOpen=false：闭包内守卫早退；契约为"只在 UI 线程执行"
}

// TestDatePickerShiftMonthPostsToUI 切月后的面板刷新只投递。
func TestDatePickerShiftMonthPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	d := NewDatePicker()
	r.mount(d)
	before := d.viewMonth
	d.shiftView(2, 0)
	fn := waitPost(t, ch)
	if d.viewMonth == before {
		t.Fatal("切月本身应同步发生")
	}
	fn() // panelNode=nil：refreshPanel 早退
}

// TestTreeSelectTogglePostsToUI 多选 toggle 后的树高亮刷新只投递。
func TestTreeSelectTogglePostsToUI(t *testing.T) {
	r, ch := postChanRig()
	s := NewTreeSelect([]TreeNode{{Key: "a", Label: "A"}})
	s.Multiple = true
	r.mount(s)
	s.toggleValue("a", r.ctx)
	fn := waitPost(t, ch)
	fn() // panelNode=nil：refreshPanel 早退
}

// TestTreeAsyncLoadPostsToUI 同步 LoadData 的延迟挂载只投递。
func TestTreeAsyncLoadPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	tr := NewTree([]TreeNode{{Key: "a", Label: "A"}})
	tr.LoadData = func(key string) []TreeNode {
		return []TreeNode{{Key: "a1", Label: "A1"}}
	}
	r.mount(tr)
	tr.triggerLoad("a")
	fn := waitPost(t, ch)
	if len(tr.Nodes[0].Children) != 0 {
		t.Fatal("子节点挂载发生在定时器线程（竞态根因）")
	}
	fn()
	if len(tr.Nodes[0].Children) != 1 {
		t.Fatalf("投递回调执行后应挂载子节点: %d", len(tr.Nodes[0].Children))
	}
}

// TestTransferSearchPostsToUI 搜索过滤的延迟重建只投递。
func TestTransferSearchPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	tr := NewTransfer([]TransferItem{{Key: "a", Title: "A"}})
	r.mount(tr)
	tr.setSearch("left", "a")
	fn := waitPost(t, ch)
	fn() // MarkDirty
}

// TestTourStepPostsToUI 步骤切换的重开卡片只投递。
func TestTourStepPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	h := overlay.New(overlay.Options{})
	r.ctx.Overlay = h
	tour := NewTour([]TourStep{{Title: "1", Desc: "a"}, {Title: "2", Desc: "b"}})
	tour.Open = true
	r.mount(tour)
	tour.showCard(r.ctx)
	if h.Count() != 1 {
		t.Fatalf("初始卡片应打开: %d", h.Count())
	}
	tour.stepTo(r.ctx, 1)
	if h.Count() != 0 {
		t.Fatalf("旧卡应同步关闭: %d", h.Count())
	}
	fn := waitPost(t, ch)
	if h.Count() != 0 {
		t.Fatal("新卡在定时器线程直接打开了（竞态根因）")
	}
	fn()
	if h.Count() != 1 {
		t.Fatalf("投递回调执行后应重开卡片: %d", h.Count())
	}
}

// TestCountdownTickPostsToUI 每秒 tick 只投递。
func TestCountdownTickPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	c := NewCountdown("t", now.Add(3*time.Millisecond))
	c.Now = func() time.Time { return now }
	r.mount(c)
	defer func() {
		if c.timer != nil {
			c.timer.Stop()
		}
	}()
	fn := waitPost(t, ch)
	if c.Dirty() {
		t.Fatal("tick 在定时器线程直接执行（竞态根因）")
	}
	fn()
	if !c.Dirty() {
		t.Fatal("投递回调执行后应标脏")
	}
}

// TestTypographyCopiedResetPostsToUI 已复制复位只投递。
func TestTypographyCopiedResetPostsToUI(t *testing.T) {
	r, ch := postChanRig()
	c := NewCopyableText("hello")
	r.mount(c)
	c.doCopy()
	if !c.Copied() {
		t.Fatal("复制后应进入已复制态")
	}
	fn := waitPost(t, ch) // 1.2s
	if !c.Copied() {
		t.Fatal("复位发生在定时器线程（竞态根因）")
	}
	fn()
	if c.Copied() {
		t.Fatal("投递回调执行后应复位")
	}
}

// TestTabsAnimEndsOnTicker 指示条动画由帧时钟判定结束：越过时长的那一帧
// 关闭动画标志、注销 Ticker 并重建落终态（无墙钟定时器）。
func TestTabsAnimEndsOnTicker(t *testing.T) {
	r := newControlRig()
	var tick func(time.Duration)
	r.ctx.Ticker = func(owner any, fn func(time.Duration)) {
		if fn == nil {
			tick = nil
			return
		}
		tick = fn
	}
	r.ctx.FrameNow = func() time.Duration { return 0 }
	tabs := NewTabs(
		Tab{Key: "a", Label: "AAAA"},
		Tab{Key: "b", Label: "BB"},
	)
	tabs.prevActive = 0
	tabs.Active = 1
	tabs.animating = true
	tabs.animPending = true
	tabs.animDur = 100 * time.Millisecond
	r.mount(tabs) // Build 登记 Ticker；首帧锚定 animStart=0
	if tick == nil {
		t.Fatal("动画期应登记 Ticker")
	}
	tick(50 * time.Millisecond)
	if !tabs.animating {
		t.Fatal("中途不应结束")
	}
	tick(100 * time.Millisecond)
	if tabs.animating {
		t.Fatal("越过时长应结束")
	}
	if tick != nil {
		t.Fatal("结束应注销 Ticker")
	}
}

// TestMenuHidePostsToUI 子菜单延时隐藏只投递。
func TestMenuHidePostsToUI(t *testing.T) {
	r, ch := postChanRig()
	h := overlay.New(overlay.Options{})
	r.ctx.Overlay = h
	mi := &menuItem{subHandles: map[int]overlay.Handle{1: 7}}
	mi.hideSubDelayed(r.ctx)
	fn := waitPost(t, ch)
	if mi.hideTimer == nil || len(mi.subHandles) != 1 {
		t.Fatal("隐藏发生在定时器线程（竞态根因）")
	}
	fn()
	if len(mi.subHandles) != 0 || mi.hideTimer != nil {
		t.Fatalf("投递回调执行后应关闭子面板: %v", mi.subHandles)
	}
}
