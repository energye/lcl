// Package deps 是 wg 的静态依赖检查器（契约 C17：单向依赖）。
//
// 它只做一件事：解析 wg 目录下所有 .go 文件的 import，按下方规则表判定违规。
// 之所以用源码解析而不是 go list：
//   - 不触发编译，毫秒级，可以挂在 --selftest 里；
//   - 能精确到"文件 + import 行"，报错可定位。
//
// 规则来源：05-API-ROADMAP.md §1「依赖方向（C17）」与 backend-split plan。
//
// 平台调用的唯一落点（backend-split P0 拍板）：
//   - lcl / syscall / purego / 平台 API 只允许出现在 wg/platform/** 的实现里；
//   - 引擎核心与组件禁止，只能 import wg/platform 接口；
//   - 例外：examples 是组合根，允许 import lcl 创建窗体并显式 Wrap
//     （LCL 永不作隐式默认，壳实现仍只在 platform/**）。
package deps

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ModulePrefix 是 wg 的导入前缀。
const ModulePrefix = "github.com/energye/lcl/wg"

// LCLPackage 是 LCL 绑定包（只允许 platform/** 与 examples 组合根引用）。
const LCLPackage = "github.com/energye/lcl"

// PuregoPrefix 是 purego 模块（dlopen/dlsym；只允许 platform/** 引用）。
const PuregoPrefix = "github.com/ebitengine/purego"

// Violation 描述一处依赖违规。
type Violation struct {
	File   string // 相对 wg 根目录
	Line   int
	Import string
	Rule   string
}

// String 返回单行可读信息。
func (v Violation) String() string {
	return fmt.Sprintf("%s:%d 禁止 import %q（%s）", v.File, v.Line, v.Import, v.Rule)
}

// ruleSet 描述某个包允许依赖哪些 wg 子包。
type ruleSet struct {
	// allow 是允许的 wg 子包（相对包名，根为 ""）。
	allow map[string]bool
	// allowAll 表示允许依赖任意 wg 子包（组合根/诊断/检查器）。
	allowAll bool
	// allowLCL 表示允许 import LCL 绑定（仅 platform/** 与 examples 组合根）。
	allowLCL bool
	// allowSyscall 表示允许 import syscall（仅 platform/**）。
	allowSyscall bool
	// allowPurego 表示允许 import purego（仅 platform/**）。
	allowPurego bool
	// allowUnsafe 表示允许 import unsafe。
	allowUnsafe bool
	// vendored 表示吸收进本库的第三方子树：允许子树内部互相引用与任意
	// 外部依赖，但禁止反向依赖 wg 其余包与 lcl（07-TEXT-ENGINE.md D1）。
	vendored bool
}

// platformRule 是 platform 实现目录的公共放行位（lcl/syscall/purego/unsafe）。
func platformRule(allow ...string) ruleSet {
	return ruleSet{
		allow: set(allow...), allowLCL: true, allowSyscall: true,
		allowPurego: true, allowUnsafe: true,
	}
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// rules 是 C17 的唯一事实来源。
//
// 关键约束（改动前请先读 05-API-ROADMAP.md §1）：
//   - lcl/syscall/purego 只允许 platform/**（examples 组合根可 import lcl
//     创建窗体并 Wrap；引擎核心与组件禁止）；
//   - render 不依赖 lcl，也不依赖 scene（否则录制层被渲染树绑死）；
//   - host 可以 import input，但 input 不 import host（方向单向：平台层产生引擎事件）；
//   - 上层（ui/widgets）不得出现 unsafe / lcl。
var rules = map[string]ruleSet{
	// 组合根：门面与接线，不再 import lcl（LCL 用户经 platform/lcl 显式 Wrap）。
	"":      {allowAll: true},
	"geom":  {allow: set()},
	"theme": {allow: set("geom")},
	"text": {
		// 排版由吸收的 typesetting 承担（纯 Go），不再有平台调用/unsafe；
		// 也不允许 import lcl：文本子系统必须能在无窗口环境工作。
		allow: set("geom",
			"third_party/go-text/typesetting/di",
			"third_party/go-text/typesetting/font",
			"third_party/go-text/typesetting/fontscan",
			"third_party/go-text/typesetting/harfbuzz",
			"third_party/go-text/typesetting/language",
			"third_party/go-text/typesetting/segmenter",
			"third_party/go-text/typesetting/shaping"),
	},
	"render": {allow: set("geom", "text", "theme")},
	"raster": {
		// 帧缓冲（backing）需要 unsafe 做字节视图，这是 raster 的核心职责；
		// 但 raster 本体不得 import lcl 或平台 API。
		allow: set("geom", "render"), allowUnsafe: true,
	},
	"raster/software": {
		// 软件光栅需要 unsafe 做像素视图；不得碰 lcl。
		allow: set("geom", "render", "raster"), allowUnsafe: true,
	},
	"raster/textdraw": {
		// 引擎文字通道：字形掩版来自平台服务（MaskProvider 注入），引擎
		// 负责预混合/定位/图集/合成；不碰 lcl/unsafe，也不 import 平台实现。
		allow: set("geom", "render", "raster", "text",
			"third_party/go-text/typesetting/font"),
	},

	// ── 平台层（两层模型） ──────────────────────────────────────────
	// 接口包：中性类型，不 import lcl/平台 API。
	"platform": {allow: set("geom", "input", "raster", "textinput")},
	// headless 一等壳：Windows 上复用平台服务（字形掩版/计时精度）。
	"platform/headless": {allow: set("geom", "input", "platform", "textinput", "platform/windows")},
	// LCL 壳：窗口/消息循环/呈现出口 + Windows 服务。
	"platform/lcl": platformRule("geom", "host", "input", "platform", "raster", "scene", "text", "textinput", "platform/windows"),
	// LCL 绑定的对照光栅后端（诊断 oracle）。
	"platform/lcl/gdi": platformRule("geom", "render", "raster"),
	// Win32 原生壳（P1）：纯 Go syscall 窗口/消息循环/DIB 呈现/TSF 复用。
	"platform/win32": platformRule("geom", "host", "input", "platform", "raster", "text", "textinput", "platform/windows"),
	// X11 原生壳（P2）：纯 Go 协议 + MIT-SHM 呈现 + 事件循环；服务走 linux。
	"platform/x11": platformRule("geom", "host", "input", "platform", "raster", "text", "textinput", "platform/linux", "platform/linux/keymap", "platform/linux/options"),
	// Wayland 原生壳（P3）：纯 Go wl_shm/xdg-shell 协议 + 事件循环；服务走 linux。
	"platform/wayland": platformRule("geom", "host", "input", "platform", "raster", "text", "textinput", "platform/linux", "platform/linux/keymap", "platform/linux/options"),
	// Linux 平台服务（字形纯 Go 引擎 + purego FreeType 后端；输入法后端）。
	"platform/linux": platformRule("geom", "input", "platform", "textinput", "platform/freetype", "platform/linux/ibus", "platform/linux/fcitx", "platform/linux/options"),
	// 两壳共享的 keysym → 语义键码表（纯函数，仅依赖 input 契约）。
	"platform/linux/keymap": {allow: set("input")},
	// Linux 环境配置单入口（无 wg 依赖）。
	"platform/linux/options": {allow: set()},
	// IME 后端共享的 display/宿主判定工具。
	"platform/linux/imeutil": {allow: set("textinput")},
	// Linux 输入法后端共用的纯 Go libdbus 封装（purego dlopen libdbus-1）。
	"platform/linux/dbus":  {allow: set(), allowPurego: true, allowUnsafe: true},
	"platform/linux/ibus":  platformRule("geom", "textinput", "platform/linux/dbus", "platform/linux/options", "platform/linux/imeutil"),
	"platform/linux/fcitx": platformRule("geom", "textinput", "platform/linux/dbus", "platform/linux/options", "platform/linux/imeutil"),
	// FreeType 字形后端（purego dlopen；掩版中性数据）。
	"platform/freetype": {allow: set("platform"), allowPurego: true, allowUnsafe: true},
	// 平台默认壳工厂（按 GOOS 选默认；拆包避免 壳→接口 的依赖环）。
	"platform/default": {allow: set("platform", "platform/win32", "platform/windows", "platform/x11", "platform/linux", "platform/wayland")},
	// Windows 服务：剪贴板/字体/动画/版本/IME 池/预激活/计时精度/DirectWrite。
	// （tsf/imm/dwrite/prewarmwin 子包按最长前缀继承本规则。）
	"platform/windows": platformRule("geom", "input", "platform", "textinput"),

	"scene":     {allow: set("geom", "render", "text", "theme")},
	"composite": {allow: set("geom", "render", "raster", "scene", "theme")},
	"frame":     {allow: set("geom")},
	"host": {
		// host 需要 input 的事件类型：它把平台消息归一化成引擎事件，
		// 不 import input 就只能再抄一份结构体，再写一层纯搬运的转换。
		// 反向依赖（input → host）绝不成立，这才是真正要防的环。
		// 平台接管（WndProc/捕获/光标/呈现）已迁 platform/lcl。
		allow: set("geom", "frame", "render", "raster", "scene", "composite", "text", "theme", "input"),
	},
	"input": {allow: set("geom", "frame", "render", "scene", "text", "textinput")},
	// textinput 是公共输入契约：宿主无关，只依赖纯几何；后端在平台层实现，
	// 禁止 import lcl/scene/input（契约的宿主解耦由本包的单测锁定）。
	"textinput": {allow: set("geom")},
	"overlay":   {allow: set("geom", "host", "input", "scene", "theme")},
	"ui":        {allow: set("geom", "frame", "input", "overlay", "render", "scene", "text", "theme", "textinput")},
	// widgets 需要 text 排版文本标签（Label/Input 的占位符与选区几何），
	// 以及 overlay 的浮层入口（Tooltip/Popover）；render 用于 CustomPaintNode
	// 录制图形（Spin/图表），与 ui 层同级放行；不得碰 GDI 句柄。
	"widgets": {allow: set("geom", "input", "overlay", "render", "scene", "text", "textinput", "theme", "ui")},
	// widgets/chart 与 widgets 同级：图表也是组件，只多一层数据映射。
	// input 用于图表指针悬停交互（BarChart/PieChart 的 hover 高亮/取值提示）。
	"widgets/chart": {allow: set("geom", "input", "render", "scene", "text", "theme", "ui")},
	// compat 是旧 API 门面，转发到新组件。
	"compat": {allow: set("geom", "scene", "ui", "widgets")},
	// migration 是示例组合层：把三个旧示例重建为组件场景，允许依赖组件与渲染基础。
	"migration": {allow: set("geom", "input", "render", "scene", "theme", "ui", "widgets", "widgets/chart")},
	// examples 是示例组合层（M7 起每功能一个独立 main 包）：真窗自举由
	// examples/internal/launcher 统一封装。组合根允许创建 LCL 窗体并显式
	// lclhost.Wrap（--host=lcl 的宿主侧；壳实现本身只在 platform/**）。
	"examples": {
		allow: set("geom", "input", "render", "scene", "text", "theme", "ui", "widgets", "widgets/chart", "textinput",
			"", "host", "platform", "platform/default", "platform/lcl", "platform/windows",
			"platform/x11", "platform/wayland", "platform/linux",
			"examples/doc", "examples/internal/launcher", "examples/internal/audit"),
		allowLCL: true,
	},
	// diag 是诊断组合根：驱动真实后端与平台 oracle（--render-matrix 用
	// platform/lcl/gdi），不 import lcl 本体。
	"diag": {allowAll: true},
	"contracts": {
		// 契约包只做断言，不参与渲染；C17 的断言实现需要调用检查器本身，
		// 因此放行 internal/deps（同模块的静态分析工具，无运行时副作用）。
		// 文字断言经平台字形后端注入（platform/windows/dwrite）与 LCL 对照
		// 后端（platform/lcl/gdi），都是校验组合根用法。
		allow: set("geom", "frame", "raster", "raster/software", "raster/textdraw",
			"platform", "platform/lcl/gdi", "platform/windows/dwrite",
			"host", "render", "scene", "composite",
			"input", "overlay", "textinput", "ui", "theme", "text", "internal/deps"),
	},
	"internal":      {allowAll: true, allowUnsafe: true},
	"internal/deps": {allowAll: true},
	"cmd":           {allowAll: true},
	// 吸收进本库的第三方源码（07-TEXT-ENGINE.md D1）：子树内部互相引用
	// 与标准库/外部依赖放行，禁止反向依赖 wg 其它包与 lcl。
	"third_party": {vendored: true},
}

// exempt 目录整体跳过（不属于架构管辖范围）。
var exempt = map[string]bool{
	"testdata":     true,
	"vendor":       true,
	"node_modules": true,
}

// Check 扫描 root（wg 根目录）并返回违规列表。
func Check(root string) ([]Violation, error) {
	root = filepath.Clean(root)
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("wg/deps: 目录不可用: %s", root)
	}

	var out []Violation
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if exempt[name] {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// 测试文件允许放宽（会 import testing/反射/对比工具），不参与架构判定。
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		relDir := filepath.ToSlash(filepath.Dir(rel))
		if relDir == "." {
			relDir = ""
		}
		rs, ok := lookupRule(relDir)
		if !ok {
			// 未声明规则的目录：默认严格（不允许 lcl/平台 API，也不允许跨包）。
			rs = ruleSet{allow: set()}
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("wg/deps: 解析失败 %s: %w", rel, err)
		}
		for _, spec := range f.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			line := fset.Position(spec.Pos()).Line
			if v, bad := judge(relDir, imp, rs); bad {
				out = append(out, Violation{File: filepath.ToSlash(rel), Line: line, Import: imp, Rule: v})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

// lookupRule 按最长前缀匹配规则表（"raster/gdi" 优先于 "raster"）。
func lookupRule(dir string) (ruleSet, bool) {
	for d := dir; ; {
		if rs, ok := rules[d]; ok {
			return rs, true
		}
		i := strings.LastIndexByte(d, '/')
		if i < 0 {
			if rs, ok := rules[""]; ok && d == "" {
				return rs, true
			}
			return ruleSet{}, false
		}
		d = d[:i]
	}
}

// judge 判定单条 import 是否违规，返回原因。
func judge(dir, imp string, rs ruleSet) (string, bool) {
	if rs.vendored {
		if strings.HasPrefix(imp, ModulePrefix+"/third_party/") {
			return "", false
		}
		if strings.HasPrefix(imp, ModulePrefix) || imp == LCLPackage || strings.HasPrefix(imp, LCLPackage+"/") {
			return "C17: vendored 代码不得反向依赖 wg 其它包或 lcl", true
		}
		return "", false
	}
	switch imp {
	case "unsafe":
		if !rs.allowUnsafe {
			return "C17: 上层不得使用 unsafe", true
		}
		return "", false
	case "syscall":
		if !rs.allowSyscall {
			return "C17: 平台调用（syscall）只允许出现在 platform/**", true
		}
		return "", false
	}
	if imp == PuregoPrefix || strings.HasPrefix(imp, PuregoPrefix+"/") {
		if !rs.allowPurego {
			return "C17: purego 只允许出现在 platform/**", true
		}
		return "", false
	}
	if imp == LCLPackage || strings.HasPrefix(imp, LCLPackage+"/") {
		// wg 自身的包不算 lcl 绑定
		if strings.HasPrefix(imp, ModulePrefix) {
			return judgeWG(dir, imp, rs)
		}
		if !rs.allowLCL {
			return "C17: lcl 只允许出现在 platform/**（examples 组合根例外）", true
		}
		return "", false
	}
	if strings.HasPrefix(imp, ModulePrefix) {
		return judgeWG(dir, imp, rs)
	}
	// 标准库与第三方：不限制（第三方白名单在 M3 再收紧）。
	return "", false
}

func judgeWG(dir, imp string, rs ruleSet) (string, bool) {
	sub := strings.TrimPrefix(imp, ModulePrefix)
	sub = strings.TrimPrefix(sub, "/")
	if rs.allowAll || rs.allow[sub] {
		return "", false
	}
	// platform 子树内部按前缀放行（platform/windows → platform/windows/imm、
	// platform/windows/internal/prewarmwin 等）；其余包仍要求显式登记。
	if strings.HasPrefix(dir, "platform/") && strings.HasPrefix(sub, dir+"/") {
		return "", false
	}
	return fmt.Sprintf("C17: %q 不在 %q 的允许依赖内", sub, pkgName(dir)), true
}

func pkgName(dir string) string {
	if dir == "" {
		return "wg"
	}
	return dir
}

// WGRoot 返回 wg 包根目录（从调用点位置推导，用于 --selftest 与 checkdeps）。
//
// 调用方传入自身文件路径（runtime.Caller 的 file）与本文件期望的相对深度。
func WGRoot(fromFile string, up int) string {
	dir := filepath.Dir(fromFile)
	for i := 0; i < up; i++ {
		dir = filepath.Dir(dir)
	}
	return dir
}

// Rules 返回规则表的人类可读形式（按目录名排序），供 checkdeps -v 使用。
func Rules() []string {
	keys := make([]string, 0, len(rules))
	for k := range rules {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		rs := rules[k]
		name := pkgName(k)
		var parts []string
		switch {
		case rs.allowAll:
			parts = append(parts, "允许任意 wg 包")
		default:
			al := make([]string, 0, len(rs.allow))
			for a := range rs.allow {
				al = append(al, pkgName(a))
			}
			sort.Strings(al)
			if len(al) == 0 {
				parts = append(parts, "无 wg 内部依赖")
			} else {
				parts = append(parts, "允许 "+strings.Join(al, ", "))
			}
		}
		if rs.allowLCL {
			parts = append(parts, "允许 lcl")
		}
		if rs.allowSyscall {
			parts = append(parts, "允许 syscall")
		}
		if rs.allowPurego {
			parts = append(parts, "允许 purego")
		}
		if rs.allowUnsafe {
			parts = append(parts, "允许 unsafe")
		}
		out = append(out, fmt.Sprintf("%-24s %s", name, strings.Join(parts, "；")))
	}
	return out
}
