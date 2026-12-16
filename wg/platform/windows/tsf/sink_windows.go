//go:build windows

package tsf

import (
	"sync/atomic"
	"syscall"

	"github.com/energye/lcl/wg/textinput"
)

// compSink 是 Go 实现的 ITfContextOwnerCompositionSink（经 ITfSource 挂到上下文）。
type compSink struct {
	vtbl  *compSinkVtbl
	refs  int32
	store *tsfStore
}

type compSinkVtbl struct {
	QueryInterface, AddRef, Release uintptr
	OnStartComposition              uintptr
	OnUpdateComposition             uintptr
	OnEndComposition                uintptr
}

var (
	compQIPtr      = syscall.NewCallback(compQI)
	compAddRefPtr  = syscall.NewCallback(compAddRef)
	compReleasePtr = syscall.NewCallback(compRelease)
	compStartPtr   = syscall.NewCallback(compOnStart)
	compUpdatePtr  = syscall.NewCallback(compOnUpdate)
	compEndPtr     = syscall.NewCallback(compOnEnd)
)

var compVTable = &compSinkVtbl{
	QueryInterface: compQIPtr, AddRef: compAddRefPtr, Release: compReleasePtr,
	OnStartComposition: compStartPtr, OnUpdateComposition: compUpdatePtr, OnEndComposition: compEndPtr,
}

func newCompSink(st *tsfStore) *compSink {
	return &compSink{vtbl: compVTable, refs: 1, store: st}
}

func compOf(this uintptr) *compSink { return (*compSink)(ptrFromUintptr(this)) }

func compQI(this, riid, ppv uintptr) uintptr {
	cs := compOf(this)
	if ppv == 0 {
		return hrEInvalidArg
	}
	id := (*guid)(ptrFromUintptr(riid))
	if guidEq(id, &iidIUnknown) || guidEq(id, &iidCompSink) {
		atomic.AddInt32(&cs.refs, 1)
		writeUintptr(ppv, this)
		tracef("comp_qi")
		return hrSOK
	}
	writeUintptr(ppv, 0)
	return hrENoInterface
}

func compAddRef(this uintptr) uintptr {
	cs := compOf(this)
	return uintptr(atomic.AddInt32(&cs.refs, 1))
}

func compRelease(this uintptr) uintptr {
	cs := compOf(this)
	return uintptr(atomic.AddInt32(&cs.refs, -1))
}

func compOnStart(this, view, pfOk uintptr) uintptr {
	cs := compOf(this)
	cs.store.composing = true
	writeInt32(pfOk, 1)
	tracef("comp_start")
	return hrSOK
}

func compOnUpdate(this, view, pRangeNew uintptr) uintptr {
	tracef("comp_update")
	return hrSOK
}

func compOnEnd(this, view uintptr) uintptr {
	cs := compOf(this)
	cs.store.composing = false
	if c := cs.store.client; c != nil {
		if _, comp := cs.store.selState(); !comp.IsEmpty() {
			// 组合串文本只取窗口（大文档不物化全文）。
			var txt string
			if w, ok := c.(textinput.TextWindowProvider); ok {
				txt = w.SliceRunes(comp.Start, comp.End)
			} else {
				txt = c.Value().ComposingText()
			}
			c.CommitComposing(txt)
			cs.store.armCommitChars(txt)
		}
	}
	if traceReady() {
		tracef("comp_end %q", cs.store.value().Text)
	}
	return hrSOK
}
