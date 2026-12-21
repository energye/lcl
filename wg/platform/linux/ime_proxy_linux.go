//go:build linux

package linux

// IME 后端热切换代理：系统在 IBus ↔ fcitx 间切换时，不重启应用，
// 进程内把全部窗口会话重绑到新后端（对齐 gedit 的系统桥接体验）。
//
// 结构：switchableIM 实现 textinput.Method，imeSwitchBinding 实现
// textinput.Binding。Service/Session 始终持有代理对象，切换时只替换
// 内部真实 Binding，并重放 Focus/Caret/Surrounding。

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/platform/linux/fcitx"
	"github.com/energye/lcl/wg/platform/linux/ibus"
	"github.com/energye/lcl/wg/platform/linux/options"
	"github.com/energye/lcl/wg/textinput"
)

type imeKind int

const (
	imeKindNone imeKind = iota
	imeKindIBus
	imeKindFcitx
)

const imeProbeInterval = 750 * time.Millisecond

func (k imeKind) String() string {
	switch k {
	case imeKindIBus:
		return "ibus"
	case imeKindFcitx:
		return "fcitx"
	}
	return "none"
}

func defaultIMBackend(k imeKind) textinput.Method {
	switch k {
	case imeKindIBus:
		return ibus.New()
	case imeKindFcitx:
		return fcitx.New()
	}
	return nil
}

// initialIMKind 保留原有启动选择语义；explicit=true 表示 WG_IME 固定。
func initialIMKind() (kind imeKind, explicit bool, off bool) {
	opts := options.Get()
	if opts.NoIBUS && opts.IME == "" {
		return imeKindNone, false, true
	}
	switch opts.IME {
	case "none":
		return imeKindNone, false, true
	case "ibus":
		return imeKindIBus, true, false
	case "fcitx", "fcitx5":
		return imeKindFcitx, true, false
	}
	k, ok := selectIMKind(imeKindNone)
	if !ok {
		// 无 daemon：保持旧语义惰性 fcitx（启动后热启用）。
		return imeKindFcitx, false, false
	}
	return k, false, false
}

// selectIMKind 按 XMODIFIERS 声明与可用性选择后端；ok=false 表示两者都不可用。
func selectIMKind(current imeKind) (imeKind, bool) {
	return selectIMKindWith(options.Get(), current, ibus.DaemonAlive, fcitx.Available)
}

// selectIMKindWith 是可注入可用性探针的纯选择逻辑（单测覆盖优先级）。
func selectIMKindWith(opts options.Options, current imeKind,
	ibusAlive, fcitxAvailable func() bool) (imeKind, bool) {
	ibusOK := ibusAlive()
	fcitxOK := fcitxAvailable()
	x := opts.XModifiers
	var want imeKind
	switch {
	case strings.Contains(x, "@im=fcitx"):
		if fcitxOK {
			want = imeKindFcitx
		} else if ibusOK {
			want = imeKindIBus
		}
	case strings.Contains(x, "@im=ibus"):
		if ibusOK {
			want = imeKindIBus
		} else if fcitxOK {
			want = imeKindFcitx
		}
	default:
		if fcitxOK {
			want = imeKindFcitx
		} else if ibusOK {
			want = imeKindIBus
		}
	}
	if want == imeKindNone {
		return current, false
	}
	return want, true
}

// newIMEHotSwitch 创建可热切换代理（nil=不启用 IM）。
func newIMEHotSwitch() textinput.Method {
	kind, explicit, off := initialIMKind()
	if off {
		return nil
	}
	p := &switchableIM{
		kind:      kind,
		pinned:    explicit,
		bindings:  map[uintptr]*imeSwitchBinding{},
		newMethod: defaultIMBackend,
		selectFn:  selectIMKind,
		interval:  imeProbeInterval,
	}
	p.current = p.newMethod(kind)
	return p
}

type switchableIM struct {
	mu sync.Mutex

	host     textinput.Host
	current  textinput.Method
	kind     imeKind
	pinned   bool
	started  bool
	closed   bool
	bindings map[uintptr]*imeSwitchBinding

	pending      imeKind
	switching    bool
	switchQueued bool

	// 测试注入；生产为 defaultIMBackend / selectIMKind / imeProbeInterval。
	newMethod func(imeKind) textinput.Method
	selectFn  func(imeKind) (imeKind, bool)
	interval  time.Duration

	stopCh chan struct{}
	wg     sync.WaitGroup
}

func (p *switchableIM) currentLocked() textinput.Method { return p.current }

// Start 实现 textinput.Method。
func (p *switchableIM) Start(host textinput.Host) error {
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return nil
	}
	p.host, p.started = host, true
	m := p.current
	pinned := p.pinned
	p.mu.Unlock()
	if m != nil {
		if err := m.Start(host); err != nil {
			p.mu.Lock()
			p.started = false
			p.mu.Unlock()
			return err
		}
	}
	if !pinned {
		p.startMonitor()
	}
	return nil
}

// Prewarm 实现 textinput.Method。
func (p *switchableIM) Prewarm() error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if m == nil {
		return nil
	}
	return m.Prewarm()
}

// Attach 实现 textinput.Method。
func (p *switchableIM) Attach(winID uintptr) (textinput.Binding, error) {
	p.applyPendingInline()
	p.mu.Lock()
	b := &imeSwitchBinding{p: p, winID: winID}
	p.bindings[winID] = b
	m := p.current
	p.mu.Unlock()
	if m == nil {
		return b, nil
	}
	inner, err := m.Attach(winID)
	if err != nil {
		p.mu.Lock()
		delete(p.bindings, winID)
		p.mu.Unlock()
		return nil, err
	}
	b.mu.Lock()
	b.inner = inner
	b.mu.Unlock()
	return b, nil
}

// Stop 实现 textinput.Method。
func (p *switchableIM) Stop() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	stop := p.stopCh
	m := p.current
	binds := make([]*imeSwitchBinding, 0, len(p.bindings))
	for _, b := range p.bindings {
		binds = append(binds, b)
	}
	p.bindings = map[uintptr]*imeSwitchBinding{}
	p.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	p.wg.Wait()
	for _, b := range binds {
		b.detachInner(true)
	}
	if m != nil {
		m.Stop()
	}
}

// startMonitor 启动后端可用性监视（非显式 WG_IME 才有）。
func (p *switchableIM) startMonitor() {
	p.mu.Lock()
	if p.stopCh != nil || p.closed {
		p.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	p.stopCh = stop
	interval := p.interval
	if interval <= 0 {
		interval = imeProbeInterval
	}
	p.wg.Add(1)
	p.mu.Unlock()
	go func() {
		defer p.wg.Done()
		t := time.NewTicker(interval)
		defer t.Stop()
		var candidate imeKind
		count := 0
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				p.mu.Lock()
				closed, switching, kind := p.closed, p.switching, p.kind
				selectFn := p.selectFn
				p.mu.Unlock()
				if closed || switching {
					continue
				}
				if selectFn == nil {
					selectFn = selectIMKind
				}
				want, ok := selectFn(kind)
				if ok && want != imeKindNone && want != kind {
					if candidate == want {
						count++
					} else {
						candidate, count = want, 1
					}
					if count >= 2 {
						p.requestSwitch(want)
						candidate, count = imeKindNone, 0
					}
				} else {
					candidate, count = imeKindNone, 0
				}
			}
		}
	}()
}

// requestSwitch 把切换请求投递到 UI 线程（monitor goroutine 调用）。
func (p *switchableIM) requestSwitch(kind imeKind) {
	p.mu.Lock()
	if p.closed || p.switching || kind == imeKindNone || kind == p.kind {
		p.mu.Unlock()
		return
	}
	p.pending = kind
	if p.switchQueued {
		p.mu.Unlock()
		return
	}
	p.switchQueued = true
	host := p.host
	win := uintptr(0)
	for id := range p.bindings {
		win = id
		break
	}
	p.mu.Unlock()
	ui, ok := host.(textinput.HostUIA)
	if !ok || win == 0 {
		// 没有窗口/无 UI 投递：留给 Attach 或下一次 UI 调用内联应用。
		return
	}
	ui.RunOnUI(win, p.applyPending)
}

// applyPendingInline 在 UI 线程内联应用待切换后端（Attach 等入口）。
func (p *switchableIM) applyPendingInline() {
	p.mu.Lock()
	need := p.pending != imeKindNone && !p.switching && p.pending != p.kind
	p.mu.Unlock()
	if need {
		p.applyPending()
	}
}

func (p *switchableIM) applyPending() {
	p.mu.Lock()
	if p.closed || p.switching || p.pending == imeKindNone || p.pending == p.kind {
		p.pending = imeKindNone
		p.switchQueued = false
		p.mu.Unlock()
		return
	}
	kind := p.pending
	p.pending = imeKindNone
	p.switching = true
	p.mu.Unlock()

	err := p.switchBackend(kind)

	p.mu.Lock()
	p.switching = false
	p.switchQueued = false
	next := p.pending
	p.mu.Unlock()
	if err != nil {
		traceIMSwitch("switch %s 失败: %v", kind, err)
	}
	if next != imeKindNone && next != p.currentKind() {
		p.requestSwitch(next)
	}
}

func (p *switchableIM) currentKind() imeKind {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.kind
}

// switchBackend 在 UI 线程执行重绑。
func (p *switchableIM) switchBackend(kind imeKind) error {
	p.mu.Lock()
	if p.closed || p.kind == kind {
		p.mu.Unlock()
		return nil
	}
	host := p.host
	newMethod := p.newMethod
	binds := make([]*imeSwitchBinding, 0, len(p.bindings))
	for _, b := range p.bindings {
		binds = append(binds, b)
	}
	oldMethod := p.current
	p.mu.Unlock()
	if newMethod == nil {
		return fmt.Errorf("ime-switch: 未配置后端工厂")
	}
	m := newMethod(kind)
	if m == nil {
		return fmt.Errorf("ime-switch: 后端 %s 不可用", kind)
	}
	if host != nil {
		if err := m.Start(host); err != nil {
			go m.Stop()
			return err
		}
	}

	type attached struct {
		b     *imeSwitchBinding
		inner textinput.Binding
		old   textinput.Binding
		state bindingState
	}
	news := make([]attached, 0, len(binds))
	for _, b := range binds {
		inner, err := m.Attach(b.winID)
		if err != nil {
			for _, n := range news {
				n.inner.Detach()
			}
			go m.Stop()
			return fmt.Errorf("ime-switch: attach win=%d: %w", b.winID, err)
		}
		news = append(news, attached{b: b, inner: inner, old: b.currentInner(), state: b.snapshot()})
	}

	p.mu.Lock()
	p.current, p.kind = m, kind
	for _, n := range news {
		n.b.mu.Lock()
		n.b.inner = n.inner
		n.b.mu.Unlock()
	}
	p.mu.Unlock()
	traceIMSwitch("backend %s -> %s（%d 窗）", oldMethodKind(oldMethod), kind, len(news))

	for _, n := range news {
		if n.old != nil {
			n.old.Blur()
			n.old.Detach()
		}
		n.b.applySwitch(n.inner, n.state)
	}
	if oldMethod != nil {
		go oldMethod.Stop()
	}
	return nil
}

func oldMethodKind(m textinput.Method) string {
	// 仅用于 trace；按具体类型标注。
	switch m.(type) {
	case *ibus.Method:
		return "ibus"
	case *fcitx.Method:
		return "fcitx"
	}
	return "unknown"
}

var imeTrace = options.Get().TraceIMESwitch

func traceIMSwitch(format string, args ...any) {
	if imeTrace {
		fmt.Fprintf(os.Stderr, "ime-switch: "+format+"\n", args...)
	}
}

// ── Method 可选契约转发 ─────────────────────────────────────────────

func (p *switchableIM) FilterKey(winID uintptr, in textinput.KeyInput) bool {
	p.applyPendingInline()
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if k, ok := m.(textinput.KeyFilter); ok {
		return k.FilterKey(winID, in)
	}
	return false
}

func (p *switchableIM) Composing(winID uintptr) bool {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if s, ok := m.(textinput.CompositionState); ok {
		return s.Composing(winID)
	}
	return false
}

func (p *switchableIM) ResetComposition() {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if r, ok := m.(textinput.CompositionResetter); ok {
		r.ResetComposition()
	}
}

func (p *switchableIM) Engines() []textinput.Engine {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if e, ok := m.(textinput.EngineController); ok {
		return e.Engines()
	}
	return nil
}

func (p *switchableIM) CurrentEngine() string {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if e, ok := m.(textinput.EngineController); ok {
		return e.CurrentEngine()
	}
	return ""
}

func (p *switchableIM) SetEngine(id string) error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if e, ok := m.(textinput.EngineController); ok {
		return e.SetEngine(id)
	}
	return fmt.Errorf("ime-switch: 当前后端不支持引擎切换")
}

func (p *switchableIM) Toggle() error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if e, ok := m.(textinput.EngineController); ok {
		return e.Toggle()
	}
	return fmt.Errorf("ime-switch: 当前后端不支持引擎切换")
}

func (p *switchableIM) Properties() []textinput.Property {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.PropertyController); ok {
		return c.Properties()
	}
	return nil
}

func (p *switchableIM) ActivateProperty(id string) error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.PropertyController); ok {
		return c.ActivateProperty(id)
	}
	return fmt.Errorf("ime-switch: 当前后端不支持属性")
}

func (p *switchableIM) PrevPage() error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.CandidateController); ok {
		return c.PrevPage()
	}
	return fmt.Errorf("ime-switch: 当前后端不支持候选导航")
}

func (p *switchableIM) NextPage() error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.CandidateController); ok {
		return c.NextPage()
	}
	return fmt.Errorf("ime-switch: 当前后端不支持候选导航")
}

func (p *switchableIM) SelectCandidate(index int) error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.CandidateController); ok {
		return c.SelectCandidate(index)
	}
	return fmt.Errorf("ime-switch: 当前后端不支持候选选择")
}

func (p *switchableIM) ClickCandidate(index, button, state int) error {
	p.mu.Lock()
	m := p.current
	p.mu.Unlock()
	if c, ok := m.(textinput.CandidateController); ok {
		return c.ClickCandidate(index, button, state)
	}
	return fmt.Errorf("ime-switch: 当前后端不支持候选点击")
}

// ── Binding 代理 ───────────────────────────────────────────────────

type bindingState struct {
	client     textinput.Client
	typ        textinput.InputType
	focused    bool
	caret      geom.Rect
	caretOK    bool
	text       string
	cursor     int
	anchor     int
	surroundOK bool
}

type imeSwitchBinding struct {
	p     *switchableIM
	winID uintptr

	mu      sync.Mutex
	inner   textinput.Binding
	client  textinput.Client
	typ     textinput.InputType
	focused bool
	caret   geom.Rect
	caretOK bool

	text       string
	cursor     int
	anchor     int
	surroundOK bool
	detached   bool
}

func (b *imeSwitchBinding) currentInner() textinput.Binding {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.inner
}

func (b *imeSwitchBinding) snapshot() bindingState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bindingState{
		client: b.client, typ: b.typ, focused: b.focused,
		caret: b.caret, caretOK: b.caretOK,
		text: b.text, cursor: b.cursor, anchor: b.anchor, surroundOK: b.surroundOK,
	}
}

// applySwitch 在切换后重放窗口状态到新 inner（UI 线程）。
func (b *imeSwitchBinding) applySwitch(inner textinput.Binding, st bindingState) {
	if st.client != nil && !st.client.Value().Composing.IsEmpty() {
		st.client.CancelComposing()
	}
	if st.focused && st.client != nil {
		_ = inner.Focus(st.client, st.typ)
	}
	if st.caretOK {
		inner.SetCaret(st.caret)
	}
	if st.surroundOK {
		if t, ok := inner.(textinput.SurroundingTexter); ok {
			t.SetSurroundingText(st.text, st.cursor, st.anchor)
		}
	}
	if r, ok := inner.(textinput.CaretRefresher); ok {
		r.RefreshCaret()
	}
}

// detachInner 取消旧内层绑定。
func (b *imeSwitchBinding) detachInner(blur bool) {
	b.mu.Lock()
	inner := b.inner
	b.inner = nil
	b.mu.Unlock()
	if inner == nil {
		return
	}
	if blur {
		inner.Blur()
	}
	inner.Detach()
}

// Focus 实现 textinput.Binding。
func (b *imeSwitchBinding) Focus(c textinput.Client, t textinput.InputType) error {
	b.mu.Lock()
	b.client, b.typ, b.focused = c, t, true
	b.detached = false
	inner := b.inner
	b.mu.Unlock()
	if inner == nil {
		return nil
	}
	return inner.Focus(c, t)
}

// Blur 实现 textinput.Binding。
func (b *imeSwitchBinding) Blur() {
	b.mu.Lock()
	b.focused = false
	inner := b.inner
	b.mu.Unlock()
	if inner != nil {
		inner.Blur()
	}
}

// SetCaret 实现 textinput.Binding。
func (b *imeSwitchBinding) SetCaret(r geom.Rect) {
	b.mu.Lock()
	b.caret, b.caretOK = r, true
	inner := b.inner
	b.mu.Unlock()
	if inner != nil {
		inner.SetCaret(r)
	}
}

// SetSurroundingText 实现 textinput.SurroundingTexter。
func (b *imeSwitchBinding) SetSurroundingText(text string, cursor, anchor int) {
	b.mu.Lock()
	b.text, b.cursor, b.anchor, b.surroundOK = text, cursor, anchor, true
	inner := b.inner
	b.mu.Unlock()
	if inner != nil {
		if t, ok := inner.(textinput.SurroundingTexter); ok {
			t.SetSurroundingText(text, cursor, anchor)
		}
	}
}

// RefreshCaret 实现 textinput.CaretRefresher。
func (b *imeSwitchBinding) RefreshCaret() {
	b.mu.Lock()
	inner := b.inner
	b.mu.Unlock()
	if inner != nil {
		if r, ok := inner.(textinput.CaretRefresher); ok {
			r.RefreshCaret()
		}
	}
}

// Detach 实现 textinput.Binding。
func (b *imeSwitchBinding) Detach() {
	b.p.mu.Lock()
	if b.p.bindings[b.winID] == b {
		delete(b.p.bindings, b.winID)
	}
	b.p.mu.Unlock()
	b.mu.Lock()
	inner := b.inner
	b.inner = nil
	b.detached = true
	b.mu.Unlock()
	if inner != nil {
		inner.Detach()
	}
}

var (
	_ textinput.Method              = (*switchableIM)(nil)
	_ textinput.KeyFilter           = (*switchableIM)(nil)
	_ textinput.CompositionState    = (*switchableIM)(nil)
	_ textinput.CompositionResetter = (*switchableIM)(nil)
	_ textinput.EngineController    = (*switchableIM)(nil)
	_ textinput.PropertyController  = (*switchableIM)(nil)
	_ textinput.CandidateController = (*switchableIM)(nil)
	_ textinput.Binding             = (*imeSwitchBinding)(nil)
	_ textinput.SurroundingTexter   = (*imeSwitchBinding)(nil)
	_ textinput.CaretRefresher      = (*imeSwitchBinding)(nil)
)
