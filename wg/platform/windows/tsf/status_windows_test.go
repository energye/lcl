//go:build windows

package tsf

import (
	"testing"
	"unsafe"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/textinput"
)

type roClient struct{ ro bool }

func (c roClient) Value() textinput.EditValue { return textinput.EditValue{} }
func (c roClient) InsertText(string)          {}
func (c roClient) DeleteBackward()            {}
func (c roClient) DeleteForward()             {}
func (c roClient) SetComposingRegion(textinput.TextRange, string, textinput.CompositionStyle) {
}
func (c roClient) CommitComposing(string) {}
func (c roClient) CancelComposing()       {}
func (c roClient) PerformAction(textinput.Action) {
}
func (c roClient) CursorRect() geom.Rect { return geom.Rect{} }
func (c roClient) ReadOnly() bool        { return c.ro }

// TestGetStatusReadOnly GetStatus 上报 TS_SD_READONLY 静态标志。
func TestGetStatusReadOnly(t *testing.T) {
	s := &tsfStore{client: roClient{ro: true}}
	var st tsStatus
	storeGetStatus(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&st)))
	if st.DwStaticFlags != 0x00000002 {
		t.Fatalf("只读静态标志 = %#x", st.DwStaticFlags)
	}
	s2 := &tsfStore{client: roClient{}}
	var st2 tsStatus
	storeGetStatus(uintptr(unsafe.Pointer(s2)), uintptr(unsafe.Pointer(&st2)))
	if st2.DwStaticFlags != 0 {
		t.Fatalf("非只读标志 = %#x", st2.DwStaticFlags)
	}
}
