//go:build linux

package x11

import (
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/energye/lcl/wg/input"
)

// Clipboard 是 X11 剪贴板（CLIPBOARD selection + ICCCM 文本目标）。
//
// 语义对齐 GTK3/Qt5 X11 后端：
//   - 写=缓存文本 + SetSelectionOwner；外部取用时即时供给；
//   - 读=ConvertSelection(UTF8_STRING→STRING→TEXT) + SelectionNotify 短泵；
//   - 大文本走 INCR 分块（读写两向），不再因属性请求上限截断；
//   - TARGETS 协商只暴露实际可提供的文本目标；
//   - 任何窗口都可作为选择所有者（多窗时主窗关闭不影响剪贴板）。
//
// 线程约束：Conn 归 UI 线程，读写都必须在 UI 线程调用（非 UI 线程经
// InvokeSync 转发）。
type Clipboard struct {
	app *App

	mu    sync.Mutex
	text  string
	owned bool

	atomsReady bool
	aClipboard uint32
	aUTF8      uint32
	aTargets   uint32
	aIncr      uint32
	aProp      uint32
	aText      uint32

	// incrOut 是外发 INCR 传输状态（requestor+property → 剩余文本）。
	incrOut map[incrKey]*incrOut
}

const (
	xaString = 31
	// incrChunk 是 INCR 分块大小（64KB，远低于 X 请求上限）。
	incrChunk = 64 * 1024
	// maxClip 防御异常所有者无限供给（64MB）。
	maxClip = 64 << 20
)

type incrKey struct{ requestor, property uint32 }

type incrOut struct {
	text []byte
	typ  uint32
}

// clipboardImpl 返回本 App 的剪贴板单例（UI 线程惰性创建）。
func (a *App) clipboardImpl() *Clipboard {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.clipboard == nil {
		a.clipboard = &Clipboard{app: a, incrOut: map[incrKey]*incrOut{}}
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
	if w.aText, err = c.InternAtom("TEXT", false); err != nil {
		return false
	}
	w.atomsReady = true
	return true
}

// ownerWindow 返回承接选择权的窗口（优先主窗，否则任意存活窗）。
func (w *Clipboard) ownerWindow() *Window {
	a := w.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.main != nil {
		return a.main
	}
	for _, win := range a.windows {
		return win
	}
	return nil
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
	// 目标优先级：UTF8_STRING（现代桌面）→ STRING（ICCCM Latin-1）→ TEXT。
	for _, target := range []uint32{w.aUTF8, xaString, w.aText} {
		if s, ok := w.readTarget(c, ow, target); ok {
			return s, true
		}
	}
	return "", false
}

// readTarget 对单个目标做 ConvertSelection + 短泵读取（含 INCR）。
func (w *Clipboard) readTarget(c *Conn, ow *Window, target uint32) (string, bool) {
	if err := c.ConvertSelection(ow.wid, w.aClipboard, target, w.aProp); err != nil {
		return "", false
	}
	trace("clipboard: convert target=%d", target)
	var skipped []Event
	restore := func() {
		if len(skipped) > 0 {
			c.evq = append(skipped, c.evq...)
		}
	}
	deadline := time.Now().Add(300 * time.Millisecond)
	waitEvent := func(match func(Event) bool, until time.Time) (Event, bool) {
		for {
			if len(c.evq) == 0 {
				remain := time.Until(until)
				if remain <= 0 {
					return Event{}, false
				}
				if err := c.WaitReadable(remain); err != nil {
					return Event{}, false
				}
			}
			ev, err := c.ReadEvent()
			if err == ErrStrayReply {
				continue
			}
			if err != nil {
				// 异步 X 错误（如其它请求的 BadLength）与选择转换无关：
				// 记录后继续泵，绝不能因无关错误放弃剪贴板读取。
				if errors.Is(err, ErrXError) {
					c.asyncErr = err
					continue
				}
				return Event{}, false
			}
			if ev.Type == EvSelectionNotify {
				trace("clipboard: SelectionNotify sel=%d target=%d prop=%d (want sel=%d target=%d)",
					ev.Selection, ev.Target, ev.Property, w.aClipboard, target)
			} else {
				trace("clipboard: pump event type=%d code=%d win=%#x", ev.Type, ev.Code, ev.EventWin)
			}
			if match(ev) {
				return ev, true
			}
			skipped = append(skipped, ev)
		}
	}
	ev, ok := waitEvent(func(ev Event) bool {
		return ev.Type == EvSelectionNotify && ev.Selection == w.aClipboard && ev.Target == target
	}, deadline)
	if !ok || ev.Property == 0 {
		if data, typ, err := c.GetProperty(ow.wid, w.aProp, 0, 1<<20); err == nil {
			trace("clipboard: 超时后属性 len=%d typ=%d err=%v prop=0x%x", len(data), typ, err, ev.Property)
		}
		trace("clipboard: 无 SelectionNotify 或 property=0 (ok=%v prop=%d)", ok, ev.Property)
		restore()
		return "", false
	}
	data, typ, err := c.GetProperty(ow.wid, w.aProp, 0 /*AnyPropertyType*/, 0x1FFFFFFF)
	if err != nil || typ == 0 {
		trace("clipboard: GetProperty 失败 err=%v typ=%d", err, typ)
		restore()
		return "", false
	}
	trace("clipboard: got %d bytes typ=%d", len(data), typ)
	if typ == w.aIncr {
		// INCR：删除属性请求首块，随后每次 PropertyNotify(NewValue) 读块、
		// 删除属性请求下一块，直到零长度块。
		_ = c.DeleteProperty(ow.wid, w.aProp)
		var total []byte
		incrDeadline := time.Now().Add(5 * time.Second)
		for {
			pev, ok := waitEvent(func(ev Event) bool {
				return ev.Type == EvPropertyNotify && ev.EventWin == ow.wid &&
					ev.Selection == w.aProp && ev.PropertyState == 0
			}, incrDeadline)
			if !ok {
				restore()
				return "", false
			}
			_ = pev
			chunk, _, err := c.GetProperty(ow.wid, w.aProp, 0, 0x1FFFFFFF)
			if err != nil {
				restore()
				return "", false
			}
			_ = c.DeleteProperty(ow.wid, w.aProp)
			if len(chunk) == 0 {
				break
			}
			total = append(total, chunk...)
			if len(total) > maxClip {
				restore()
				return "", false
			}
		}
		restore()
		s := strings.TrimRight(string(total), "\x00")
		return s, s != ""
	}
	restore()
	s := strings.TrimRight(string(data), "\x00")
	return s, s != ""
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
	_ = c.SetSelectionOwner(ow.wid, w.aClipboard)
	_ = c.Sync() // 确保所有权落地（Ctrl+C 后立即到外部应用粘贴）
}

// onSelectionClear 失去所有权（别的应用写了剪贴板）。
func (w *Clipboard) onSelectionClear(ev Event) {
	w.mu.Lock()
	if ev.Selection == w.aClipboard || !w.atomsReady {
		w.owned = false
	}
	w.mu.Unlock()
}

// handleEvent 处理外发 INCR 的 PropertyNotify（删除=请求下一块）。
// 返回是否消费该事件。
func (w *Clipboard) handleEvent(ev Event) bool {
	if ev.Type != EvPropertyNotify || ev.PropertyState != 1 {
		return false
	}
	key := incrKey{requestor: ev.EventWin, property: ev.Selection}
	w.mu.Lock()
	tr := w.incrOut[key]
	if tr == nil {
		w.mu.Unlock()
		return false
	}
	ow := w.ownerWindow()
	var chunk []byte
	if len(tr.text) > incrChunk {
		chunk = tr.text[:incrChunk]
		tr.text = tr.text[incrChunk:]
	} else {
		chunk = tr.text
		tr.text = nil
	}
	typ := tr.typ
	done := len(tr.text) == 0 && len(chunk) == 0
	if done {
		delete(w.incrOut, key)
	}
	w.mu.Unlock()
	if ow == nil {
		return true
	}
	_ = ow.conn().ChangeProperty(ev.EventWin, ev.Selection, typ, 8, chunk)
	return true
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
			targets := []uint32{w.aTargets, w.aUTF8, xaString, w.aText}
			buf := make([]byte, 4*len(targets))
			for i, t := range targets {
				binary.LittleEndian.PutUint32(buf[i*4:], t)
			}
			ok = c.ChangeProperty(ev.Requestor, property, 4 /*XA_ATOM*/, 32, buf) == nil
		case w.aUTF8, xaString, w.aText:
			w.mu.Lock()
			text := w.text
			w.mu.Unlock()
			body := append([]byte(text), 0) // 属性按约定带结尾 NUL
			typ := ev.Target
			if typ == w.aText {
				typ = w.aUTF8
			}
			if len(body) > incrChunk {
				// INCR：先写 size，再在 PropertyNotify(Delete) 驱动下分块。
				var size [4]byte
				binary.LittleEndian.PutUint32(size[:], uint32(len(body)))
				if err := c.ChangeProperty(ev.Requestor, property, w.aIncr, 32, size[:]); err != nil {
					ok = false
					break
				}
				// 选择 requestor 的属性变更事件（收到 Delete 才发下一块）。
				_ = c.ChangeWindowAttributes(ev.Requestor, 0x800 /*CWEventMask*/, MaskPropertyChg)
				w.mu.Lock()
				w.incrOut[incrKey{requestor: ev.Requestor, property: property}] = &incrOut{text: body, typ: typ}
				w.mu.Unlock()
				ok = true
			} else {
				ok = c.ChangeProperty(ev.Requestor, property, typ, 8, body) == nil
			}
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
	_ = c.SendEvent(ev.Requestor, false, notify)
}

// 编译期断言。
var _ input.Clipboard = (*Clipboard)(nil)
