//go:build windows

package tsf

import (
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

// tsfStore 是 Go 实现的 ITextStoreACP。
//
// 对象首字段必须是 vtable 指针（COM 接口指针指向这里）。
type tsfStore struct {
	vtbl *storeVtbl

	refs        int32
	winID       uintptr
	method      *Method
	host        textinput.Host
	client      textinput.Client
	sink        uintptr // ITextStoreACPSink
	locked      bool
	composing   bool
	caret       geom.Rect // DIP
	caretOK     bool
	comp        *compSink // 组合 sink（框架在 CreateContext 后会 QI）
	notifyDepth int
}

// storeVtbl 必须与 msctf.h ITextStoreACP 方法顺序严格一致（29 项）。
type storeVtbl struct {
	QueryInterface, AddRef, Release uintptr

	AdviseSink, UnadviseSink, RequestLock, GetStatus, QueryInsert,
	GetSelection, SetSelection, GetText, SetText, GetFormattedText,
	GetEmbedded, QueryInsertEmbedded, InsertEmbedded, InsertTextAtSelection,
	InsertEmbeddedAtSelection, RequestSupportedAttrs, RequestAttrsAtPosition,
	RequestAttrsTransitioningAtPosition, FindNextAttrTransition,
	RetrieveRequestedAttrs, GetEndACP, GetActiveView, GetACPFromPoint,
	GetTextExt, GetScreenExt, GetWnd uintptr
}

var (
	storeQIPtr                = syscall.NewCallback(storeQI)
	storeAddRefPtr            = syscall.NewCallback(storeAddRef)
	storeReleasePtr           = syscall.NewCallback(storeRelease)
	storeAdvisePtr            = syscall.NewCallback(storeAdviseSink)
	storeUnadvisePtr          = syscall.NewCallback(storeUnadviseSink)
	storeRequestLockPtr       = syscall.NewCallback(storeRequestLock)
	storeGetStatusPtr         = syscall.NewCallback(storeGetStatus)
	storeQueryInsertPtr       = syscall.NewCallback(storeQueryInsert)
	storeGetSelectionPtr      = syscall.NewCallback(storeGetSelection)
	storeSetSelectionPtr      = syscall.NewCallback(storeSetSelection)
	storeGetTextPtr           = syscall.NewCallback(storeGetText)
	storeSetTextPtr           = syscall.NewCallback(storeSetText)
	storeGetFormattedPtr      = syscall.NewCallback(storeGetFormattedText)
	storeGetEmbeddedPtr       = syscall.NewCallback(storeGetEmbedded)
	storeQueryInsEmbPtr       = syscall.NewCallback(storeQueryInsertEmbedded)
	storeInsertEmbeddedPtr    = syscall.NewCallback(storeInsertEmbedded)
	storeInsertAtSelectionPtr = syscall.NewCallback(storeInsertTextAtSelection)
	storeInsertEmbAtSelPtr    = syscall.NewCallback(storeInsertEmbeddedAtSelection)
	storeReqSupportedAttrsPtr = syscall.NewCallback(storeRequestSupportedAttrs)
	storeReqAttrsAtPosPtr     = syscall.NewCallback(storeRequestAttrsAtPosition)
	storeReqAttrsTransPtr     = syscall.NewCallback(storeRequestAttrsTransitioningAtPosition)
	storeFindNextAttrPtr      = syscall.NewCallback(storeFindNextAttrTransition)
	storeRetrieveAttrsPtr     = syscall.NewCallback(storeRetrieveRequestedAttrs)
	storeGetEndACPPtr         = syscall.NewCallback(storeGetEndACP)
	storeGetActiveViewPtr     = syscall.NewCallback(storeGetActiveView)
	storeGetACPFromPointPtr   = syscall.NewCallback(storeGetACPFromPoint)
	storeGetTextExtPtr        = syscall.NewCallback(storeGetTextExt)
	storeGetScreenExtPtr      = syscall.NewCallback(storeGetScreenExt)
	storeGetWndPtr            = syscall.NewCallback(storeGetWnd)
)

var storeVTable = &storeVtbl{
	QueryInterface: storeQIPtr, AddRef: storeAddRefPtr, Release: storeReleasePtr,
	AdviseSink: storeAdvisePtr, UnadviseSink: storeUnadvisePtr, RequestLock: storeRequestLockPtr,
	GetStatus: storeGetStatusPtr, QueryInsert: storeQueryInsertPtr,
	GetSelection: storeGetSelectionPtr, SetSelection: storeSetSelectionPtr,
	GetText: storeGetTextPtr, SetText: storeSetTextPtr,
	GetFormattedText: storeGetFormattedPtr, GetEmbedded: storeGetEmbeddedPtr,
	QueryInsertEmbedded: storeQueryInsEmbPtr, InsertEmbedded: storeInsertEmbeddedPtr,
	InsertTextAtSelection: storeInsertAtSelectionPtr, InsertEmbeddedAtSelection: storeInsertEmbAtSelPtr,
	RequestSupportedAttrs: storeReqSupportedAttrsPtr, RequestAttrsAtPosition: storeReqAttrsAtPosPtr,
	RequestAttrsTransitioningAtPosition: storeReqAttrsTransPtr, FindNextAttrTransition: storeFindNextAttrPtr,
	RetrieveRequestedAttrs: storeRetrieveAttrsPtr, GetEndACP: storeGetEndACPPtr,
	GetActiveView: storeGetActiveViewPtr, GetACPFromPoint: storeGetACPFromPointPtr,
	GetTextExt: storeGetTextExtPtr, GetScreenExt: storeGetScreenExtPtr, GetWnd: storeGetWndPtr,
}

func newStore(winID uintptr, host textinput.Host) *tsfStore {
	return &tsfStore{vtbl: storeVTable, refs: 1, winID: winID, host: host}
}

func storeOf(this uintptr) *tsfStore { return (*tsfStore)(ptrFromUintptr(this)) }

func (s *tsfStore) value() textinput.EditValue {
	if s.client == nil {
		return textinput.EditValue{}
	}
	return s.client.Value()
}

// selState 只取选区/组合区间：大文档取选区不得物化全文。
func (s *tsfStore) selState() (textinput.TextRange, textinput.TextRange) {
	if p, ok := s.client.(textinput.SelectionProvider); ok {
		return p.SelectionState()
	}
	v := s.value()
	return v.Selection, v.Composing
}

// acpLenW 返回全文 ACP 长度（窗口能力优先）。
func (s *tsfStore) acpLenW() int32 {
	if p, ok := s.client.(textinput.ACPTextProvider); ok {
		return p.ACPLen()
	}
	return acpLen(s.value().Text)
}

// sliceACPW 返回 ACP 区间文本（窗口能力优先）。
func (s *tsfStore) sliceACPW(st, en int32) string {
	if p, ok := s.client.(textinput.ACPTextProvider); ok {
		return p.SliceACP(st, en)
	}
	units := utf16.Encode([]rune(s.value().Text))
	total := int32(len(units))
	if st < 0 {
		st = 0
	}
	if en > total {
		en = total
	}
	if en <= st {
		return ""
	}
	return string(utf16.Decode(units[st:en]))
}

// runeLenW 返回全文 rune 数（窗口能力优先）。
func (s *tsfStore) runeLenW() int32 {
	if p, ok := s.client.(textinput.TextWindowProvider); ok {
		return p.RuneLen()
	}
	return runeLen(s.value().Text)
}

// acpToRuneW / runeToACPW 做 ACP↔rune 换算（窗口能力优先，按行扫描）。
func (s *tsfStore) acpToRuneW(acp int32) int32 {
	if p, ok := s.client.(textinput.ACPTextProvider); ok {
		return p.RuneOfACP(acp)
	}
	return acpToRune(s.value().Text, acp)
}

func (s *tsfStore) runeToACPW(runeIdx int32) int32 {
	if p, ok := s.client.(textinput.ACPTextProvider); ok {
		return p.ACPOfRune(runeIdx)
	}
	return runeToACP(s.value().Text, runeIdx)
}

// ── IUnknown ────────────────────────────────────────────────────────

func storeQI(this, riid, ppv uintptr) uintptr {
	s := storeOf(this)
	if ppv == 0 {
		return hrEInvalidArg
	}
	id := (*guid)(ptrFromUintptr(riid))
	if guidEq(id, &iidIUnknown) || guidEq(id, &iidTextStoreACP) {
		atomic.AddInt32(&s.refs, 1)
		writeUintptr(ppv, this)
		return hrSOK
	}
	if guidEq(id, &iidCompSink) && s.comp != nil {
		atomic.AddInt32(&s.comp.refs, 1)
		writeUintptr(ppv, uintptr(unsafe.Pointer(s.comp)))
		tracef("store_qi_comp")
		return hrSOK
	}
	writeUintptr(ppv, 0)
	tracef("store_qi_miss %08X", id.Data1)
	return hrENoInterface
}

func storeAddRef(this uintptr) uintptr {
	s := storeOf(this)
	return uintptr(atomic.AddInt32(&s.refs, 1))
}

func storeRelease(this uintptr) uintptr {
	s := storeOf(this)
	return uintptr(atomic.AddInt32(&s.refs, -1))
}

func guidEq(a, b *guid) bool { return a != nil && b != nil && *a == *b }

// ── sink / 锁 ───────────────────────────────────────────────────────

func storeAdviseSink(this, riid, punk, mask uintptr) uintptr {
	s := storeOf(this)
	id := (*guid)(ptrFromUintptr(riid))
	if !guidEq(id, &iidTextStoreSink) {
		return hrEInvalidArg
	}
	if s.sink != 0 {
		comCall(s.sink, 2) // Release
	}
	s.sink = punk
	if punk != 0 {
		comCall(punk, 1) // AddRef
	}
	tracef("store_advise mask=%d", mask)
	return hrSOK
}

func storeUnadviseSink(this, punk uintptr) uintptr {
	s := storeOf(this)
	if s.sink != 0 {
		comCall(s.sink, 2)
		s.sink = 0
	}
	return hrSOK
}

func storeRequestLock(this, flags, phr uintptr) uintptr {
	s := storeOf(this)
	tracef("lock_req flags=%x locked=%v", flags, s.locked)
	if s.sink == 0 {
		writeHR(phr, hrEFail)
		return hrEFail
	}
	if s.locked {
		// 嵌套锁：同步授予已持有；告知调用方已有同步锁即可。
		writeHR(phr, 0x80040202) // TS_E_SYNCHRONOUS
		return hrSOK
	}
	s.locked = true
	comCall(s.sink, 8, flags) // ITextStoreACPSink::OnLockGranted
	s.locked = false
	writeInt32(phr, hrSOK)
	return hrSOK
}

// ── 查询类 ──────────────────────────────────────────────────────────

func storeGetStatus(this, pdcs uintptr) uintptr {
	if pdcs != 0 {
		s := storeOf(this)
		st := (*tsStatus)(ptrFromUintptr(pdcs))
		st.DwDynamicFlags, st.DwStaticFlags = 0, 0
		if s.client != nil {
			if ro, ok := s.client.(textinput.ReadOnlyState); ok && ro.ReadOnly() {
				st.DwStaticFlags = 0x00000002 // TS_SD_READONLY
			}
		}
	}
	return hrSOK
}

func storeQueryInsert(this, start, end, cch, pstart, pend uintptr) uintptr {
	total := storeOf(this).acpLenW()
	s, e := int32(uint32(start)), int32(uint32(end))
	if s < 0 || s > total || e < s || e > total {
		return hrEInvalidArg
	}
	writeInt32(pstart, s)
	writeInt32(pend, s+int32(uint32(cch)))
	return hrSOK
}

func storeGetSelection(this, index, count, psel, pfetched uintptr) uintptr {
	if psel == 0 || count == 0 {
		return hrEInvalidArg
	}
	s := storeOf(this)
	selRange, _ := s.selState()
	tracef("get_sel rune=%d..%d", selRange.Start, selRange.End)
	sel := (*tsSelectionACP)(ptrFromUintptr(psel))
	sel.AcpStart = s.runeToACPW(selRange.Start)
	sel.AcpEnd = s.runeToACPW(selRange.End)
	sel.Style.Ase = 0
	writeU32(pfetched, 1)
	return hrSOK
}

func storeSetSelection(this, count, psel uintptr) uintptr {
	if count == 0 || psel == 0 {
		return hrEInvalidArg
	}
	s := storeOf(this)
	if s.client == nil {
		return hrEFail
	}
	sel := (*tsSelectionACP)(ptrFromUintptr(psel))
	r := textinput.RangeOf(s.acpToRuneW(sel.AcpStart), s.acpToRuneW(sel.AcpEnd))
	if setter, ok := s.client.(textinput.SelectionSetter); ok {
		setter.SetSelection(r)
	}
	return hrSOK
}

// ── 文本读写 ────────────────────────────────────────────────────────

func storeGetText(this, start, end, pch, cchReq, pcch, prun, runReq, prunRet, pnext uintptr) uintptr {
	s := storeOf(this)
	total := s.acpLenW()
	st, en := int32(uint32(start)), int32(uint32(end))
	if st < 0 {
		st = 0
	}
	if en < 0 || en > total {
		en = total
	}
	if st > total {
		st = total
	}
	if en < st {
		en = st
	}
	n := en - st
	if n > int32(uint32(cchReq)) {
		n = int32(uint32(cchReq))
	}
	if traceReady() {
		tracef("get_text %d..%d req=%d n=%d", st, en, int32(uint32(cchReq)), n)
	}
	if n > 0 && pch != 0 {
		// 只取请求窗口（大文档绝不能 Encode(全文)：1300 万字符级文档
		// 每次 GetText 物化全文会卡死 UI 线程——长行 demo 在 TSF 后端
		// 全部交互失效的实证）。
		units := utf16.Encode([]rune(s.sliceACPW(st, st+n)))
		if m := int32(len(units)); m < n {
			n = m
		}
		dst := unsafe.Slice((*uint16)(ptrFromUintptr(pch)), n)
		copy(dst, units[:n])
	}
	writeU32(pcch, uint32(n))
	if prun != 0 && runReq > 0 && prunRet != 0 {
		run := (*tsRunInfo)(ptrFromUintptr(prun))
		run.UCount = uint32(n)
		run.Type = 0 // TS_RT_PLAIN
		writeU32(prunRet, 1)
	} else {
		writeU32(prunRet, 0)
	}
	writeInt32(pnext, st+n)
	return hrSOK
}

func storeSetText(this, flags, start, end, pch, cch, pchange uintptr) uintptr {
	s := storeOf(this)
	text := utf16Slice(pch, int32(uint32(cch)))
	st, en := int32(uint32(start)), int32(uint32(end))
	newEnd, ok := s.replaceACP(st, en, text, s.composing)
	if ok && pchange != 0 {
		ch := (*tsTextChange)(ptrFromUintptr(pchange))
		ch.AcpStart, ch.AcpOldEnd, ch.AcpNewEnd = st, en, newEnd
	}
	s.notifyText(st, en, newEnd)
	if traceReady() {
		tracef("store_set %d %d %q -> %q", st, en, text, s.value().Text)
	}
	return hrSOK
}

func storeInsertTextAtSelection(this, flags, pch, cch, pstart, pend, pchange uintptr) uintptr {
	s := storeOf(this)
	if s.client == nil {
		return hrEFail
	}
	text := utf16Slice(pch, int32(uint32(cch)))
	sel, _ := s.selState()
	sel = sel.Clamp(s.runeLenW())
	if s.composing {
		s.client.SetComposingRegion(sel, text, textinput.UnderlineStyle)
	} else {
		s.client.InsertText(text)
	}
	acpStart := s.runeToACPW(sel.Start)
	acpEnd := acpStart + int32(len(utf16.Encode([]rune(text))))
	writeInt32(pstart, acpStart)
	writeInt32(pend, acpEnd)
	if pchange != 0 {
		ch := (*tsTextChange)(ptrFromUintptr(pchange))
		ch.AcpStart, ch.AcpOldEnd, ch.AcpNewEnd = acpStart, acpStart, acpEnd
	}
	s.notifyText(acpStart, acpStart, acpEnd)
	tracef("store_insert %q", text)
	return hrSOK
}

// replaceACP 用 text 替换 ACP 区间（composing=true 走预编辑，否则落定）。
func (s *tsfStore) replaceACP(start, end int32, text string, composing bool) (newEnd int32, ok bool) {
	if s.client == nil {
		return start, false
	}
	rs := s.acpToRuneW(start)
	re := s.acpToRuneW(end)
	r := textinput.RangeOf(rs, re).Clamp(s.runeLenW())
	s.client.SetComposingRegion(r, text, textinput.UnderlineStyle)
	if !composing {
		s.client.CommitComposing(text)
		// 提交可能被模型层按 MaxLen 截断：ACP 终点取真实光标位置。
		sel, _ := s.selState()
		return s.runeToACPW(sel.End), true
	}
	return s.runeToACPW(r.Start + runeLen(text)), true
}

func (s *tsfStore) notifyText(start, oldEnd, newEnd int32) {
	if s.sink == 0 {
		return
	}
	ch := tsTextChange{AcpStart: start, AcpOldEnd: oldEnd, AcpNewEnd: newEnd}
	comCall(s.sink, 3, 0, uintptr(unsafe.Pointer(&ch)))
	comCall(s.sink, 4)
}

// armCommitChars 布置提交结果抑制：TIP 若同时补发 WM_CHAR，宿主按
// UTF-16 码元吞掉，避免重复上屏。
func (s *tsfStore) armCommitChars(txt string) {
	if s.method != nil && txt != "" {
		s.method.ArmSuppress(s.winID, txt)
	}
}

// notifyAppEdit 把应用侧编辑/选区变化推给 TIP（文本流一致性契约）。
// ch 为 nil 表示仅选区变化；ACP 旧/新长度来自编辑器记录的 UTF-16 单位数。
func (s *tsfStore) notifyAppEdit(ch *textinput.EditChange, selStart, selEnd int32) {
	if s.sink == 0 || s.client == nil {
		return
	}
	// 重入防护：通知期间 TIP 若反向触发应用侧编辑（病理场景），跳过
	// 嵌套通知防止递归爆栈；选区类回调走平台编辑抑制，不会到这里。
	if s.notifyDepth > 0 {
		tracef("app_edit reentry skipped")
		return
	}
	s.notifyDepth++
	defer func() { s.notifyDepth-- }()
	if ch != nil {
		a := s.runeToACPW(ch.Start)
		tc := tsTextChange{AcpStart: a, AcpOldEnd: a + ch.OldUnits, AcpNewEnd: a + ch.NewUnits}
		tracef("app_edit acp=%d..%d->%d sel=%d..%d", tc.AcpStart, tc.AcpOldEnd, tc.AcpNewEnd, selStart, selEnd)
		comCall(s.sink, 3, 0, uintptr(unsafe.Pointer(&tc))) // OnTextChange
	} else {
		tracef("app_sel %d..%d", selStart, selEnd)
	}
	comCall(s.sink, 4) // OnSelectionChange
}

// ── 其余方法 ────────────────────────────────────────────────────────

func storeGetFormattedText(this, start, end, pp uintptr) uintptr     { return hrENotImpl }
func storeGetEmbedded(this, pos, rguid, riid, ppunk uintptr) uintptr { return hrENotImpl }

func storeQueryInsertEmbedded(this, pguid, pfmt, pok uintptr) uintptr {
	writeInt32(pok, 0)
	return hrSOK
}

func storeInsertEmbedded(this, flags, start, end, pdata, pchange uintptr) uintptr {
	return hrENotImpl
}

func storeInsertEmbeddedAtSelection(this, flags, pdata, pstart, pend, pchange uintptr) uintptr {
	return hrENotImpl
}

func storeRequestSupportedAttrs(this, flags, cfilter, pfilter uintptr) uintptr { return hrSOK }
func storeRequestAttrsAtPosition(this, pos, cfilter, pfilter, flags uintptr) uintptr {
	return hrSOK
}
func storeRequestAttrsTransitioningAtPosition(this, pos, cfilter, pfilter, flags uintptr) uintptr {
	return hrSOK
}

func storeFindNextAttrTransition(this, start, halt, cfilter, pfilter, flags, pnext, pfound, poffset uintptr) uintptr {
	writeInt32(pnext, 0)
	writeInt32(pfound, 0)
	writeInt32(poffset, 0)
	return hrSOK
}

func storeRetrieveRequestedAttrs(this, count, pavals, pfetched uintptr) uintptr {
	writeU32(pfetched, 0)
	return hrSOK
}

func storeGetEndACP(this, pacp uintptr) uintptr {
	writeInt32(pacp, storeOf(this).acpLenW())
	return hrSOK
}

func storeGetActiveView(this, pvc uintptr) uintptr {
	writeU32(pvc, 1)
	return hrSOK
}

// storeGetACPFromPoint 把屏幕坐标点换算成真实 ACP（点击定位/组合内重定位）。
// 优先走客户端点映射能力；无映射时退回当前光标。
func storeGetACPFromPoint(this, vc, ppt, flags, pacp uintptr) uintptr {
	s := storeOf(this)
	sel, _ := s.selState()
	run := sel.End
	if ppt != 0 && s.client != nil {
		pt := (*point)(ptrFromUintptr(ppt))
		cp := point{X: pt.X, Y: pt.Y}
		procScreenToClient.Call(s.winID, uintptr(unsafe.Pointer(&cp)))
		scale := float32(1)
		if s.host != nil && s.winID != 0 {
			if v := s.host.Scale(s.winID); v > 0 {
				scale = v
			}
		}
		if p, ok := s.client.(textinput.PointToACPProvider); ok {
			if r, ok2 := p.PointToACP(float32(cp.X)/scale, float32(cp.Y)/scale); ok2 {
				run = r
			}
		}
	}
	writeInt32(pacp, s.runeToACPW(run))
	return hrSOK
}

// storeGetTextExt 返回指定范围的**屏幕坐标**包围盒（TSF 契约）。
//
// 文档明确要求屏幕坐标（ITextStoreACP::GetTextExt：
// "receives the bounding box, in screen coordinates"）。此前返回客户区
// 坐标，TIP 当屏幕坐标用 → 候选窗偏移窗口原点并被视图矩形裁剪贴边
// （真窗表现：候选框跑到文本框上方/屏幕左侧）。单行布局按光标矩形返回。
func storeGetTextExt(this, vc, start, end, prc, pclipped uintptr) uintptr {
	s := storeOf(this)
	tracef("get_text_ext %d %d", int32(uint32(start)), int32(uint32(end)))
	if prc == 0 {
		return hrEInvalidArg
	}
	scale := float32(1)
	if s.host != nil && s.winID != 0 {
		if v := s.host.Scale(s.winID); v > 0 {
			scale = v
		}
	}
	r := s.caret
	if !s.caretOK {
		r = geom.RectXYWH(0, 0, 2, 16)
	}
	rc := (*rect)(ptrFromUintptr(prc))
	rc.Left = int32(r.Min.X * scale)
	rc.Top = int32(r.Min.Y * scale)
	rc.Right = rc.Left + int32(r.W()*scale)
	rc.Bottom = rc.Top + int32(r.H()*scale)
	// 客户区 → 屏幕（hwnd 最小化时拿不到原点，退回客户区口径由 TIP 处理）。
	var origin point
	procClientToScreen.Call(s.winID, uintptr(unsafe.Pointer(&origin)))
	rc.Left += origin.X
	rc.Right += origin.X
	rc.Top += origin.Y
	rc.Bottom += origin.Y
	tracef("get_text_ext_rect %d %d %d %d origin=%d,%d", rc.Left, rc.Top, rc.Right, rc.Bottom, origin.X, origin.Y)
	writeInt32(pclipped, 0)
	return hrSOK
}

func storeGetScreenExt(this, vc, prc uintptr) uintptr {
	s := storeOf(this)
	if prc == 0 || s.winID == 0 {
		return hrEInvalidArg
	}
	var rc rect
	procGetClientRect.Call(s.winID, uintptr(unsafe.Pointer(&rc)))
	pt := point{}
	procClientToScreen.Call(s.winID, uintptr(unsafe.Pointer(&pt)))
	out := (*rect)(ptrFromUintptr(prc))
	out.Left, out.Top = rc.Left+pt.X, rc.Top+pt.Y
	out.Right, out.Bottom = rc.Right+pt.X, rc.Bottom+pt.Y
	return hrSOK
}

func storeGetWnd(this, vc, phwnd uintptr) uintptr {
	writeUintptr(phwnd, storeOf(this).winID)
	return hrSOK
}

// ── UTF-16 / ACP 换算 ───────────────────────────────────────────────

func acpLen(s string) int32 { return int32(len(utf16.Encode([]rune(s)))) }

func runeLen(s string) int32 { return int32(utf8.RuneCountInString(s)) }

func runeToACP(s string, runeIdx int32) int32 {
	if runeIdx <= 0 {
		return 0
	}
	r := []rune(s)
	if int(runeIdx) > len(r) {
		runeIdx = int32(len(r))
	}
	n := int32(0)
	for _, ch := range r[:runeIdx] {
		if ch > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func acpToRune(s string, acp int32) int32 {
	if acp <= 0 {
		return 0
	}
	r := []rune(s)
	used := int32(0)
	for i, ch := range r {
		w := int32(1)
		if ch > 0xFFFF {
			w = 2
		}
		if used+w > acp {
			return int32(i)
		}
		used += w
	}
	return int32(len(r))
}

func utf16Slice(p uintptr, cch int32) string {
	if p == 0 || cch <= 0 {
		return ""
	}
	units := unsafe.Slice((*uint16)(ptrFromUintptr(p)), cch)
	return string(utf16.Decode(units))
}
