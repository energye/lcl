//go:build linux

package wayland

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// TestLoadXCursor 合成最小 Xcursor 文件：TOC + image chunk 字段与像素。
func TestLoadXCursor(t *testing.T) {
	const w, h = 4, 4
	buf := make([]byte, 28+36+w*h*4)
	copy(buf[:4], "Xcur")
	binary.LittleEndian.PutUint32(buf[4:], 16)    // header size
	binary.LittleEndian.PutUint32(buf[8:], 1<<16) // version
	binary.LittleEndian.PutUint32(buf[12:], 1)    // ntoc
	binary.LittleEndian.PutUint32(buf[16:], 0xfffd0002)
	binary.LittleEndian.PutUint32(buf[20:], 24) // nominal size
	binary.LittleEndian.PutUint32(buf[24:], 28) // image chunk pos
	pos := 28
	binary.LittleEndian.PutUint32(buf[pos:], 36)
	binary.LittleEndian.PutUint32(buf[pos+4:], 0xfffd0002)
	binary.LittleEndian.PutUint32(buf[pos+8:], 24)
	binary.LittleEndian.PutUint32(buf[pos+12:], 1)
	binary.LittleEndian.PutUint32(buf[pos+16:], w)
	binary.LittleEndian.PutUint32(buf[pos+20:], h)
	binary.LittleEndian.PutUint32(buf[pos+24:], 1)
	binary.LittleEndian.PutUint32(buf[pos+28:], 2)
	binary.LittleEndian.PutUint32(buf[pos+32:], 0)
	for i := 0; i < w*h; i++ {
		binary.LittleEndian.PutUint32(buf[pos+36+i*4:], 0xff112233)
	}
	path := filepath.Join(t.TempDir(), "cursor")
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	img, ok := loadXCursor(path, 24)
	if !ok || img == nil {
		t.Fatalf("loadXCursor 失败")
	}
	if img.w != w || img.h != h || img.hotX != 1 || img.hotY != 2 {
		t.Fatalf("字段=%dx%d hot=%d,%d", img.w, img.h, img.hotX, img.hotY)
	}
	if len(img.pix) != w*h*4 || binary.LittleEndian.Uint32(img.pix) != 0xff112233 {
		t.Fatalf("像素未按 chunk 拷贝")
	}
}

func TestCursorKindMapping(t *testing.T) {
	if cursorShape(cursorKindText) != 9 || cursorShape(cursorKindResizeEW) != 26 ||
		cursorShape(cursorKindResizeNWSE) != 29 || cursorShape(cursorKindNotAllowed) != 15 {
		t.Fatalf("cursorShape 映射错误")
	}
	if cursorForEdges(1|4) != cursorKindResizeNWSE || cursorForEdges(2|4) != cursorKindResizeNESW ||
		cursorForEdges(8) != cursorKindResizeEW || cursorForEdges(2) != cursorKindResizeNS {
		t.Fatalf("cursorForEdges 映射错误")
	}
}
