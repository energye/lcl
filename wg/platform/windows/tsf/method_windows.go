//go:build windows

package tsf

import (
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// setCompartment 在对象（上下文/线程管理器）上设置隔间值（VT_I4）。
// 返回各步 hr（诊断用）。
func (m *Method) setCompartment(obj uintptr, id *guid, val int32) (hrQI, hrGet, hrSet uintptr) {
	if obj == 0 {
		return hrEInvalidArg, hrEInvalidArg, hrEInvalidArg
	}
	var cm uintptr
	hrQI = comCall(obj, 0, uintptr(unsafe.Pointer(&iidCompMgr)), uintptr(unsafe.Pointer(&cm)))
	if hrFailed(hrQI) || cm == 0 {
		return hrQI, hrEInvalidArg, hrEInvalidArg
	}
	defer comCall(cm, 2)
	var c uintptr
	hrGet = comCall(cm, 3, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&c)))
	if hrFailed(hrGet) || c == 0 {
		return hrQI, hrGet, hrEInvalidArg
	}
	defer comCall(c, 2)
	v := variant{Vt: 3, Val: int64(val)}
	hrSet = comCall(c, 3, uintptr(m.clientID), uintptr(unsafe.Pointer(&v)))
	return hrQI, hrGet, hrSet
}

// Method 是 Windows TSF 输入法后端（Chromium/Edge TSFBridge 模型的最小实现）。
//
// 线程级单例：Service 池保证每个 UI 线程一个 Method（TSF 线程管理器是
// 线程级资源）；每窗口一个 binding（DocumentMgr + Context + TextStore）。
type Method struct {
	mu          sync.Mutex
	host        textinput.Host
	tm          uintptr // ITfThreadMgr
	clientID    uint32
	bindings    map[uintptr]*binding
	supMu       sync.Mutex
	sup         map[uintptr]*textinput.SuppressQueue
	started     bool
	deactivated bool
}

// New 返回 textinput.Method。
func New() textinput.Method { return NewMethod() }

// NewMethod 返回具体类型（诊断/测试用）。
func NewMethod() *Method {
	return &Method{bindings: map[uintptr]*binding{}, sup: map[uintptr]*textinput.SuppressQueue{}}
}

// Composing 实现 textinput.CompositionState。
func (m *Method) Composing(winID uintptr) bool {
	m.mu.Lock()
	b := m.bindings[winID]
	m.mu.Unlock()
	return b != nil && b.store.composing
}

// supQueue 返回指定窗口的提交字符抑制队列。
func (m *Method) supQueue(win uintptr) *textinput.SuppressQueue {
	m.supMu.Lock()
	defer m.supMu.Unlock()
	q := m.sup[win]
	if q == nil {
		q = &textinput.SuppressQueue{}
		m.sup[win] = q
	}
	return q
}

// ArmSuppress 布置提交结果抑制（compOnEnd 提交后调用）。
func (m *Method) ArmSuppress(win uintptr, result string) {
	m.supQueue(win).Arm(result)
}

// TakeCommitChar 实现 textinput.CommitCharSuppressor。
func (m *Method) TakeCommitChar(win uintptr, code uint16) bool {
	return m.supQueue(win).Take(code)
}

// ClearSuppressed 实现 textinput.CommitCharSuppressor（新按键到达时清空）。
func (m *Method) ClearSuppressed(win uintptr) { m.supQueue(win).Clear() }

// Start 初始化线程级 TSF 状态。
func (m *Method) Start(host textinput.Host) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started {
		return nil
	}
	m.host = host
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if hrFailed(hr) && uint32(hr) != 0x80010106 { // RPC_E_CHANGED_MODE 可继续
		return fmt.Errorf("tsf: CoInitializeEx 0x%X", uint32(hr))
	}
	var tm uintptr
	if hr = coCreate(&clsidTFThreadMgr, &iidTFThreadMgr, &tm); hrFailed(hr) || tm == 0 {
		return fmt.Errorf("tsf: CoCreateInstance(ThreadMgr) 0x%X", uint32(hr))
	}
	var tid uint32
	if hr = comCall(tm, 3, uintptr(unsafe.Pointer(&tid))); hrFailed(hr) {
		comCall(tm, 2)
		return fmt.Errorf("tsf: Activate 0x%X", uint32(hr))
	}
	m.tm, m.clientID = tm, tid
	m.setOpen(true)
	m.started = true
	tracef("tsf_start tid=%d", tid)
	return nil
}

// Prewarm 复用包级启动期预激活（幂等；首窗创建前调用有效）。
// Prewarm 方法级为空：启动期预激活走 windows.Prewarm（首窗创建之前，
// R0 时机契约），由宿主程序在 lcl.Init 前调用。
func (m *Method) Prewarm() error { return nil }

// setOpen 设置线程键盘打开状态（组合可用）。
func (m *Method) setOpen(open bool) {
	if m.tm == 0 {
		return
	}
	var cm uintptr
	if hrFailed(comCall(m.tm, 0, uintptr(unsafe.Pointer(&iidCompMgr)), uintptr(unsafe.Pointer(&cm)))) || cm == 0 {
		return
	}
	defer comCall(cm, 2)
	var c uintptr
	if hrFailed(comCall(cm, 3, uintptr(unsafe.Pointer(&guidCompOpenClose)), uintptr(unsafe.Pointer(&c)))) || c == 0 {
		return
	}
	defer comCall(c, 2)
	v := variant{Vt: 3} // VT_I4
	if open {
		v.Val = 1
	}
	comCall(c, 3, uintptr(m.clientID), uintptr(unsafe.Pointer(&v)))
}

// Attach 创建窗口级文档/上下文/文本存储。
func (m *Method) Attach(winID uintptr) (textinput.Binding, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.bindings[winID]; b != nil {
		return b, nil
	}
	if m.tm == 0 {
		return nil, fmt.Errorf("tsf: not started")
	}
	var doc uintptr
	if hr := comCall(m.tm, 5, uintptr(unsafe.Pointer(&doc))); hrFailed(hr) || doc == 0 {
		return nil, fmt.Errorf("tsf: CreateDocumentMgr 0x%X", uint32(hr))
	}
	st := newStore(winID, m.host)
	st.method = m
	sink := newCompSink(st)
	st.comp = sink
	var ctx uintptr
	var ec uint32
	hr := comCall(doc, 3, uintptr(m.clientID), 0,
		uintptr(unsafe.Pointer(st)),
		uintptr(unsafe.Pointer(&ctx)), uintptr(unsafe.Pointer(&ec)))
	if hrFailed(hr) || ctx == 0 {
		comCall(doc, 2)
		return nil, fmt.Errorf("tsf: CreateContext 0x%X", uint32(hr))
	}
	if hr = comCall(doc, 4, ctx); hrFailed(hr) { // Push
		comCall(ctx, 2)
		comCall(doc, 2)
		return nil, fmt.Errorf("tsf: Push 0x%X", uint32(hr))
	}
	var source uintptr
	var cookie uint32
	hr = comCall(ctx, 0, uintptr(unsafe.Pointer(&iidTFSource)), uintptr(unsafe.Pointer(&source)))
	tracef("ctx_source hr=0x%X src=%x", uint32(hr), source)
	if !hrFailed(hr) && source != 0 {
		adv := comCall(source, 3, uintptr(unsafe.Pointer(&iidCompSink)), uintptr(unsafe.Pointer(sink)), uintptr(unsafe.Pointer(&cookie)))
		tracef("advise_comp hr=0x%X cookie=%d", uint32(adv), cookie)
	}
	b := &binding{m: m, winID: winID, doc: doc, ctx: ctx, store: st, source: source, cookie: cookie, comp: sink, ec: ec}
	m.bindings[winID] = b
	tracef("tsf_attach win=%x", winID)
	return b, nil
}

// Stop 释放线程级状态（先逐个 detach，再 Deactivate）。
func (m *Method) Stop() {
	m.mu.Lock()
	ids := make([]uintptr, 0, len(m.bindings))
	for id := range m.bindings {
		ids = append(ids, id)
	}
	tm := m.tm
	m.mu.Unlock()
	for _, id := range ids {
		if b := m.binding(id); b != nil {
			b.Detach()
		}
	}
	m.mu.Lock()
	if tm != 0 && !m.deactivated {
		comCall(tm, 4) // Deactivate
		comCall(tm, 2) // Release
		m.deactivated = true
	}
	m.tm, m.started = 0, false
	m.mu.Unlock()
	tracef("tsf_stop")
}

func (m *Method) binding(winID uintptr) *binding {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bindings[winID]
}

// HandleMessage 处理窗口激活/焦点（TSF 文档焦点跟随窗口激活）。
func (m *Method) HandleMessage(winID uintptr, msg uint32, wParam, lParam uintptr) bool {
	b := m.binding(winID)
	if b == nil {
		return false
	}
	switch msg {
	case wmActivate:
		if uint32(wParam&0xFFFF) != waInactive {
			b.associate()
		}
	case wmSetFocus:
		b.associate()
	case wmMove, wmSize, wmDpiChanged:
		// 窗口移动/缩放/DPI 切换：通知 TIP 视图布局变化，候选/组合窗
		// 按 GetTextExt 重新定位（否则停在旧屏幕位置，跨屏不跟随）。
		b.notifyLayoutChange()
	}
	return false
}

// notifyLayoutChange 经 ITextStoreACPSink::OnLayoutChange 通知视图变化。
func (b *binding) notifyLayoutChange() {
	if b.store.client == nil || b.store.sink == 0 {
		return
	}
	comCall(b.store.sink, 5, tsLcChange, 1) // OnLayoutChange(TS_LC_CHANGE, vcView)
	tracef("tsf_layout_change")
}

// binding 是单窗口的 TSF 会话。
type binding struct {
	m      *Method
	winID  uintptr
	doc    uintptr // ITfDocumentMgr
	ctx    uintptr // ITfContext
	ec     uint32
	source uintptr // ITfSource
	cookie uint32
	comp   *compSink
	store  *tsfStore
}

// Focus 实现 textinput.Binding。
func (b *binding) Focus(c textinput.Client, t textinput.InputType) error {
	tracef("tsf_focus sensitive=%v", t.Sensitive())
	b.store.client = c
	b.store.composing = false
	if lp, ok := c.(textinput.EditListenerProvider); ok && !t.Sensitive() {
		// 应用侧编辑/选区变化 → ITextStoreACPSink::OnTextChange/OnSelectionChange。
		// 缺失会让 TIP 的文本流与真实文本错位：首次组合只出第一个字母就卡死，
		// 重新聚焦（重新关联文档）才恢复（真实微软拼音实测）。
		lp.SetEditListener(func(ch *textinput.EditChange, ss, se int32) {
			b.store.notifyAppEdit(ch, ss, se)
		})
	}
	if t.Sensitive() {
		// 密码：不聚焦文档 → IME 不参与，按键走引擎直通。
		comCall(b.m.tm, 8, 0)
		b.m.mu.Lock()
		b.m.setOpen(false)
		b.m.mu.Unlock()
		tracef("tsf_focus_sensitive")
		return nil
	}
	b.m.mu.Lock()
	b.m.setOpen(true)
	b.m.mu.Unlock()
	b.associate()
	// 测试/字段模式覆盖：强制转换模式为 native（中文）。
	// 生产语义由用户输入法控制，默认不设置。
	if os.Getenv("WG_TSF_FORCE_NATIVE") != "" {
		q1, g1, s1 := b.m.setCompartment(b.ctx, &guidCompConv, int32(tfConvNative))
		q2, g2, s2 := b.m.setCompartment(b.m.tm, &guidCompConv, int32(tfConvNative))
		tracef("force_native ctx[0x%X 0x%X 0x%X] tm[0x%X 0x%X 0x%X]",
			uint32(q1), uint32(g1), uint32(s1), uint32(q2), uint32(g2), uint32(s2))
	}
	return nil
}

// associate 关联窗口焦点并聚焦文档（TSF runtime 会随 WM_ACTIVATE 改焦点）。
//
// 只有存在聚焦 Client 时才聚焦文档：文档聚焦但无 Client 时 TSF 会吞掉按键
// （组合写入无处落地），表现为"没点输入框直接打字，键消失"。
func (b *binding) associate() {
	if b.m.tm == 0 || b.doc == 0 {
		return
	}
	if b.store.client == nil {
		comCall(b.m.tm, 8, 0) // SetFocus(NULL)：输入法不参与，按键直通引擎
		return
	}
	var prev uintptr
	hr := comCall(b.m.tm, 9, b.winID, b.doc, uintptr(unsafe.Pointer(&prev))) // AssociateFocus
	hr2 := comCall(b.m.tm, 8, b.doc)                                         // SetFocus
	tracef("tsf_assoc hr=0x%X focus_hr=0x%X", uint32(hr), uint32(hr2))
}

// Blur 实现 textinput.Binding。
//
// 清空 Client 并失焦：否则窗口仍激活时 TSF 文档继续消费按键、
// 写进已失焦的编辑器（旧桥是提交，新契约是取消）。
func (b *binding) Blur() {
	tracef("tsf_blur")
	// 失焦/失活提交当前预编辑（Windows EDIT 语义），不让组合串残留到其它控件。
	textinput.CommitCompositionIfAny(b.store.client)
	if lp, ok := b.store.client.(textinput.EditListenerProvider); ok {
		lp.SetEditListener(nil)
	}
	b.store.client = nil
	b.store.composing = false
	if b.m.tm != 0 {
		comCall(b.m.tm, 8, 0)
	}
}

// SetCaret 实现 textinput.Binding（DIP；GetTextExt 时换算）。
func (b *binding) SetCaret(r geom.Rect) {
	prev, had := b.store.caret, b.store.caretOK
	b.store.caret, b.store.caretOK = r, true
	// 组合进行中插入符移动（滚动/自动滚屏/换行）：通知 TIP 重新查询
	// GetTextExt，候选/组合窗跟随（TSF 不感知应用侧滚动）。
	if had && b.store.composing {
		dx, dy := r.Min.X-prev.Min.X, r.Min.Y-prev.Min.Y
		if dx*dx+dy*dy >= 1 {
			b.notifyLayoutChange()
		}
	}
}

// Detach 实现 textinput.Binding。
func (b *binding) Detach() {
	b.Blur()
	if b.source != 0 && b.cookie != 0 {
		comCall(b.source, 4, uintptr(b.cookie)) // UnadviseSink
	}
	if b.doc != 0 {
		comCall(b.doc, 5, tfPopfAll) // Pop(TF_POPF_ALL)
	}
	if b.ctx != 0 {
		comCall(b.ctx, 2)
	}
	if b.source != 0 {
		comCall(b.source, 2)
	}
	if b.doc != 0 {
		comCall(b.doc, 2)
	}
	b.store.client = nil
	b.m.mu.Lock()
	delete(b.m.bindings, b.winID)
	b.m.mu.Unlock()
	tracef("tsf_detach win=%x", b.winID)
}

// ── 诊断（WG_TEXTINPUT_TRACE=文件路径） ─────────────────────────────

var (
	traceOnce sync.Once
	traceFile *os.File
)

// traceReady 初始化并报告诊断是否开启。重参数日志点必须先查它——
// tracef 的实参会先求值（s.value().Text 在 1300 万字符文档上是全文物化）。
func traceReady() bool {
	traceOnce.Do(func() {
		p := os.Getenv("WG_TEXTINPUT_TRACE")
		if p == "" {
			return
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
		if err == nil {
			traceFile = f
		}
	})
	return traceFile != nil
}

func tracef(format string, args ...any) {
	if !traceReady() {
		return
	}
	fmt.Fprintf(traceFile, "%d ", time.Now().UnixMicro())
	fmt.Fprintf(traceFile, format, args...)
	fmt.Fprintln(traceFile)
}
