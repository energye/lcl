//go:build linux

package x11

import (
	"encoding/binary"
	"strings"
	"sync"
	"time"

	"github.com/energye/lcl/wg/input"
)

// Clipboard 是 X11 剪贴板（CLIPBOARD selection + UTF8_STRING）。
//
// 语义与成熟工具包一致：写=缓存文本+SetSelectionOwner；读=自己拥有时
// 直接返回缓存，否则 ConvertSelection 后短泵事件等 SelectionNotify
// （300ms 上限）。外部应用来取（SelectionRequest）时即时供给。
//
// 线程约束：Conn 归 UI 线程，读写都必须在 UI 线程调用（非 UI 线程经
// InvokeSync 转发）。
type Clipboard struct {
	app *App

	mu    sync.Mutex
	text  string
	owned bool

	atomsReady   bool
	aClipboard   uint32
	aUTF8        uint32
	aTargets     uint32
	aIncr        uint32
	aProp        uint32
}

// clipboardImpl 返回本 App 的剪贴板单例（UI 线程惰性创建）。
func (a *App) clipboardImpl() *Clipboard {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.clipboard == nil {
		a.clipboard = &Clipboard{app: a}
	}
	return a.clipboard
}

func (w *Clipboard) ensureAtoms(c *Conn) bool {
	if w.atomsReady {
		return true
	}
	var err error
	if w.aClipboard, err = c.InternAtom("CLIPBOARD", false); err != nil {
		return false
	}
	if w.aUTF8, err = c.InternAtom("UTF8_STRING", false); err != nil {
		return false
	}
	if w.aTargets, err = c.InternAtom("TARGETS", false); err != nil {
		return false
	}
	if w.aIncr, err = c.InternAtom("INCR", false); err != nil {
		return false
	}
	if w.aProp, err = c.InternAtom("WG_SELECTION", false); err != nil {
		return false
	}
	w.atomsReady = true
	return true
}

// ownerWindow 返回承接选择权的主窗（无窗返回 0）。
func (w *Clipboard) ownerWindow() *Window {
	a := w.app
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.main
}

func (w *Clipboard) onUIThread() bool {
	if ow := w.ownerWindow(); ow != nil {
		return ow.OnUIThread()
	}
	return CurrentThreadID() == w.app.uiTID
}

// ReadText 读取系统剪贴板文本（无文本/超时/无所有者 → ok=false）。
func (w *Clipboard) ReadText() (string, bool) {
	if !w.onUIThread() {
		var (
			s  string
			ok bool
		)
		if ow := w.ownerWindow(); ow != nil {
			ow.InvokeSync(func() { s, ok = w.ReadText() })
		}
		return s, ok
	}
	w.mu.Lock()
	owned, text := w.owned, w.text
	w.mu.Unlock()
	if owned {
		return text, text != ""
	}
	ow := w.ownerWindow()
	if ow == nil {
		return "", false
	}
	c := ow.conn()
	if !w.ensureAtoms(c) {
		return "", false
	}
	// 异步 ConvertSelection + 短泵：只消费到 SelectionNotify，其余事件
	// 本地暂存、返回前按序前插回队列（事件循环稍后照常分发，输入不丢；
	// 不得边读边补回 evq——那会让下一拍立刻再读到同一事件而自旋）。
	if err := c.ConvertSelection(ow.wid, w.aClipboard, w.aUTF8, w.aProp); err != nil {
		return "", false
	}
	var skipped []Event
	restore := func() {
		if len(skipped) > 0 {
			c.evq = append(skipped, c.evq...)
		}
	}
	match := func(ev Event) bool {
		return ev.Type == EvSelectionNotify && ev.Selection == w.aClipboard && ev.Target == w.aUTF8
	}
	deadline := time.Now().Add(300 * time.Millisecond)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			restore()
			return "", false
		}
		if len(c.evq) == 0 {
			if err := c.WaitReadable(remain); err != nil {
				restore()
				return "", false
			}
		}
		ev, err := c.ReadEvent()
		if err == ErrStrayReply {
			continue
		}
		if err != nil {
			restore()
			return "", false
		}
		if !match(ev) {
			skipped = append(skipped, ev)
			continue
		}
		if ev.Property == 0 {
			restore()
			return "", false // 无所有者或转换失败
		}
		data, typ, err := c.GetProperty(ow.wid, w.aProp, 0 /*AnyPropertyType*/, 0x1FFFFFFF)
		restore()
		if err != nil || typ == 0 {
			return "", false
		}
		if typ == w.aIncr {
			return "", false // INCR 分块协议 v1 不支持（超长文本）
		}
		s := strings.TrimRight(string(data), "\x00")
		return s, s != ""
	}
}

// WriteText 写入系统剪贴板并取得 CLIPBOARD 选择所有权。
func (w *Clipboard) WriteText(text string) {
	if !w.onUIThread() {
		if ow := w.ownerWindow(); ow != nil {
			ow.InvokeSync(func() { w.WriteText(text) })
		}
		return
	}
	w.mu.Lock()
	w.text, w.owned = text, true
	w.mu.Unlock()
	ow := w.ownerWindow()
	if ow == nil {
		return
	}
	c := ow.conn()
	if !w.ensureAtoms(c) {
		return
	}
	c.SetSelectionOwner(ow.wid, w.aClipboard)
	c.Sync() // 确保所有权落地（Ctrl+C 后立即到外部应用粘贴）
}

// onSelectionClear 失去所有权（别的应用写了剪贴板）。
func (w *Clipboard) onSelectionClear(ev Event) {
	w.mu.Lock()
	if ev.Selection == w.aClipboard || !w.atomsReady {
		w.owned = false
	}
	w.mu.Unlock()
}

// serveSelectionRequest 响应外部应用的取内容请求（SelectionRequest）。
func (w *Clipboard) serveSelectionRequest(ev Event) {
	ow := w.ownerWindow()
	if ow == nil {
		return
	}
	c := ow.conn()
	if !w.atomsReady {
		return
	}
	property := ev.Property
	ok := property != 0
	if ok {
		switch ev.Target {
		case w.aTargets:
			var data [8]byte
			binary.LittleEndian.PutUint32(data[0:], w.aTargets)
			binary.LittleEndian.PutUint32(data[4:], w.aUTF8)
			ok = c.ChangeProperty(ev.Requestor, property, 4 /*XA_ATOM*/, 32, data[:]) == nil
		case w.aUTF8:
			w.mu.Lock()
			text := w.text
			w.mu.Unlock()
			body := append([]byte(text), 0) // 属性按约定带结尾 NUL
			ok = c.ChangeProperty(ev.Requestor, property, w.aUTF8, 8, body) == nil
		default:
			ok = false
		}
	}
	// SelectionNotify 回执：property=0(None) 表示不支持的 target。
	var notify [32]byte
	notify[0] = EvSelectionNotify
	binary.LittleEndian.PutUint32(notify[4:], ev.Time)
	binary.LittleEndian.PutUint32(notify[8:], ev.Requestor)
	binary.LittleEndian.PutUint32(notify[12:], ev.Selection)
	binary.LittleEndian.PutUint32(notify[16:], ev.Target)
	if ok {
		binary.LittleEndian.PutUint32(notify[20:], ev.Property)
	}
	c.SendEvent(ev.Requestor, false, notify)
}

// 编译期断言。
var _ input.Clipboard = (*Clipboard)(nil)
