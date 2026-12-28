package widgets

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// legacyIconNames 是任务前 wg 现有 99 名（扩展全量官方集后仍必须全部可解析）。
var legacyIconNames = []string{
	"plus", "minus", "close", "check", "info-body", "exclamation", "search", "up", "down",
	"left", "right", "menu", "calendar", "clock", "user", "home", "eye", "eye-invisible",
	"delete", "edit", "setting", "info-circle", "question-circle", "warning-circle",
	"check-circle", "close-circle", "download", "upload", "copy", "more", "star", "heart",
	"loading", "minus-circle", "holder", "inbox", "alert-fill", "close-square-fill",
	"up-circle", "down-circle", "left-circle", "right-circle", "double-left", "double-right",
	"arrow-left", "arrow-right", "database", "folder", "folder-open", "file", "file-text",
	"image", "mail", "link", "paper-clip", "printer", "lock", "unlock", "key", "poweroff",
	"reload", "redo", "undo", "zoom-in", "zoom-out", "fullscreen", "fullscreen-exit", "drag",
	"form", "highlight", "bold", "italic", "underline", "align-left", "align-center",
	"align-right", "play-circle", "pause-circle", "sound", "wifi", "cloud", "cloud-download",
	"cloud-upload", "thunderbolt", "smile", "shopping-cart", "car", "phone", "bell", "book",
	"tag-o", "audit", "global", "apartment", "team", "vertical-align-top", "customer-service",
	"comment", "sync",
}

// TestIconAssetCoverage 官方 @ant-design/icons-svg 4.6.0 全量资产覆盖：
// 498 基名 / 848 定义（Outlined 447 + Filled 251 + TwoTone 150）；每个定义至少一条
// 非空解析路径；旧 99 名别名全部可解析；代表主题可用性与官方一致。
func TestIconAssetCoverage(t *testing.T) {
	names := IconNames()
	if len(names) != 498 {
		t.Fatalf("IconNames = %d，期望 498", len(names))
	}
	for i := 1; i < len(names); i++ {
		if names[i] < names[i-1] {
			t.Fatalf("IconNames 未排序 at %d: %q > %q", i, names[i-1], names[i])
		}
	}
	for _, want := range []string{"account-book", "github", "harmony-o-s", "java-script", "java",
		"python", "twitter", "logout", "shopping-cart", "open-a-i", "claude", "gemini",
		"database", "zoom-in", "bold", "play-circle", "global", "team", "sync"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("官方基名 %q 不在 IconNames", want)
		}
	}
	// 旧 99 名（含历史别名）必须全部仍可解析。
	for _, n := range legacyIconNames {
		if _, _, ok := lookupIconAsset(n, IconOutlined); !ok {
			t.Fatalf("旧图标名 %q 默认主题解析失败", n)
		}
	}

	outlined, filled, twotone, defs := 0, 0, 0, 0
	for base, themes := range iconParsedAssets {
		for th, asset := range themes {
			defs++
			switch th {
			case IconOutlined:
				outlined++
			case IconFilled:
				filled++
			case IconTwoTone:
				twotone++
			default:
				t.Fatalf("未知主题 %d (%s)", th, base)
			}
			if len(asset.paths) == 0 {
				t.Fatalf("资产 %s/%s 无路径", base, th)
			}
			nonEmpty := false
			for _, p := range asset.paths {
				if p.path != nil && !p.path.IsEmpty() {
					nonEmpty = true
				}
			}
			if !nonEmpty {
				t.Fatalf("资产 %s/%s 解析后路径全空", base, th)
			}
			if asset.viewBox.W() <= 0 || asset.viewBox.H() <= 0 {
				t.Fatalf("资产 %s/%s viewBox 非法: %+v", base, th, asset.viewBox)
			}
		}
	}
	if defs != 848 || outlined != 447 || filled != 251 || twotone != 150 {
		t.Fatalf("资产统计 defs=%d outlined=%d filled=%d twotone=%d，期望 848/447/251/150",
			defs, outlined, filled, twotone)
	}

	// IconCatalog 与官方组件全集等价：按 Outlined→Filled→TwoTone、同主题按名排序。
	catalog := IconCatalog()
	if len(catalog) != 848 {
		t.Fatalf("IconCatalog = %d，期望 848", len(catalog))
	}
	lastTheme := IconOutlined
	lastName := ""
	seen := map[IconRef]bool{}
	for i, ref := range catalog {
		if i > 0 {
			if ref.Theme < lastTheme || (ref.Theme == lastTheme && ref.Name <= lastName) {
				t.Fatalf("IconCatalog 排序异常 at %d: %+v after %s/%v", i, ref, lastName, lastTheme)
			}
		}
		if seen[ref] {
			t.Fatalf("IconCatalog 重复 %+v", ref)
		}
		seen[ref] = true
		if _, _, ok := lookupIconAsset(ref.Name, ref.Theme); !ok {
			t.Fatalf("IconCatalog %+v 无法解析", ref)
		}
		lastTheme, lastName = ref.Theme, ref.Name
	}

	// 官方主题可用性代表：Star 三主题齐全，Plus 仅 outlined，Info 仅 outlined，
	// AlipaySquare 仅 filled。
	for _, th := range []IconTheme{IconOutlined, IconFilled, IconTwoTone} {
		if _, _, ok := lookupIconAsset("star", th); !ok {
			t.Fatalf("star 主题 %s 应可用", th)
		}
	}
	if _, _, ok := lookupIconAsset("plus", IconFilled); ok {
		t.Fatal("plus 无官方 Filled 主题（PlusFilled 不存在）")
	}
	if _, _, ok := lookupIconAsset("plus", IconTwoTone); ok {
		t.Fatal("plus 无官方 TwoTone 主题")
	}
	if _, _, ok := lookupIconAsset("info-body", IconFilled); ok {
		t.Fatal("info-body→info 仅 outlined")
	}
	if _, _, ok := lookupIconAsset("alipay-square", IconOutlined); ok {
		t.Fatal("alipay-square 无 outlined（仅 filled）")
	}
	if _, _, ok := lookupIconAsset("alipay-square", IconFilled); !ok {
		t.Fatal("alipay-square filled 应可用")
	}

	// TwoTone 路径角色：star 两条路径分别为 secondary + primary（官方文件顺序）。
	star, _, ok := lookupIconAsset("star", IconTwoTone)
	if !ok || len(star.paths) != 2 {
		t.Fatalf("star twotone 路径 = %d，期望 2", len(star.paths))
	}
	if star.paths[0].fill != iconFillSecondary || star.paths[1].fill != iconFillPrimary {
		t.Fatalf("star twotone fill 角色 = %v/%v，期望 secondary/primary", star.paths[0].fill, star.paths[1].fill)
	}
	smile, _, ok := lookupIconAsset("smile", IconTwoTone)
	if !ok || len(smile.paths) != 3 {
		t.Fatalf("smile twotone 路径 = %d，期望 3", len(smile.paths))
	}

	// 官方特殊属性：DotNetOutlined g fill-opacity=.88；XFilled 路径级 fill-rule=evenodd。
	dotnet, _, ok := lookupIconAsset("dot-net", IconOutlined)
	if !ok || len(dotnet.paths) == 0 || dotnet.paths[0].opacity < 0.879 || dotnet.paths[0].opacity > 0.881 {
		t.Fatalf("dot-net opacity = %+v，期望单路径 opacity≈0.88", dotnet.paths)
	}
	xf, _, ok := lookupIconAsset("x", IconFilled)
	if !ok || len(xf.paths) == 0 || !xf.paths[0].evenOdd {
		t.Fatalf("x filled path evenOdd = %+v，期望 true", xf.paths)
	}
}

// TestIconAssetBoundsWithinViewBox 解析后每条路径必须落在官方 viewBox 内
// （防止 arc/相对命令解析错误产生越界巨块——如 user 图标铺满头像底色）。
func TestIconAssetBoundsWithinViewBox(t *testing.T) {
	for base, themes := range iconParsedAssets {
		for th, asset := range themes {
			vb := asset.viewBox
			for i, sp := range asset.paths {
				if sp.path == nil || sp.path.IsEmpty() {
					continue
				}
				b := sp.path.TightBounds(0.5)
				// 官方少数路径自身略越出 viewBox（如 KeyOutlined minX≈43<64、
				// SettingOutlined y 61.5..962.15）——留 48 单位容差，只拦截解析爆炸/巨块。
				const pad = 48.0
				if b.Min.X < vb.Min.X-pad || b.Min.Y < vb.Min.Y-pad ||
					b.Max.X > vb.Max.X+pad || b.Max.Y > vb.Max.Y+pad {
					t.Fatalf("资产 %s/%s path[%d] bounds=%+v 越出 viewBox=%+v", base, th, i, b, vb)
				}
				if b.W() <= 0 || b.H() <= 0 {
					t.Fatalf("资产 %s/%s path[%d] 退化 bounds=%+v", base, th, i, b)
				}
			}
		}
	}
}

// TestIconSVGPathParser 校验 SVG path 解析（含紧凑 arc flag 与官方资产几何）。
func TestIconSVGPathParser(t *testing.T) {
	// 紧凑 arc flag：`a32.05 32.05 0 00.6 45.3`（large=0 sweep=0 x=0.6 y=45.3）
	// 与带分隔符写法逐值等价。
	p := parseSVGPath("M0 0a32.05 32.05 0 00.6 45.3l1 1Z")
	if p.IsEmpty() {
		t.Fatal("紧凑 arc flag 路径解析为空")
	}
	spaced := parseSVGPath("M0 0 a32.05 32.05 0 0 0 0.6 45.3 l1 1 Z")
	b, sb := p.TightBounds(0.5), spaced.TightBounds(0.5)
	if b != sb {
		t.Fatalf("紧凑 arc bounds = %+v，带分隔符 = %+v，应一致", b, sb)
	}
	if b.Min.X > -8 || b.Min.X < -10 || b.Max.X < 1 || b.Max.X > 2 || b.Max.Y < 46 || b.Max.Y > 47 {
		t.Fatalf("紧凑 arc bounds = %+v 偏离几何预期", b)
	}

	// 官方 CheckCircleTwoTone 第一条路径是 64..960 的整圆（两个 448 弧）。
	def := iconAssetData["check-circle"][IconTwoTone]
	cp := parseSVGPath(def.paths[0].d)
	cb := cp.Bounds()
	if cb.Min.X < 62 || cb.Min.X > 66 || cb.Max.X < 958 || cb.Max.X > 962 ||
		cb.Min.Y < 62 || cb.Min.Y > 66 || cb.Max.Y < 958 || cb.Max.Y > 962 {
		t.Fatalf("check-circle twotone 外圆 bounds = %+v，期望 ≈[64,960]", cb)
	}

	// Q/T/S/H/V/L 命令覆盖。
	q := parseSVGPath("M0 0Q10 10 20 0T40 0H50V10L60 20C65 25 70 25 75 20S85 15 90 20Z")
	if q.IsEmpty() || q.VerbCount() < 6 {
		t.Fatalf("多命令路径解析异常 verbs=%d", q.VerbCount())
	}

	// 空/非法输入安全返回空路径。
	if !parseSVGPath("").IsEmpty() {
		t.Fatal("空 d 应返回空路径")
	}
}

// TestIconThemeResolution 旧别名 / 主题钳制语义。
func TestIconThemeResolution(t *testing.T) {
	cases := []struct {
		name   string
		theme  IconTheme
		base   string
		expect IconTheme
	}{
		{"alert-fill", IconOutlined, "alert", IconFilled},
		{"alert-fill", IconFilled, "alert", IconFilled},
		{"alert-fill", IconTwoTone, "alert", IconTwoTone},
		{"close-square-fill", IconOutlined, "close-square", IconFilled},
		{"alert", IconFilled, "alert", IconFilled},
		{"clock", IconOutlined, "clock-circle", IconOutlined},
		{"warning-circle", IconOutlined, "exclamation-circle", IconOutlined},
		{"image", IconOutlined, "picture", IconOutlined},
		{"tag-o", IconOutlined, "tag", IconOutlined},
		{"info-body", IconOutlined, "info", IconOutlined},
		{"star", IconTheme(9), "star", IconOutlined},
	}
	for _, c := range cases {
		base, th := normalizeIconName(c.name, c.theme)
		if base != c.base || th != c.expect {
			t.Errorf("normalize(%q,%d) = (%q,%s)，期望 (%q,%s)", c.name, c.theme, base, th, c.base, c.expect)
		}
	}
	if IconOutlined.String() != "outlined" || IconFilled.String() != "filled" || IconTwoTone.String() != "twotone" {
		t.Fatal("IconTheme.String 不符")
	}
	if _, _, ok := lookupIconAsset("alert-fill", IconOutlined); !ok {
		t.Fatal("alert-fill 旧名应解析为 alert Filled")
	}
}

// TestIconDefaultsAndHitLabel 1em 默认尺寸（主题基础字号 14）、命中标签、未知占位节点。
func TestIconDefaultsAndHitLabel(t *testing.T) {
	th := theme.Default()
	ctx := &ui.BuildContext{Theme: th}
	n := (&Icon{Name: "home"}).Build(ctx)
	if n == nil {
		t.Fatal("Icon.Build 返回 nil")
	}
	if got := n.IntrinsicSize().W; got != th.Font.SizeBase || got != 14 {
		t.Fatalf("默认尺寸 = %v，期望 1em = Font.SizeBase 14", got)
	}
	if got := n.IntrinsicSize().H; got != th.Font.SizeBase {
		t.Fatalf("默认高 = %v，期望 14", got)
	}
	if n.HitSpec().Label != "icon" {
		t.Fatalf("默认命中标签 = %q，期望 icon", n.HitSpec().Label)
	}
	n2 := (&Icon{Name: "home", Size: 22, HitLabel: "home-icon"}).Build(ctx)
	if n2.IntrinsicSize().W != 22 || n2.HitSpec().Label != "home-icon" {
		t.Fatalf("显式尺寸/标签 = %v/%q，期望 22/home-icon", n2.IntrinsicSize().W, n2.HitSpec().Label)
	}
	if n3 := (&Icon{Name: "not-exists"}).Build(ctx); n3 == nil || n3.IntrinsicSize().W != 14 {
		t.Fatal("未知图标应返回占位节点且尺寸默认 14")
	}
	// 自定义 Shape：默认 viewBox 0 0 1024 1024；Custom 覆盖未知 Name。
	shape := &IconShape{Paths: []IconPath{{D: "M0 0H1024V1024H0Z"}}}
	parsed := parseIconShape(shape)
	if parsed.viewBox.W() != 1024 || parsed.viewBox.H() != 1024 {
		t.Fatalf("自定义默认 viewBox = %+v，期望 1024²", parsed.viewBox)
	}
	n4 := (&Icon{Name: "not-exists", Custom: shape, Size: 20}).Build(ctx)
	if n4 == nil || n4.IntrinsicSize().W != 20 {
		t.Fatal("Custom 应覆盖 Name 并正常 Build")
	}
}

// TestIconSpinSemantics 官方 loadingCircle 1s 线性；loading 自动旋转；Iconfont 不自动；
// 自定义 component 不自动；显式 Spin 注册 Ticker。
func TestIconSpinSemantics(t *testing.T) {
	if iconSpinPeriod != time.Second {
		t.Fatalf("iconSpinPeriod = %v，期望官方 1s", iconSpinPeriod)
	}
	th := theme.Default()
	count := 0
	ctx := &ui.BuildContext{Theme: th, Ticker: func(owner any, fn func(time.Duration)) {
		if fn != nil {
			count++
		}
	}}
	// loading 无 Spin 也自动旋转（icon.name==='loading'）
	(&Icon{Name: "loading"}).Build(ctx)
	if count != 1 {
		t.Fatalf("loading 自动旋转注册 Ticker 次数 = %d，期望 1", count)
	}
	count = 0
	(&Icon{Name: "star"}).Build(ctx)
	if count != 0 {
		t.Fatalf("star 静态图标不应注册 Ticker，got %d", count)
	}
	(&Icon{Name: "star", Spin: true}).Build(ctx)
	if count != 1 {
		t.Fatalf("Spin=true 注册 Ticker 次数 = %d，期望 1", count)
	}
	count = 0
	(&Icon{Name: "loading", Custom: &IconShape{Paths: []IconPath{{D: "M0 0H10V10Z"}}}}).Build(ctx)
	if count != 0 {
		t.Fatalf("自定义 component 不应按 name=loading 自动旋转，got %d", count)
	}
	sym := IconShape{Paths: []IconPath{{D: "M0 0H10V10Z"}}}
	count = 0
	(&Iconfont{Type: "icon-loading", Sources: []IconfontSource{{Symbols: map[string]IconShape{"icon-loading": sym}}}}).Build(ctx)
	if count != 0 {
		t.Fatalf("iconfont 不应自动旋转（官方仅 icon.name==='loading'），got %d", count)
	}
	(&Iconfont{Type: "icon-loading", Spin: true, Sources: []IconfontSource{{Symbols: map[string]IconShape{"icon-loading": sym}}}}).Build(ctx)
	if count != 1 {
		t.Fatalf("iconfont Spin=true 注册 Ticker 次数 = %d，期望 1", count)
	}
}

// TestIconTwoToneGlobalAndPerIcon 双色全局 get/set 与 per-icon 覆盖语义。
func TestIconTwoToneGlobalAndPerIcon(t *testing.T) {
	orig := GetTwoToneColor()
	defer func() { SetTwoToneColor(orig...) }()

	// 默认：blue.primary #1677ff，单色返回，自动次色 #e6f4ff。
	if len(orig) != 1 || orig[0] != geom.Hex(0x1677ff) {
		t.Fatalf("默认 GetTwoToneColor = %v，期望 [#1677ff]", orig)
	}
	if got := twoToneAutoSecondary(geom.Hex(0x1677ff)); got != geom.Hex(0xe6f4ff) {
		t.Fatalf("generate(#1677ff)[0] = %#v，期望 #e6f4ff", got)
	}
	if got := twoToneAutoSecondary(geom.Hex(0xeb2f96)); got != geom.Hex(0xfff0f6) {
		t.Fatalf("generate(#eb2f96)[0] = %#v，期望 #fff0f6", got)
	}
	if got := twoToneAutoSecondary(geom.Hex(0x52c41a)); got != geom.Hex(0xf6ffed) {
		t.Fatalf("generate(#52c41a)[0] = %#v，期望 #f6ffed", got)
	}
	if got := twoToneAutoSecondary(geom.Hex(0x333333)); got != geom.Hex(0x737373) {
		t.Fatalf("generate(#333333)[0] = %#v，期望 #737373", got)
	}

	// 单色 set：Get 仍返回单色；解析给出自动次色。
	SetTwoToneColor(geom.Hex(0xeb2f96))
	if got := GetTwoToneColor(); len(got) != 1 || got[0] != geom.Hex(0xeb2f96) {
		t.Fatalf("Set 单色后 Get = %v，期望 [#eb2f96]", got)
	}
	if p, s := resolveTwoToneColors(nil); p != geom.Hex(0xeb2f96) || s != geom.Hex(0xfff0f6) {
		t.Fatalf("全局解析 = (%#v,%#v)，期望 (#eb2f96,#fff0f6)", p, s)
	}

	// 双色 set：Get 返回 [primary, secondary]。
	SetTwoToneColor(geom.Hex(0xeb2f96), geom.Hex(0x123456))
	if got := GetTwoToneColor(); len(got) != 2 || got[0] != geom.Hex(0xeb2f96) || got[1] != geom.Hex(0x123456) {
		t.Fatalf("Set 双色后 Get = %v，期望 [#eb2f96,#123456]", got)
	}
	if p, s := resolveTwoToneColors(nil); p != geom.Hex(0xeb2f96) || s != geom.Hex(0x123456) {
		t.Fatalf("全局双色解析 = (%#v,%#v)", p, s)
	}

	// per-icon 覆盖：1 色自动次色；2 色精确；均不读全局。
	if p, s := resolveTwoToneColors([]geom.Color{geom.Hex(0x52c41a)}); p != geom.Hex(0x52c41a) || s != geom.Hex(0xf6ffed) {
		t.Fatalf("per-icon 1 色解析 = (%#v,%#v)，期望 (#52c41a,#f6ffed)", p, s)
	}
	if p, s := resolveTwoToneColors([]geom.Color{geom.Hex(0x112233), geom.Hex(0x445566)}); p != geom.Hex(0x112233) || s != geom.Hex(0x445566) {
		t.Fatalf("per-icon 2 色解析 = (%#v,%#v)", p, s)
	}
	// 空/零主色回退全局。
	if p, s := resolveTwoToneColors([]geom.Color{{}}); p != geom.Hex(0xeb2f96) || s != geom.Hex(0x123456) {
		t.Fatalf("零主色回退全局 = (%#v,%#v)", p, s)
	}
}

// TestIconfontResolution iconfont：后者覆盖前者；Shape（children）优先于 type；缺省 nil。
func TestIconfontResolution(t *testing.T) {
	s1 := IconShape{Paths: []IconPath{{D: "M0 0H10V10Z", Fill: geom.Hex(0x111111)}}}
	s2 := IconShape{Paths: []IconPath{{D: "M0 0H20V20Z", Fill: geom.Hex(0x222222)}}}
	override := IconShape{Paths: []IconPath{{D: "M0 0H30V30Z", Fill: geom.Hex(0x333333)}}}
	sources := []IconfontSource{
		{ScriptURL: "a.js", Symbols: map[string]IconShape{"icon-shop": s1, "icon-js": s1}},
		{ScriptURL: "b.js", Symbols: map[string]IconShape{"icon-shop": override, "icon-py": s2}},
	}
	ifc := &Iconfont{Type: "icon-shop", Sources: sources}
	got := ifc.resolveShape()
	if got == nil || got.Paths[0].Fill != geom.Hex(0x333333) {
		t.Fatalf("后者覆盖语义失败：%+v", got)
	}
	ifc.Type = "icon-js"
	if got := ifc.resolveShape(); got == nil || got.Paths[0].Fill != geom.Hex(0x111111) {
		t.Fatalf("单源命中失败：%+v", got)
	}
	ifc.Type = "icon-missing"
	if got := ifc.resolveShape(); got != nil {
		t.Fatalf("缺失符号应返回 nil，got %+v", got)
	}
	ifc.Type = "icon-shop"
	ifc.Shape = &s2
	if got := ifc.resolveShape(); got == nil || got.Paths[0].Fill != geom.Hex(0x222222) {
		t.Fatalf("Shape(children) 应优先于 type：%+v", got)
	}
	ifc.Type = ""
	ifc.Shape = nil
	if got := ifc.resolveShape(); got != nil {
		t.Fatalf("无 type 无 children 应返回 nil，got %+v", got)
	}
}
