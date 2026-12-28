package widgets

import (
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
	"github.com/energye/lcl/wg/ui"
)

// ── Icon ───────────────────────────────────────────────────────────
//
// antd 6.7.5 / @ant-design/icons 6.x 语义对齐：
//   - 全量官方图标集：498 基名 / 848 定义（Outlined 447 / Filled 251 /
//     TwoTone 150），路径数据烘焙自官方 @ant-design/icons-svg 4.6.0；
//     见 icon_assets.go 与 alignment-cards/icon.md；
//   - 三主题 Outlined（零值默认）/ Filled / TwoTone；
//   - 图标以 1em×1em 视口绘制、fill 取 currentColor（Color 零值=主题 Text）；
//   - rotate 角度（deg 顺时针，绕盒中心）与 spin（loadingCircle 1s linear）；
//     Name=="loading" 等价官方 icon.name==='loading' 自动旋转；
//   - TwoTone：twoToneColor 主色/次色 + 全局 Set/GetTwoToneColor；
//   - 自定义 component 等价 = Custom *IconShape（SVG path/viewBox/fill）；
//   - createFromIconfontCN 等价 = Iconfont（Sources 后者覆盖重名符号）。

// IconTheme 是 antd 三主题（组件名后缀 Outlined/Filled/TwoTone）。
type IconTheme uint8

const (
	// IconOutlined 线框风格（默认，对应 *Outlined）。
	IconOutlined IconTheme = iota
	// IconFilled 实底风格（对应 *Filled）。
	IconFilled
	// IconTwoTone 双色风格（对应 *TwoTone）。
	IconTwoTone
)

// String 返回主题名（antd 后缀小写）。
func (t IconTheme) String() string {
	switch t {
	case IconFilled:
		return "filled"
	case IconTwoTone:
		return "twotone"
	default:
		return "outlined"
	}
}

// IconPath 是自定义 SVG 图标的一条填充路径（等价 antd 自定义 SVG 组件里的 <path>）。
type IconPath struct {
	D    string     // SVG path 数据（viewBox 坐标，支持 M/L/H/V/C/S/Q/T/A/Z）
	Fill geom.Color // 零值 = currentColor；非零 = 固定填充色（多色图标）
}

// IconShape 是自定义 SVG 图标几何（等价 antd Icon component 接收的自定义 SVG 组件）。
type IconShape struct {
	ViewBox geom.Rect // 零值 = 0 0 1024 1024
	Paths   []IconPath
	EvenOdd bool // fill-rule: evenodd（默认 NonZero）
}

// IconRef 是官方图标组件等价（基名 + 主题，如 StarFilled=(star, IconFilled)）。
type IconRef struct {
	Name  string
	Theme IconTheme
}

// Icon 是图标组件。
type Icon struct {
	Name         string      // 图标基名（官方 498 个 kebab 基名；见 IconNames/IconCatalog）
	Theme        IconTheme   // antd 主题：Outlined（零值）/Filled/TwoTone
	Size         float32     // <=0 取主题 Font.SizeBase（1em 语义）
	Color        geom.Color  // 当前色（currentColor）；零值取主题 Text
	Rotate       float32     // 旋转角度（deg，CSS 顺时针）
	Spin         bool        // 旋转动画（loadingCircle 1s linear；loading 名自动）
	TwoToneColor []geom.Color // TwoTone 主/次色：空=全局；[p]=主色+generate 次色；[p,s]
	Custom       *IconShape  // antd 自定义 Icon component 等价；非空覆盖 Name/Theme
	HitLabel     string      // 命中标签（空 = "icon"；wg 扩展）
}

// NewIcon 创建图标。
func NewIcon(name string) *Icon { return &Icon{Name: name} }

// IconfontSource 是 createFromIconfontCN scriptUrl 的 wg 等价：wg 不做 DOM/网络
// 脚本加载，由宿主注入与该资源标识对应的符号集合（Symbols: type → 矢量形状）。
type IconfontSource struct {
	ScriptURL string
	Symbols   map[string]IconShape
}

// Iconfont 是 createFromIconfontCN 的 wg 等价组件：
//   - Type 对应 <IconFont type="icon-x"/>，按 Sources 顺序解析（后者覆盖重名符号）；
//   - Shape 非空等价 children 优先于 type；
//   - Size/Color/Rotate/Spin/TwoToneColor 等价 extraCommonProps 公共属性
//     （per-icon 实例字段覆盖公共默认）。
type Iconfont struct {
	Type         string
	Sources      []IconfontSource
	Shape        *IconShape
	Size         float32
	Color        geom.Color
	Rotate       float32
	Spin         bool
	TwoToneColor []geom.Color
	HitLabel     string
}

type iconParsedPath struct {
	path    *render.Path
	fill    iconFillRole
	fixed   geom.Color
	evenOdd bool
	opacity float32 // 0=opaque；仅官方 g fill-opacity（DotNetOutlined .88）
}

type iconParsedShape struct {
	viewBox geom.Rect
	evenOdd bool
	paths   []iconParsedPath
}

// iconParsedAssets 是 iconAssetData 的解析缓存（init 时一次性解析 848 个定义）。
var iconParsedAssets = func() map[string]map[IconTheme]iconParsedShape {
	out := make(map[string]map[IconTheme]iconParsedShape, len(iconAssetData))
	for base, themes := range iconAssetData {
		m := make(map[IconTheme]iconParsedShape, len(themes))
		for th, raw := range themes {
			vb := geom.RectXYWH(raw.viewBox[0], raw.viewBox[1], raw.viewBox[2], raw.viewBox[3])
			ps := make([]iconParsedPath, 0, len(raw.paths))
			for _, rp := range raw.paths {
				ps = append(ps, iconParsedPath{
					path: parseSVGPath(rp.d), fill: rp.fill,
					evenOdd: rp.evenOdd, opacity: rp.opacity,
				})
			}
			m[th] = iconParsedShape{viewBox: vb, evenOdd: raw.evenOdd, paths: ps}
		}
		out[base] = m
	}
	return out
}()

// normalizeIconName 把旧别名（alert-fill / close-square-fill）映射到官方基名+主题，
// 并钳制非法主题值。
func normalizeIconName(name string, th IconTheme) (string, IconTheme) {
	switch name {
	case "alert-fill":
		if th == IconOutlined {
			th = IconFilled
		}
		name = "alert"
	case "close-square-fill":
		if th == IconOutlined {
			th = IconFilled
		}
		name = "close-square"
	case "clock":
		name = "clock-circle" // 官方基名 clock-circle（wg 历史名 clock）
	case "warning-circle":
		name = "exclamation-circle" // 官方警告圆 !（wg 历史名 warning-circle）
	case "image":
		name = "picture" // 官方图片图标基名 picture（wg 历史名 image）
	case "tag-o":
		name = "tag" // 官方标签基名 tag（wg 历史名 tag-o）
	case "info-body":
		name = "info" // 官方 info 纯字形（wg Modal 预设组合用）
	}
	if th > IconTwoTone {
		th = IconOutlined
	}
	return name, th
}

func lookupIconAsset(name string, th IconTheme) (iconParsedShape, string, bool) {
	base, theme := normalizeIconName(name, th)
	themes, ok := iconParsedAssets[base]
	if !ok {
		return iconParsedShape{}, base, false
	}
	asset, ok := themes[theme]
	if !ok {
		return iconParsedShape{}, base, false
	}
	// 至少一条非空路径才算命中（损坏资产按未知处理，橙块暴露）。
	nonEmpty := false
	for _, p := range asset.paths {
		if p.path != nil && !p.path.IsEmpty() {
			nonEmpty = true
			break
		}
	}
	if !nonEmpty {
		return iconParsedShape{}, base, false
	}
	return asset, base, true
}

func parseIconShape(shape *IconShape) iconParsedShape {
	if shape == nil {
		return iconParsedShape{}
	}
	vb := shape.ViewBox
	if vb.Max.X <= vb.Min.X || vb.Max.Y <= vb.Min.Y {
		vb = geom.RectXYWH(0, 0, 1024, 1024)
	}
	ps := make([]iconParsedPath, 0, len(shape.Paths))
	for _, ip := range shape.Paths {
		ps = append(ps, iconParsedPath{path: parseSVGPath(ip.D), fill: iconFillCurrent, fixed: ip.Fill})
	}
	return iconParsedShape{viewBox: vb, evenOdd: shape.EvenOdd, paths: ps}
}

// iconBaseMatrix 按 SVG viewBox 默认 preserveAspectRatio=xMidYMid meet 映射到 w×h 盒。
func iconBaseMatrix(vb geom.Rect, w, h float32) geom.Matrix {
	if vb.Max.X <= vb.Min.X || vb.Max.Y <= vb.Min.Y {
		vb = geom.RectXYWH(0, 0, 1024, 1024)
	}
	vw, vh := vb.W(), vb.H()
	k := w / vw
	if kh := h / vh; kh < k {
		k = kh
	}
	tx := (w-vw*k)/2 - vb.Min.X*k
	ty := (h-vh*k)/2 - vb.Min.Y*k
	return geom.Translate(tx, ty).Concat(geom.Scale(k, k))
}

// ── TwoTone 全局色（@ant-design/icons getTwoToneColor/setTwoToneColor）──

type twoToneState struct {
	mu             sync.RWMutex
	primary        geom.Color
	secondary      geom.Color
	calculated     bool
}

var twoTonePalette = newTwoToneState()

// defaultTwoTonePrimary 是 @ant-design/colors blue.primary（DEFAULT_TWOTONE_COLOR）。
func defaultTwoTonePrimary() geom.Color { return geom.RGBA(0x16, 0x77, 0xFF) }

// twoToneAutoSecondary 对齐 getSecondaryColor(primary)=generate(primary)[0]。
func twoToneAutoSecondary(primary geom.Color) geom.Color {
	return theme.GeneratePalette(primary, false)[0]
}

func newTwoToneState() *twoToneState {
	p := defaultTwoTonePrimary()
	return &twoToneState{primary: p, secondary: twoToneAutoSecondary(p)}
}

// SetTwoToneColor 等价 setTwoToneColor(colorString | [primary, secondary])：
// 1 个色 = 主色（次色自动 generate，Get 返回单色）；2 个色 = 显式主/次色（Get 返回双色）。
func SetTwoToneColor(colors ...geom.Color) {
	if len(colors) == 0 {
		return
	}
	primary := colors[0]
	secondary := geom.Color{}
	explicit := false
	if len(colors) >= 2 && colors[1] != (geom.Color{}) {
		secondary = colors[1]
		explicit = true
	} else {
		secondary = twoToneAutoSecondary(primary)
	}
	twoTonePalette.mu.Lock()
	twoTonePalette.primary = primary
	twoTonePalette.secondary = secondary
	twoTonePalette.calculated = explicit
	twoTonePalette.mu.Unlock()
}

// GetTwoToneColor 等价 getTwoToneColor()：未显式次色返回 [primary]（对应 string），
// 显式次色返回 [primary, secondary]（对应 [string, string]）。
func GetTwoToneColor() []geom.Color {
	twoTonePalette.mu.RLock()
	defer twoTonePalette.mu.RUnlock()
	if twoTonePalette.calculated {
		return []geom.Color{twoTonePalette.primary, twoTonePalette.secondary}
	}
	return []geom.Color{twoTonePalette.primary}
}

// resolveTwoToneColors 解析 per-icon twoToneColor / 全局 palette。
// 官方语义：per-icon primary 为真时覆盖全局（secondary 缺省自动生成），否则用全局。
func resolveTwoToneColors(perIcon []geom.Color) (geom.Color, geom.Color) {
	if len(perIcon) >= 1 && perIcon[0] != (geom.Color{}) {
		primary := perIcon[0]
		secondary := geom.Color{}
		if len(perIcon) >= 2 && perIcon[1] != (geom.Color{}) {
			secondary = perIcon[1]
		} else {
			secondary = twoToneAutoSecondary(primary)
		}
		return primary, secondary
	}
	twoTonePalette.mu.RLock()
	defer twoTonePalette.mu.RUnlock()
	return twoTonePalette.primary, twoTonePalette.secondary
}

// ── 绘制 ────────────────────────────────────────────────────────────

// iconBase 是墙钟起点（Spin 用绝对时间，与动画窗同约定）。
var iconBase = time.Now()

// spinFrozen 按 WG_FREEZE_SPIN=1 把旋转相位钉为常量：A/B 布局等价 oracle
// 需要逐字节可比时使用（自旋动画依赖墙钟，跨进程抓帧不可复现）；正常
// 运行不设置。
var spinFrozen = os.Getenv("WG_FREEZE_SPIN") == "1"

const iconSpinPeriod = 1000 * time.Millisecond // 官方 loadingCircle 1s infinite linear

func buildIconNode(ctx *ui.BuildContext, shape iconParsedShape, found bool, size float32, color geom.Color,
	rotate float32, spin bool, twoTone []geom.Color, hitLabel string) *scene.Node {
	th := ctx.ThemeOr()
	if size <= 0 {
		size = th.Font.SizeBase // 1em：主题基础字号 14
	}
	if color == (geom.Color{}) {
		color = th.Color.Text // fill: currentColor 继承主题文字色
	}
	if hitLabel == "" {
		hitLabel = "icon"
	}
	primary, secondary := resolveTwoToneColors(twoTone)
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		if !found {
			// 未知图标/未知主题/未解析符号：画橙色占位块，问题在视觉上直接暴露。
			cv.FillRect(geom.RectXYWH(0, 0, sz.W, sz.H), render.Fill(geom.RGBA(250, 173, 20)))
			return
		}
		base := iconBaseMatrix(shape.viewBox, sz.W, sz.H)
		deg := rotate
		if spin {
			// 相位在**录制时**按墙钟计算——纯 Build 时固定相位在静止窗缓存下会
			// 永远静止（--audit 实测“加载图标不旋转”）。
			phase := float32(time.Since(iconBase)%iconSpinPeriod) / float32(iconSpinPeriod)
			if spinFrozen {
				phase = 0
			}
			deg += phase * 360
		}
		m := base
		if deg != 0 {
			rad := deg * (math.Pi / 180)
			cx, cy := sz.W/2, sz.H/2
			m = geom.Translate(cx, cy).Concat(geom.Rotate(rad)).Concat(geom.Translate(-cx, -cy)).Concat(base)
		}
		for _, sp := range shape.paths {
			if sp.path == nil || sp.path.IsEmpty() {
				continue
			}
			fill := color
			switch sp.fill {
			case iconFillPrimary:
				fill = primary
			case iconFillSecondary:
				fill = secondary
			default:
				if sp.fixed != (geom.Color{}) {
					fill = sp.fixed
				}
			}
			if sp.opacity > 0 && sp.opacity < 1 {
				fill = fill.WithAlpha(uint8(float32(fill.A)*sp.opacity + 0.5))
			}
			paint := render.Fill(fill)
			if shape.evenOdd || sp.evenOdd {
				paint = paint.WithFillRule(render.EvenOdd)
			}
			cv.FillPath(sp.path.Transform(m), paint)
		}
	}).SetSize2(size, size)
	n.SetHit(scene.HitSpec{Label: hitLabel})
	// 旋转动画自持（单一职责）：任何宿主（Button loading/Switch/独立示例）
	// 拿到的旋转 Icon 都会自转——Ticker 逐帧只标本节点脏（伤害区=图标
	// 矩形、保层缓存；被裁剪出视口时零标脏零呈现）。
	if spin {
		nodeTicker(ctx, n, []*scene.Node{n})
	}
	return n
}

// iconGlyphNode 绘制颜色经指针动态读取的内置图标（Drawer 关闭钮 / Dropdown 菜单项
// 等 hover 改色不重建节点的旧通道）：等价 Icon{Name, Theme}，无 Ticker/旋转。
func iconGlyphNode(name string, th IconTheme, size float32, color *geom.Color, hitLabel string) *scene.Node {
	asset, _, ok := lookupIconAsset(name, th)
	n := scene.CustomPaintNode(func(cv render.Canvas, sz geom.Size) {
		c := *color
		if !ok {
			cv.FillRect(geom.RectXYWH(0, 0, sz.W, sz.H), render.Fill(geom.RGBA(250, 173, 20)))
			return
		}
		m := iconBaseMatrix(asset.viewBox, sz.W, sz.H)
		for _, sp := range asset.paths {
			if sp.path == nil || sp.path.IsEmpty() {
				continue
			}
			fill := c
			if sp.opacity > 0 && sp.opacity < 1 {
				fill = fill.WithAlpha(uint8(float32(fill.A)*sp.opacity + 0.5))
			}
			paint := render.Fill(fill)
			if asset.evenOdd || sp.evenOdd {
				paint = paint.WithFillRule(render.EvenOdd)
			}
			cv.FillPath(sp.path.Transform(m), paint)
		}
	}).SetSize2(size, size)
	if hitLabel == "" {
		hitLabel = "icon"
	}
	n.SetHit(scene.HitSpec{Label: hitLabel})
	return n
}

// Build 实现 ui.Widget。
func (ic *Icon) Build(ctx *ui.BuildContext) *scene.Node {
	if ic.Custom != nil {
		shape := parseIconShape(ic.Custom)
		return buildIconNode(ctx, shape, true, ic.Size, ic.Color, ic.Rotate, ic.Spin, ic.TwoToneColor, ic.HitLabel)
	}
	asset, base, ok := lookupIconAsset(ic.Name, ic.Theme)
	// 官方 AntdIcon：icon.name==='loading' 自动加 anticon-spin（LoadingOutlined 无 spin 也转）。
	spin := ic.Spin || base == "loading"
	return buildIconNode(ctx, asset, ok, ic.Size, ic.Color, ic.Rotate, spin, ic.TwoToneColor, ic.HitLabel)
}

// resolveShape 按官方语义解析 iconfont 符号：children（Shape）优先于 type；
// scriptUrl 数组后者覆盖前者重名符号（从后向前找首个命中）。
func (ifc *Iconfont) resolveShape() *IconShape {
	if ifc.Shape != nil {
		return ifc.Shape
	}
	if ifc.Type == "" {
		return nil
	}
	for i := len(ifc.Sources) - 1; i >= 0; i-- {
		if sym, ok := ifc.Sources[i].Symbols[ifc.Type]; ok {
			cp := sym
			return &cp
		}
	}
	return nil
}

// Build 实现 ui.Widget。
func (ifc *Iconfont) Build(ctx *ui.BuildContext) *scene.Node {
	shape := ifc.resolveShape()
	if shape == nil {
		return buildIconNode(ctx, iconParsedShape{}, false, ifc.Size, ifc.Color, ifc.Rotate, ifc.Spin, ifc.TwoToneColor, ifc.HitLabel)
	}
	parsed := parseIconShape(shape)
	return buildIconNode(ctx, parsed, true, ifc.Size, ifc.Color, ifc.Rotate, ifc.Spin, ifc.TwoToneColor, ifc.HitLabel)
}

// IconNames 返回全量官方图标基名（排序稳定；498 个 kebab 基名）。
// 旧 wg 别名（clock/warning-circle/image/tag-o/info-body/alert-fill/
// close-square-fill）仍可解析，但不列入清单。
func IconNames() []string {
	names := make([]string, 0, len(iconParsedAssets))
	for name := range iconParsedAssets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// IconCatalog 返回全量官方 (基名,主题) 定义（498 基名 / 848 定义），
// 按主题 Outlined→Filled→TwoTone、同主题按基名排序（等价官方组件全集，
// 如 StarOutlined/StarFilled/StarTwoTone）。
func IconCatalog() []IconRef {
	out := make([]IconRef, 0, 848)
	for _, th := range []IconTheme{IconOutlined, IconFilled, IconTwoTone} {
		names := make([]string, 0)
		for base, themes := range iconParsedAssets {
			if _, ok := themes[th]; ok {
				names = append(names, base)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			out = append(out, IconRef{Name: n, Theme: th})
		}
	}
	return out
}
