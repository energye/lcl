package wg

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// 窗口底跟随主题（P1 验收）：Options.Background 零值 = 跟随
// theme.Color.Background；显式值不随主题变化。
func TestSetThemeBackgroundFollows(t *testing.T) {
	pixAt := func(c *Container, x, y int) geom.Color {
		t.Helper()
		px := c.Backing().Pix()
		v := px[y*c.Backing().W()+x]
		return geom.RGBA(uint8(v>>16), uint8(v>>8), uint8(v))
	}

	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(200, 150)
	c.Mount(scene.Empty())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	light := theme.Default().Color.Background
	if got := pixAt(c, 5, 5); got != light {
		t.Fatalf("浅色窗口底 = %v，期望主题背景 %v", got, light)
	}
	c.SetTheme(theme.Dark())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	dark := theme.Dark().Color.Background
	if got := pixAt(c, 5, 5); got != dark {
		t.Fatalf("暗色窗口底 = %v，期望主题背景 %v（窗口底未跟随主题）", got, dark)
	}
	// 再切回：底色跟随回来。
	c.SetTheme(theme.Default())
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := pixAt(c, 5, 5); got != light {
		t.Fatalf("切回浅色后窗口底 = %v，期望 %v", got, light)
	}

	// 显式 Background：不随主题变化。
	opts := DefaultOptions()
	opts.Background = geom.RGBA(10, 20, 30)
	c2 := NewHeadless(opts)
	defer c2.Close()
	c2.Resize(200, 150)
	c2.Mount(scene.Empty())
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := pixAt(c2, 5, 5); got != geom.RGBA(10, 20, 30) {
		t.Fatalf("显式底色 = %v，期望 10,20,30", got)
	}
	c2.SetTheme(theme.Dark())
	if _, err := c2.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if got := pixAt(c2, 5, 5); got != geom.RGBA(10, 20, 30) {
		t.Fatalf("显式底色切主题后被改 = %v", got)
	}
}
