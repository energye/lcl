package textinput

import (
	"sync"

	"github.com/energye/lcl/wg/geom"
)

// FakeMethod 是不依赖平台的测试后端（单测/真窗审计的 seam）。
//
// 它记录生命周期调用，并允许测试直接驱动组合/提交/取消；不消费窗口消息
// （可通过 ConsumeMessages 模拟消费）。
type FakeMethod struct {
	mu       sync.Mutex
	started  bool
	stopped  bool
	prewarms int
	messages int
	consume  bool
	bindings map[uintptr]*FakeBinding
}

// NewFakeMethod 创建 fake 后端。
func NewFakeMethod() *FakeMethod {
	return &FakeMethod{bindings: map[uintptr]*FakeBinding{}}
}

// Start 实现 Method。
func (m *FakeMethod) Start(h Host) error {
	m.mu.Lock()
	m.started = true
	m.mu.Unlock()
	return nil
}

// Prewarm 实现 Method。
func (m *FakeMethod) Prewarm() error {
	m.mu.Lock()
	m.prewarms++
	m.mu.Unlock()
	return nil
}

// Attach 实现 Method。
func (m *FakeMethod) Attach(winID uintptr) (Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.bindings[winID]; b != nil {
		return b, nil
	}
	b := &FakeBinding{winID: winID}
	m.bindings[winID] = b
	return b, nil
}

// Stop 实现 Method。
func (m *FakeMethod) Stop() {
	m.mu.Lock()
	m.stopped = true
	m.mu.Unlock()
}

// HandleMessage 实现 MessageHandler（记录条数，可选消费）。
func (m *FakeMethod) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages++
	return m.consume
}

// ConsumeMessages 控制 HandleMessage 的返回值。
func (m *FakeMethod) ConsumeMessages(v bool) {
	m.mu.Lock()
	m.consume = v
	m.mu.Unlock()
}

// PrewarmCount 返回 Prewarm 次数。
func (m *FakeMethod) PrewarmCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prewarms
}

// MessageCount 返回 HandleMessage 次数。
func (m *FakeMethod) MessageCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.messages
}

// Started/Stopped 返回生命周期状态。
func (m *FakeMethod) Started() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.started
}

func (m *FakeMethod) Stopped() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopped
}

// Binding 返回窗口的 fake 绑定（不存在返回 nil）。
func (m *FakeMethod) Binding(winID uintptr) *FakeBinding {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bindings[winID]
}

// FakeBinding 是 FakeMethod 的窗口会话，测试可驱动组合事件。
type FakeBinding struct {
	winID uintptr

	mu        sync.Mutex
	client    Client
	typ       InputType
	caret     geom.Rect
	focused   bool
	detached  bool
	refreshes int
}

// Focus 实现 Binding。
func (b *FakeBinding) Focus(c Client, t InputType) error {
	b.mu.Lock()
	b.client, b.typ, b.focused = c, t, true
	b.mu.Unlock()
	return nil
}

// Blur 实现 Binding。
func (b *FakeBinding) Blur() {
	b.mu.Lock()
	b.focused = false
	b.mu.Unlock()
}

// SetCaret 实现 Binding。
func (b *FakeBinding) SetCaret(r geom.Rect) {
	b.mu.Lock()
	b.caret = r
	b.mu.Unlock()
}

// RefreshCaret 实现 CaretRefresher（窗口移动重发光标）。
func (b *FakeBinding) RefreshCaret() {
	b.mu.Lock()
	b.refreshes++
	b.mu.Unlock()
}

// RefreshCount 返回 RefreshCaret 调用次数。
func (b *FakeBinding) RefreshCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.refreshes
}

// Detach 实现 Binding。
func (b *FakeBinding) Detach() {
	b.mu.Lock()
	b.focused = false
	b.detached = true
	b.mu.Unlock()
}

// Focused 返回是否聚焦。
func (b *FakeBinding) Focused() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.focused
}

// Type 返回当前输入类型。
func (b *FakeBinding) Type() InputType {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.typ
}

// Caret 返回最近上报的光标矩形。
func (b *FakeBinding) Caret() geom.Rect {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.caret
}

// Detached 返回是否已注销。
func (b *FakeBinding) Detached() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.detached
}

// Compose 模拟输入法更新组合串（在当前组合区间或光标处）。
// 密码类型下不产生组合（模拟 IME 被禁用）。
func (b *FakeBinding) Compose(text string) {
	b.mu.Lock()
	c, focused, typ := b.client, b.focused, b.typ
	b.mu.Unlock()
	if c == nil || !focused || typ.Sensitive() {
		return
	}
	v := c.Value()
	start, end := v.Composing.Start, v.Composing.End
	if v.Composing.IsEmpty() {
		start, end = v.Selection.Start, v.Selection.End
	}
	c.SetComposingRegion(RangeOf(start, end), text, UnderlineStyle)
}

// Commit 模拟上屏。
func (b *FakeBinding) Commit(result string) {
	b.mu.Lock()
	c, focused, typ := b.client, b.focused, b.typ
	b.mu.Unlock()
	if c == nil || !focused || typ.Sensitive() {
		return
	}
	c.CommitComposing(result)
}

// Cancel 模拟取消组合。
func (b *FakeBinding) Cancel() {
	b.mu.Lock()
	c := b.client
	b.mu.Unlock()
	if c != nil {
		c.CancelComposing()
	}
}

var (
	_ Method         = (*FakeMethod)(nil)
	_ MessageHandler = (*FakeMethod)(nil)
	_ Binding        = (*FakeBinding)(nil)
	_ CaretRefresher = (*FakeBinding)(nil)
)
