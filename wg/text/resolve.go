package text

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/fontscan"
	"github.com/energye/lcl/wg/third_party/go-text/typesetting/harfbuzz"
)

// PlatformInputs 是平台对文字子系统的全部输入（三个参数，均有默认值）。
//
// 这是 07-TEXT-ENGINE.md T4 的接口面：host 负责查 UI 字体族名、上报 DPI
// 与提供索引缓存目录；text 内部不出现任何 runtime.GOOS / 平台文件。
type PlatformInputs struct {
	// UIFamily 是系统 UI 字体族名（如 "Microsoft YaHei UI"）；空表示
	// 由解析器按回退链选择。
	UIFamily string
	// DPIScale 是设备像素 / DIP（96 DPI = 1.0）；<=0 视为 1.0。
	// 排版始终在 DIP，缩放只影响字形光栅的像素尺寸。
	DPIScale float32
	// FontCacheDir 是 fontscan 字体索引缓存目录；空表示使用
	// os.UserCacheDir()/wg-fonts，再失败则内存索引。
	FontCacheDir string
}

type faceID struct {
	family string
	weight Weight
	italic bool
}

type runeFaceKey struct {
	id faceID
	r  rune
}

// fontMetrics 是字形单元度量（DIP）。
type fontMetrics struct {
	ascent, descent, leading float32
}

type registeredFont struct {
	family string
	data   []byte
}

type fontResolver struct {
	fm *fontscan.FontMap
	// queryID 记录当前 FontMap.Query 对应的 faceID；SetQuery 会重建
	// 候选表，不能每解析一个 rune 都调用。
	queryID  faceID
	querySet bool
	// runes 缓存 rune → face（含 nil，避免重复解析无覆盖的字符）。
	runes map[runeFaceKey]*tsfont.Face
}

type engineState struct {
	mu      sync.Mutex
	in      PlatformInputs
	inited  bool
	res     *fontResolver
	regs    []registeredFont
	metrics map[faceKey]fontMetrics
	// regPaths 把注册字体的 fileID 映射到“落盘缓存”路径（平台字形后端
	// 需要真实文件创建字体面）；空串表示落盘失败，调用方回退不出字形。
	regPaths map[string]string
}

var engine = engineState{metrics: make(map[faceKey]fontMetrics, 32)}

// faceMu 串行化对 typesetting Face 的访问：上游明确 Face 非并发安全
// （字形扩展/度量缓存是普通切片），多窗帧线程共享同一 face 时必须排队。
// 锁序：engine.mu → faceMu；face 数据访问只取 faceMu。
var faceMu sync.Mutex

type silentLogger struct{}

func (silentLogger) Printf(string, ...interface{}) {}

var defaultFamilies = []string{
	"Microsoft YaHei UI",
	// 雅黑别名（英文 + 中文系统本地化族名）：Win7 中文系统的 UI 字体族名
	// 是本地化写法/无 UI 变体，只认 "Microsoft YaHei UI" 会在 Win7 上解析
	// 失败 → 拉丁落 Segoe UI、CJK 逐字回退到别的字体，一行文字混排两种
	// 字体。别名保证任一路径都命中雅黑本体（其自带拉丁字形）。
	"Microsoft YaHei",
	"微软雅黑",
	"Segoe UI",
	"Noto Sans CJK SC",
	"Noto Sans",
	"Noto Color Emoji",
	"DejaVu Sans",
	"Arial",
	"sans-serif",
}

// defaultUIFamily 是平台未下发 UI 字体时的默认族名。
const defaultUIFamily = "Microsoft YaHei UI"

func normalizePlatformInputs(p PlatformInputs) PlatformInputs {
	if !(p.DPIScale > 0) { // 同时排除 NaN
		p.DPIScale = 1
	}
	if p.UIFamily == "" {
		p.UIFamily = defaultUIFamily
	}
	if p.FontCacheDir == "" {
		if d, err := os.UserCacheDir(); err == nil && d != "" {
			p.FontCacheDir = filepath.Join(d, "wg-fonts")
		}
	}
	return p
}

func (st *engineState) ensureInputsLocked() PlatformInputs {
	if !st.inited {
		st.in = normalizePlatformInputs(PlatformInputs{})
		st.inited = true
	}
	return st.in
}

// SetPlatformInputs 下发平台输入（宿主启动时调用）。
//
// 输入未变化时是廉价的空操作；字体族/缓存目录变化会丢弃解析器与度量
// 缓存（布局缓存一并清空），DPI 单独变化请用 SetDPIScale（排版在 DIP，
// 不需要重排）。
func SetPlatformInputs(p PlatformInputs) {
	p = normalizePlatformInputs(p)
	engine.mu.Lock()
	if engine.inited && engine.in == p {
		engine.mu.Unlock()
		return
	}
	engine.in = p
	engine.inited = true
	engine.res = nil
	engine.metrics = make(map[faceKey]fontMetrics, 32)
	engine.regPaths = nil
	engine.mu.Unlock()
	clearLayoutCaches()
}

// SetDPIScale 只更新 DPI 缩放（WM_DPICHANGED / 显式缩放）。
func SetDPIScale(scale float32) {
	if !(scale > 0) {
		scale = 1
	}
	engine.mu.Lock()
	st := engine.ensureInputsLocked()
	st.DPIScale = scale
	engine.in = st
	engine.mu.Unlock()
}

// DPIScale 返回当前 DPI 缩放（字形光栅使用）。
func DPIScale() float32 {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	return engine.ensureInputsLocked().DPIScale
}

func platformInputs() PlatformInputs {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	return engine.ensureInputsLocked()
}

// RegisterFont 注册一份字体数据（内嵌字体、CI 确定性字体等）。
//
// 这是 D2 的通用自定义字体口子：iOS 没有系统字体发现，由宿主内嵌
// 字体后调用本函数；无系统字体的 headless 环境同样使用它。注册的字体
// 在 SetPlatformInputs 重建解析器后仍会保留。
func RegisterFont(family string, data []byte) error {
	if family == "" {
		return errors.New("text: RegisterFont 需要非空字体族名")
	}
	if len(data) == 0 {
		return errors.New("text: RegisterFont 需要非空字体数据")
	}
	engine.mu.Lock()
	reg := registeredFont{family: family, data: append([]byte(nil), data...)}
	if engine.res != nil {
		if err := engine.addFontLocked(engine.res, reg, len(engine.regs)); err != nil {
			engine.mu.Unlock()
			return err
		}
	}
	engine.regs = append(engine.regs, reg)
	engine.metrics = make(map[faceKey]fontMetrics, 32)
	engine.mu.Unlock()
	clearLayoutCaches()
	return nil
}

// RegisterFontFile 从文件注册字体（读取后转给 RegisterFont）。
func RegisterFontFile(family, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return RegisterFont(family, data)
}

func (st *engineState) addFontLocked(res *fontResolver, reg registeredFont, idx int) error {
	fileID := "registered-" + strconv.Itoa(idx)
	return res.fm.AddFont(bytes.NewReader(reg.data), fileID, reg.family)
}

// ensureResolverLocked 懒建解析器：先加注册字体（优先级更高），再扫描
// 系统字体并持久化索引到缓存目录。
func (st *engineState) ensureResolverLocked() *fontResolver {
	if st.res != nil {
		return st.res
	}
	fm := fontscan.NewFontMap(silentLogger{})
	res := &fontResolver{fm: fm, runes: make(map[runeFaceKey]*tsfont.Face, 256)}
	for i, reg := range st.regs {
		_ = st.addFontLocked(res, reg, i)
	}
	if p := st.ensureInputsLocked(); p.FontCacheDir != "" {
		// 失败（无系统字体目录等）不阻塞：注册字体仍可用。
		// 优先只读缓存索引（D4 首帧优化），缓存缺失才全量扫描。
		_ = fm.UseSystemFontsCached(p.FontCacheDir)
	}
	st.res = res
	return res
}

// familyListLocked 构造查询族名列表：显式族名 > 平台 UI 字体 > 通用回退链。
func (st *engineState) familyListLocked(family string) []string {
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		for _, x := range out {
			if strings.EqualFold(x, s) {
				return
			}
		}
		out = append(out, s)
	}
	add(family)
	add(st.ensureInputsLocked().UIFamily)
	for _, f := range defaultFamilies {
		add(f)
	}
	if len(out) == 0 {
		out = []string{"sans-serif"}
	}
	return out
}

// faceForLocked 解析单个 rune 的物理字体（调用方持 engine.mu）。
func (st *engineState) faceForLocked(id faceID, r rune) *tsfont.Face {
	res := st.ensureResolverLocked()
	key := runeFaceKey{id: id, r: r}
	if f, ok := res.runes[key]; ok {
		return f
	}
	if !res.querySet || res.queryID != id {
		style := tsfont.StyleNormal
		if id.italic {
			style = tsfont.StyleItalic
		}
		res.fm.SetQuery(fontscan.Query{
			Families: st.familyListLocked(id.family),
			Aspect: tsfont.Aspect{
				Style:   style,
				Weight:  tsfont.Weight(id.weight),
				Stretch: tsfont.StretchNormal,
			},
		})
		res.queryID = id
		res.querySet = true
	}
	f := res.fm.ResolveFace(r)
	res.runes[key] = f
	return f
}

func (f Font) faceID() faceID {
	return faceID{family: f.Family, weight: f.Weight, italic: f.Italic}
}

// Prewarm 预热文字引擎：加载字体索引缓存、解析默认 UI face、建立行度量与
// shaping 缓存。宿主在窗口/容器初始化阶段调用，把一次性冷启动成本移出首帧
// 计时（07-TEXT-ENGINE.md D4）。可重复调用，热路径近似空操作。
func Prewarm() {
	f := DefaultFont(14)
	engine.mu.Lock()
	engine.ensureInputsLocked()
	engine.ensureResolverLocked()
	engine.faceForLocked(f.faceID(), 'M')
	engine.faceForLocked(f.faceID(), '中')
	engine.mu.Unlock()
	_ = LayoutText("Aa中 123", f, Options{})
}

// FaceLocation 返回物理字体的文件路径与 TTC face 下标。
//
// 供平台字形后端（MaskProvider，Windows: DirectWrite）按同一物理字体
// 创建字形面；注册字体返回 fileID 而非路径，调用方应检查文件存在性并回退。
func FaceLocation(face *tsfont.Face) (file string, index int, ok bool) {
	if face == nil {
		return "", 0, false
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	res := engine.ensureResolverLocked()
	loc := res.fm.FontLocation(face.Font)
	if loc.File == "" {
		return "", 0, false
	}
	if strings.HasPrefix(loc.File, "registered-") {
		path, ok := engine.materializeRegisteredLocked(loc.File)
		if !ok {
			return "", 0, false
		}
		return path, int(loc.Index), true
	}
	return loc.File, int(loc.Index), true
}

// materializeRegisteredLocked 把内存注册字体落到 FontCacheDir，供平台
// 字形后端（Windows: DirectWrite）按“文件 + face 索引”创建字体面。
//
// 文件名取内容哈希（去重、跨运行稳定）；写失败时返回 ok=false，调用方
// 不出字形（不引入纯 Go 字形回退）。
func (st *engineState) materializeRegisteredLocked(fileID string) (string, bool) {
	if st.regPaths == nil {
		st.regPaths = make(map[string]string, 4)
	}
	if path, ok := st.regPaths[fileID]; ok {
		return path, path != ""
	}
	idx, err := strconv.Atoi(strings.TrimPrefix(fileID, "registered-"))
	if err != nil || idx < 0 || idx >= len(st.regs) {
		st.regPaths[fileID] = ""
		return "", false
	}
	data := st.regs[idx].data
	dir := st.ensureInputsLocked().FontCacheDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "wg-fonts")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		st.regPaths[fileID] = ""
		return "", false
	}
	ext := ".ttf"
	if len(data) >= 4 {
		switch string(data[:4]) {
		case "ttcf":
			ext = ".ttc"
		case "OTTO":
			ext = ".otf"
		}
	}
	sum := sha256.Sum256(data)
	path := filepath.Join(dir, fmt.Sprintf("font-%x%s", sum[:12], ext))
	if _, err := os.Stat(path); err != nil {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			st.regPaths[fileID] = ""
			return "", false
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			st.regPaths[fileID] = ""
			return "", false
		}
	}
	st.regPaths[fileID] = path
	return path, true
}

// metricsOf 返回字体单元度量（DIP）。
//
// 来源是 harfbuzz 的 face extents（hhea/OS2，经 26.6 缩放），与 shaping
// 使用同一套字体数据；无可用字体时返回与平台无关的兜底比例（1.2×字号），
// 仅用于"没有字体"的环境避免崩溃。
func metricsOf(f Font) fontMetrics {
	if f.Size <= 0 {
		f.Size = 14
	}
	k := f.key()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if m, ok := engine.metrics[k]; ok {
		return m
	}
	face := engine.faceForLocked(f.faceID(), 'M')
	if face == nil {
		face = engine.faceForLocked(f.faceID(), ' ')
	}
	var m fontMetrics
	if face == nil {
		m = fallbackMetrics(f)
	} else {
		faceMu.Lock()
		hb := harfbuzz.NewFont(face)
		scale := int32(f.Size*64 + 0.5)
		hb.XScale, hb.YScale = scale, scale
		ext := hb.ExtentsForDirection(harfbuzz.LeftToRight)
		faceMu.Unlock()
		m = fontMetrics{
			ascent:  ext.Ascender / 64,
			descent: -ext.Descender / 64,
			leading: ext.LineGap / 64,
		}
		if m.ascent <= 0 || m.descent < 0 {
			m = fallbackMetrics(f)
		}
	}
	engine.metrics[k] = m
	return m
}

func fallbackMetrics(f Font) fontMetrics {
	cell := f.Size * 1.2
	if cell <= 0 {
		cell = 16
	}
	return fontMetrics{ascent: cell * 0.8, descent: cell * 0.2}
}

// resetEngineMetrics 清空字体度量缓存。
func resetEngineMetrics() {
	engine.mu.Lock()
	engine.metrics = make(map[faceKey]fontMetrics, 32)
	engine.mu.Unlock()
}

// ascentOf 返回基线到字形单元顶部的距离（DIP）。
func ascentOf(f Font) float32 { return metricsOf(f).ascent }

// descentOf 返回基线到字形单元底部的距离（DIP）。
func descentOf(f Font) float32 { return metricsOf(f).descent }

// defaultLineHeight 返回字体默认行高（DIP）：ascent+descent+leading。
func defaultLineHeight(f Font) float32 {
	m := metricsOf(f)
	cell := m.ascent + m.descent
	if cell <= 0 {
		return f.Size * 1.2
	}
	return cell + m.leading
}
