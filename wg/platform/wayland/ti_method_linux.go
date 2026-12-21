//go:build linux

package wayland

// nativeIM 是 text-input-v3 通道的 textinput.Method 实现：
// 应用不再直连 IBus/fcitx5 D-Bus，而是经合成器把焦点/光标/周边文本
// 交给系统输入法，组合与提交由合成器回推（事件在 done 前为待定态，
// 本层缓冲后一次性应用，含回滚语义）。

import (
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// content hint/purpose（zwp_text_input_v3）：multiline=0x200、password=8。
const (
	hintMultiline   = 0x200
	purposeNormal   = 0
	purposeNumber   = 3
	purposePhone    = 4
	purposeURL      = 5
	purposeEmail    = 6
	purposePassword = 8
)

// contentTypeFor 把编辑语义映射到协议 content_type。
func contentTypeFor(t textinput.InputType) (hint, purpose uint32) {
	switch t {
	case textinput.InputMultiline:
		return hintMultiline, purposeNormal
	case textinput.InputNumber:
		return 0, purposeNumber
	case textinput.InputURL:
		return 0, purposeURL
	case textinput.InputEmail:
		return 0, purposeEmail
	case textinput.InputTelephone:
		return 0, purposePhone
	case textinput.InputPassword:
		return 0, purposePassword
	default:
		return 0, purposeNormal
	}
}

type nativeIM struct {
	app *App

	mu       sync.Mutex
	bindings map[uintptr]*nativeBinding
	lastErr  error
}

type nativeBinding struct {
	m       *nativeIM
	surface uint32
	ti      *TextInputV3

	client  textinput.Client
	typ     textinput.InputType
	caret   geom.Rect
	caretOK bool
	// CSD 标题栏存在时，引擎客户区坐标 → surface 坐标需 +caretOffsetY。
	caretOffsetY int32

	composing bool

	// 周边文本缓存（enable/enter 后需重发；delete_surrounding 字节→rune
	// 换算也用它）。
	surroundText   string
	surroundCursor int
	surroundAnchor int
	surroundOK     bool

	// v3 帧内待定态（done 时一次性应用）
	hasPreedit bool
	pText      string
	pBeg, pEnd int32
	hasCommit  bool
	pCommit    string
	dels       [][2]uint32
	doneSerial uint32 // 最近 done 的 serial（诊断；重复 serial 合法，见 onDone）
}

// newNativeIM 在 App 持有 text_input_manager_v3 时创建（否则 nil=旧通道）。
func newNativeIM(a *App) *nativeIM {
	if a == nil || a.tiMgr == nil {
		return nil
	}
	return &nativeIM{app: a, bindings: map[uintptr]*nativeBinding{}}
}

// LastError 诊断入口。
func (m *nativeIM) LastError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

// Start 实现 textinput.Method（协议对象已随 App 建好）。
func (m *nativeIM) Start(textinput.Host) error { return nil }

// Prewarm 实现 textinput.Method。
func (m *nativeIM) Prewarm() error { return nil }

// Stop 销毁全部输入对象。
func (m *nativeIM) Stop() {
	m.mu.Lock()
	binds := m.bindings
	m.bindings = map[uintptr]*nativeBinding{}
	m.mu.Unlock()
	for _, b := range binds {
		if b.ti != nil {
			b.ti.Destroy()
			b.ti = nil
		}
	}
}

// Attach 实现 textinput.Method（winID=wl_surface 对象号）。
func (m *nativeIM) Attach(winID uintptr) (textinput.Binding, error) {
	if m.app == nil || m.app.seat == nil {
		return nil, fmt.Errorf("wayland: 无 seat")
	}
	b := &nativeBinding{m: m, surface: uint32(winID)}
	ti := m.app.tiMgr.GetTextInput(m.app.seat.ID())
	b.ti = ti
	ti.OnEnter = func(surfaceID uint32) {
		if surfaceID == b.surface {
			tracef("ti3: enter win=%d", winID)
			// 输入源切换（Super+Space）/合成器焦点回归会重新 enter；
			// text-input 的 enable 不会自动保持，必须按当前编辑语义重发。
			b.m.mu.Lock()
			focused := b.client != nil
			b.m.mu.Unlock()
			if focused {
				b.enableTI()
			}
		}
	}
	ti.OnLeave = func(surfaceID uint32) {
		if surfaceID == b.surface {
			b.onLeave()
		}
	}
	ti.OnPreeditString = b.onPreedit
	ti.OnCommitString = b.onCommit
	ti.OnDeleteSurrounding = b.onDelete
	ti.OnDone = b.onDone
	m.mu.Lock()
	m.bindings[winID] = b
	m.mu.Unlock()
	return b, nil
}

// SetCaretOffset 设置客户区→surface 的 y 偏移（CSD 标题栏高度）。
func (m *nativeIM) SetCaretOffset(winID uintptr, dy int32) {
	m.mu.Lock()
	b := m.bindings[winID]
	m.mu.Unlock()
	if b == nil {
		return
	}
	b.m.mu.Lock()
	b.caretOffsetY = dy
	b.m.mu.Unlock()
	b.pushCaret()
}

// onLeave 合成器收回焦点：清待定并取消组合（输入法已不在本窗）。
func (b *nativeBinding) onLeave() {
	tracef("ti3: leave win=%d", b.surface)
	b.m.mu.Lock()
	b.hasPreedit, b.hasCommit, b.dels = false, false, nil
	c := b.client
	comp := b.composing
	b.composing = false
	b.m.mu.Unlock()
	if c != nil && comp && !c.Value().Composing.IsEmpty() {
		c.CancelComposing()
	}
}

// onPreedit 暂存 preedit_string（done 前不改变编辑模型）。
func (b *nativeBinding) onPreedit(text string, beg, end int32) {
	b.m.mu.Lock()
	b.hasPreedit, b.pText, b.pBeg, b.pEnd = true, text, beg, end
	b.m.mu.Unlock()
}

// onCommit 暂存 commit_string。
func (b *nativeBinding) onCommit(text string) {
	b.m.mu.Lock()
	b.hasCommit, b.pCommit = true, text
	b.m.mu.Unlock()
}

// onDelete 暂存 delete_surrounding_text。协议长度是 UTF-8 字节，客户端
// 删除 API 是 rune 语义，必须按缓存周边文本换算（CJK 3 字节≠3 字）。
func (b *nativeBinding) onDelete(before, after uint32) {
	b.m.mu.Lock()
	text, cur, ok := b.surroundText, b.surroundCursor, b.surroundOK
	b.m.mu.Unlock()
	beforeRunes, afterRunes := int(before), int(after)
	if ok {
		curByte := int(runeToByte(text, cur))
		if curByte > len(text) {
			curByte = len(text)
		}
		bStart := curByte - int(before)
		if bStart < 0 {
			bStart = 0
		}
		beforeRunes = utf8.RuneCountInString(text[bStart:curByte])
		aEnd := curByte + int(after)
		if aEnd > len(text) {
			aEnd = len(text)
		}
		afterRunes = utf8.RuneCountInString(text[curByte:aEnd])
	}
	b.m.mu.Lock()
	b.dels = append(b.dels, [2]uint32{uint32(beforeRunes), uint32(afterRunes)})
	b.m.mu.Unlock()
}

// onDone 应用整帧。serial=该对象已收到的 commit 请求数；应用侧未提交时
// 输入法连续提交会重复同一 serial，故重复/回退 serial 均为合法帧
// （GTK 同语义：事件照常应用，serial 仅用于诊断/变更通知门槛）。
func (b *nativeBinding) onDone(serial uint32) {
	b.m.mu.Lock()
	b.doneSerial = serial
	b.m.mu.Unlock()
	b.applyFrame()
}

// applyFrame 在 done 时一次性应用本帧（删除→提交→preedit）。
func (b *nativeBinding) applyFrame() {
	b.m.mu.Lock()
	c := b.client
	hasCommit, commit := b.hasCommit, b.pCommit
	hasPreedit, text := b.hasPreedit, b.pText
	beg, _ := b.pBeg, b.pEnd
	dels := b.dels
	b.hasCommit, b.hasPreedit, b.dels = false, false, nil
	comp := b.composing
	b.m.mu.Unlock()
	if c == nil {
		return
	}
	tracef("ti3: frame win=%d commit=%q(%v) preedit=%q(%v)", b.surface, commit, hasCommit, text, hasPreedit)
	if d, ok := c.(textinput.SurroundingTextDeleter); ok {
		for _, del := range dels {
			if del[0] > 0 {
				d.DeleteSurroundingText(-int(del[0]), uint(del[0]))
			}
			if del[1] > 0 {
				d.DeleteSurroundingText(0, uint(del[1]))
			}
		}
	}
	if hasCommit && commit != "" {
		if comp || !c.Value().Composing.IsEmpty() {
			c.CommitComposing(commit)
		} else {
			c.InsertText(commit)
		}
		comp = false
	}
	if hasPreedit {
		if text == "" {
			if !c.Value().Composing.IsEmpty() {
				c.CancelComposing()
			}
			comp = false
		} else {
			v := c.Value()
			r := v.Composing
			if r.IsEmpty() {
				r = v.Selection
			}
			style := textinput.UnderlineStyle
			if beg >= 0 {
				style.Cursor = byteToRune(text, int(beg))
			}
			c.SetComposingRegion(r, text, style)
			comp = true
		}
	}
	b.m.mu.Lock()
	b.composing = comp
	b.m.mu.Unlock()
}

// byteToRune 把协议字节偏移换算为 rune 数（越界钳制）。
func byteToRune(s string, off int) int {
	if off <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if i >= off {
			return n
		}
		n++
	}
	return n
}

// pushLocked 向输入法下发光标矩形（surface 局部坐标）。
func (b *nativeBinding) pushCaret() {
	b.m.mu.Lock()
	ti, ok, caret, dy := b.ti, b.caretOK, b.caret, b.caretOffsetY
	b.m.mu.Unlock()
	if ti == nil || !ok {
		return
	}
	caret = caret.Offset(0, float32(dy))
	tracef("ti3: caret win=%d rect=%v", b.surface, caret)
	ti.SetCursorRectangle(int32(caret.Min.X), int32(caret.Min.Y), int32(caret.W()), int32(caret.H()))
	ti.Commit()
}

// Focus 实现 textinput.Binding：密码不接输入法（禁用），其余 enable。
func (b *nativeBinding) Focus(c textinput.Client, t textinput.InputType) error {
	b.m.mu.Lock()
	b.client, b.typ = c, t
	// 换编辑焦点：清掉旧窗口/旧控件的待定帧，防止迟到的 done 作用到
	// 新 Client；周边文本由紧随其后的 SyncSurrounding 重发。
	b.hasPreedit, b.hasCommit, b.dels = false, false, nil
	b.composing = false
	b.surroundOK = false
	ti := b.ti
	b.m.mu.Unlock()
	if ti == nil {
		return nil
	}
	if t == textinput.InputPassword {
		ti.Disable()
		ti.Commit()
		return nil
	}
	b.enableTI()
	return nil
}

// enableTI 按当前编辑语义重发 enable/content_type/caret（enter 与 Focus
// 共用；协议 enable 会复位同帧之前的 set_*，必须 enable 先行）。
func (b *nativeBinding) enableTI() {
	b.m.mu.Lock()
	ti, t, caret, caretOK, dy := b.ti, b.typ, b.caret, b.caretOK, b.caretOffsetY
	surroundOK := b.surroundOK
	surroundText, surroundCursor, surroundAnchor := b.surroundText, b.surroundCursor, b.surroundAnchor
	b.m.mu.Unlock()
	if ti == nil || t == textinput.InputPassword {
		return
	}
	ti.Enable()
	hint, purpose := contentTypeFor(t)
	ti.SetContentType(hint, purpose)
	if caretOK {
		caret = caret.Offset(0, float32(dy))
		tracef("ti3: caret win=%d rect=%v", b.surface, caret)
		ti.SetCursorRectangle(int32(caret.Min.X), int32(caret.Min.Y), int32(caret.W()), int32(caret.H()))
	}
	// enable 使此前全部状态失效：周边文本必须重发（输入源切换/回焦后
	// 引擎才拿得到上下文）。
	if surroundOK {
		ti.SetSurroundingText(surroundText, runeToByte(surroundText, surroundCursor), runeToByte(surroundText, surroundAnchor))
		ti.SetTextChangeCause(1)
	}
	ti.Commit()
	tracef("ti3: enable win=%d typ=%d", b.surface, t)
}

// Blur 实现 textinput.Binding。
func (b *nativeBinding) Blur() {
	b.m.mu.Lock()
	b.client = nil
	b.composing = false
	b.hasPreedit, b.hasCommit, b.dels = false, false, nil
	ti := b.ti
	b.m.mu.Unlock()
	if ti != nil {
		ti.Disable()
		ti.Commit()
	}
}

// SetCaret 实现 textinput.Binding（物理像素客户区矩形）。
func (b *nativeBinding) SetCaret(rect geom.Rect) {
	b.m.mu.Lock()
	if rect == b.caret && b.caretOK {
		b.m.mu.Unlock()
		return
	}
	b.caret, b.caretOK = rect, true
	active := b.client != nil && b.typ != textinput.InputPassword
	b.m.mu.Unlock()
	if active {
		b.pushCaret()
	}
}

// SetSurroundingText 实现 textinput.SurroundingTexter（字节偏移上报）。
func (b *nativeBinding) SetSurroundingText(text string, cursor, anchor int) {
	b.m.mu.Lock()
	ti, typ, focused := b.ti, b.typ, b.client != nil
	b.surroundText, b.surroundCursor, b.surroundAnchor = text, cursor, anchor
	b.surroundOK = true
	b.m.mu.Unlock()
	if ti == nil || !focused || typ == textinput.InputPassword {
		return
	}
	b.sendSurrounding(ti, text, cursor, anchor)
}

// sendSurrounding 下发缓存周边文本；cause=1（other：应用侧文本变化）。
func (b *nativeBinding) sendSurrounding(ti *TextInputV3, text string, cursor, anchor int) {
	ti.SetSurroundingText(text, runeToByte(text, cursor), runeToByte(text, anchor))
	ti.SetTextChangeCause(1)
	ti.Commit()
}

// runeToByte 把 rune 偏移换算为字节偏移。
func runeToByte(s string, off int) uint32 {
	if off <= 0 {
		return 0
	}
	n := 0
	for idx := range s {
		if n >= off {
			return uint32(idx)
		}
		n++
	}
	return uint32(len(s))
}

// Detach 实现 textinput.Binding：销毁本窗输入对象。
func (b *nativeBinding) Detach() {
	b.m.mu.Lock()
	ti := b.ti
	b.ti = nil
	delete(b.m.bindings, uintptr(b.surface))
	b.m.mu.Unlock()
	if ti != nil {
		ti.Destroy()
	}
}

var _ textinput.Method = (*nativeIM)(nil)
var _ textinput.Binding = (*nativeBinding)(nil)
var _ textinput.SurroundingTexter = (*nativeBinding)(nil)
