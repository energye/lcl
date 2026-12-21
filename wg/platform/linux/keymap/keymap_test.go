package keymap

import (
	"testing"

	"github.com/energye/lcl/wg/input"
)

func TestCodeFunctionalKeys(t *testing.T) {
	cases := []struct {
		ks   uint32
		code input.KeyCode
	}{
		{0xff0d, input.CodeEnter},
		{0xff8d, input.CodeEnter},
		{0xff08, input.CodeBackspace},
		{0xff09, input.CodeTab},
		{0xfe20, input.CodeTab},
		{0xff1b, input.CodeEscape},
		{0xff51, input.CodeLeft},
		{0xff52, input.CodeUp},
		{0xff53, input.CodeRight},
		{0xff54, input.CodeDown},
		{0xff50, input.CodeHome},
		{0xff57, input.CodeEnd},
		{0xff55, input.CodePageUp},
		{0xff56, input.CodePageDown},
		{0xff63, input.CodeInsert},
		{0xffff, input.CodeDelete},
		{0xffe1, input.CodeShift},
		{0xffe3, input.CodeControl},
		{0xffe9, input.CodeAlt},
		{0xff7e, input.CodeAlt},
		{0xffeb, input.CodeMeta},
		{0xffe7, input.CodeMeta},
		{0xffe5, input.CodeCapsLock},
		{0xffbe, input.CodeF1},
		{0xffc9, input.CodeF12},
	}
	for _, c := range cases {
		got, ok := Code(c.ks)
		if !ok || got != c.code {
			t.Fatalf("keysym %#x: got=%v ok=%v want=%v", c.ks, got, ok, c.code)
		}
	}
	for _, ks := range []uint32{'a', 0xff0e, 0xffb0, 0xffab, 0x1008ff11} {
		if _, ok := Code(ks); ok {
			t.Fatalf("keysym %#x 不应映射为共享功能键", ks)
		}
	}
}
