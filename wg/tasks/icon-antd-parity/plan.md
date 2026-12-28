# Icon antd 6.7.5 现有实现对齐 · 组件开发计划

> 状态：**CLOSED**（反馈修订轮完成：官方全量 498 基名 / 848 定义、Outlined 447 / Filled 251 / TwoTone 150；示例 5 demo 按官方 Space gap 8/默认 1em=14/官方品牌符号对齐；图标列表三风格 848 项带组件名；spec 24 例、门禁 PASS tree=`206cf66d`；停真窗复验/提交授权）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/icon.go` + 待定 `wg/widgets/icon_assets.go`（官方 SVG 路径资产，见 D1）
>
> 关联：`wg/examples/icon/{main.go,spec.json}`、`wg/widgets/icon_test.go`（扩展）、
> `wg/widgets/icon_visual_test.go`（新增）、`wg/internal/gate/probes/icon_test.go`（新增）、
> `wg/gate.probes.json`、`docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/icon.md`（新增）、`alignment-cards/icon-extended.md`（旧卡注记）
>
> 基准：**antd 6.7.5** 文档 `components/icon-cn.md`（官方爬取 2026-12-26）+
> `@ant-design/icons@6.3.4` 源码（`es/components/{AntdIcon,AntdIconLight,Icon,IconBase,IconBaseTwoTone,IconFont,Context}.js`、
> `es/{renderUtils,utils,colorUtils}.js`、`es/components/twoTonePrimaryColor.js`）+
> `@ant-design/icons-svg@4.6.0`（498 基名 / 848 定义：447 outlined + 251 filled + 150 twotone）+
> `@ant-design/colors@8.0.1`（`generate`）+ 本地缓存 `.cache/antd-icon/`。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/icon.go`（现状：99 个自绘 24×24 线性近似图标 + Size/Color/Spin，Spin 800ms）；
3. `wg/examples/icon/{main.go,spec.json}`（现状 2 卡 1 用例，apiRows=5，spec count 84 已过期）；
4. 本文件 §1 官方基线；`docs/wg-engine/alignment-cards/icon-extended.md`（旧“自绘近似”第一轮定案）。

### 官方基线（antd 6.7.5 / @ant-design/icons 6.3.4 / icons-svg 4.6.0）

**定位**：antd 4.0 起不再内置 Icon 组件，图标来自 `@ant-design/icons@6.x`；三主题组件名 =
图标基名 + `Outlined` / `Filled` / `TwoTone` 后缀（如 `StarOutlined`/`StarFilled`/`StarTwoTone`）。
渲染结构（AntdIcon/AntdIconLight）：

- 外层 `<span role="img" aria-label="{name}" class="anticon anticon-{name} [anticon-spin]">`；
  `anticon-spin` 条件 = `spin || icon.name === 'loading'`（**LoadingOutlined 无 spin 也自动旋转**；
  Loading3Quarters 基名 `loading-3-quarters` 不自动）；
- 内层 `<svg width="1em" height="1em" fill="currentColor" aria-hidden="true" focusable="false">`；
  `rotate` 施加在 **svg**：`transform: rotate(Ndeg)`（正=顺时针）；`spin` 为外层
  `animation: loadingCircle 1s infinite linear`（**1000ms/圈线性**，当前 wg 为 800ms）；
- `.anticon`：`display:inline-flex; align-items:center; color:inherit; line-height:0;
  text-align:center; vertical-align:-0.125em`；`svg` `display:inline-block`；
  `[tabindex]` cursor pointer（onClick 且未给 tabIndex 时自动 `tabIndex=-1`）；
- 双色：AntdIcon 拆出 `twoToneColor`（`string | [string,string]`）→ normalize 为
  `[primary?, secondary?]`；IconBaseTwoTone：per-icon 有 primary 时
  `secondary = secondary || getSecondaryColor(primary)`，否则用全局 palette；
  全局初值 `setTwoToneColor(DEFAULT_TWOTONE_COLOR)`，`DEFAULT_TWOTONE_COLOR = blue.primary = #1677ff`；
  `getSecondaryColor(c) = generate(c)[0]`（`@ant-design/colors`）：实测 `#1677ff → #e6f4ff`、
  `#eb2f96 → #fff0f6`、`#52c41a → #f6ffed`、`#333 → #737373`（`#333333`）；
  `setTwoToneColor(c)`：`calculated = !!secondary`，`getTwoToneColor()` 未给次色返回 string，
  给了次色返回 `[primary, secondary]`；
- 自定义 Icon：`Icon component={SVG组件}` → span `anticon`（spin 且 component 时加
  `anticon-spin`），svg 侧 props = `{width:'1em',height:'1em',fill:'currentColor',
  'aria-hidden':'true',focusable:'false', color, className(spin), style(rotate), viewBox}`；
  自定义组件接收 `className/fill/height/style/width`（默认 `currentColor` / `1em` / `1em`）；
  `<Icon component={HomeOutlined}/>` 复用内置图标组件；
- iconfont：`createFromIconfontCN({scriptUrl, extraCommonProps})` 生成组件；
  `<IconFont type="icon-x"/>` 渲染 `<span class=anticon><svg 1em currentColor><use xlinkHref="#icon-x"/>`；
  `children` 优先于 `type`；`scriptUrl: string|string[]`，数组**后者覆盖前者**重名符号；
  `extraCommonProps` 作为公共 props（per-icon props 覆盖）；
- 文档 API 全量（`icon-cn.md`）：
  - 通用图标：`className`、`rotate:number`、`spin:boolean=false`、
    `style:CSSProperties`（fontSize/color）、`twoToneColor:string|[string,string]`；
  - 自定义 Icon：`component`、`rotate`、`spin`、`style`；
  - SVG 组件 props：`className/fill/height/style/width`（默认 currentColor/1em/1em）；
  - 双色全局：`getTwoToneColor()` / `setTwoToneColor(colorString)`；
  - iconfont options：`extraCommonProps`、`scriptUrl`；iconfont 组件 props：`type`、`children`；
  - 布局样式（SSR 注入 `.anticon` 规则见上）；无 Icon 组件级 Design Token。

**官方 5 个 demo**：basic（`HomeOutlined`/`SettingFilled`/`SmileOutlined`/`SyncOutlined spin`/
`SmileOutlined rotate={180}`/`LoadingOutlined`）、two-tone（`SmileTwoTone` 默认色、
`HeartTwoTone twoToneColor="#eb2f96"`、`CheckCircleTwoTone twoToneColor="#52c41a"`）、
custom（`HeartSvg` hotpink、`PandaSvg` fontSize 32、`Icon component={HomeOutlined}` vs HomeOutlined）、
iconfont（`IconFont type="icon-tuichu"/"icon-facebook"(color #1877F2)/"icon-twitter"`）、
scripturl（两个资源：`icon-javascript`/`icon-java`/`icon-shoppingcart`（后者覆盖）/`icon-python`）。
文档页另有“图标列表”（搜索浏览器，非组件 demo；wg 用内置图标总览卡等价）。

### 现状数据（T0 基线）

- `wg/widgets/icon.go` 实际 `iconPainters` **99** 个（文档/注释仍写 84 —— 过期，须同步），
  全部自绘 24×24 视口 2px 圆帽描边近似；两个 `-fill` 名（`alert-fill`/`close-square-fill`）
  画法实为描边；5 个名字无同名官方基名：
  `clock`→官方 `clock-circle`、`warning-circle`→`exclamation-circle`、
  `image`→`picture`、`tag-o`→`tag`、`info-body`→无官方单图（Modal 预设组合用纯图形）。
- 现有 API：`Name string`、`Size float32`（默认 16）、`Color geom.Color`（零值主题 Text）、
  `Spin bool`（800ms/圈）、`IconNames()`；注释提到 `SetPath` 但**未实现**。
- 基线：`go test ./wg/widgets -run TestIcon -count=1` PASS（2 项）；
  `go run ./wg/examples/icon --audit` → `pages=1 elements=0 failed=0`；
  `--selfcheck` → `demos=2 apiRows=5 nodes=355 degraded=0 ok=true`。

### 决策

- **D1 图标资产策略（架构取舍，待拍板）**：
  - 方案 A（推荐）：烘焙 **官方 @ant-design/icons-svg 4.6.0 路径数据**，范围仅限
    **现有 99 个 wg 图标名**（含其全部可用主题；实测映射 190 个 `(name,theme)` 定义、
    ~97KB `d` 数据、仅 svg/path、两档 viewBox `64 64 896 896`/`0 0 1024 1024`、
    少数 `fill-rule=evenodd`、双色仅 primary/secondary 两角色、无固定色），
    保留现有 kebab 名（缺官方名按上表映射；`info-body` 保留自定义资产并注明 wg 扩展）；
    渲染改填充路径（NonZero/EvenOdd）+ 官方 1em 缩放；推翻旧“自绘近似 outline”第一轮
    纪律并写入新对齐卡。影响：全组件图标视觉更新为官方 6.x 形状，需全量门禁回归。
  - 方案 B：保留自绘近似（默认 outline 视觉零变化），仅对齐 API/行为（rotate/spin/
    1s/loading 自动转/currentColor/1em/twoToneColor 全局与 per-icon/自定义/iconfont）；
    Filled/TwoTone 无法逐点保真（需手绘或程序近似），官方 two-tone/basic demo 与官方视觉
    有差异并如实标注。
  - 方案 C（不推荐）：Outlined 保留自绘、仅 Filled/TwoTone 用官方路径——同一组件风格分裂。
- **D2 主题与命名**（两方案通用）：新增 `Theme IconTheme`：`IconOutlined`（零值默认）/
  `IconFilled`/`IconTwoTone`；`Name` 保留现有 kebab 基名；保留 `alert-fill` /
  `close-square-fill` 旧名兼容（等价 base `alert`/`close-square` + Filled）；
  官方组件名（`StarFilled` 等）在文档/卡片给出 `(Name, Theme)` 对照。
- **D3 rotate/spin**：新增 `Rotate float32`（角度，CSS 顺时针）；旋转绕图标盒中心；
  `spin` 改 **1s 线性**（loadingCircle）；`Name=="loading"` 自动旋转（等价官方
  `icon.name === 'loading'`）；`Spin` 与 `Rotate` 叠加；`WG_FREEZE_SPIN=1` 保持确定性。
- **D4 twoToneColor**：新增 `TwoToneColor []geom.Color`（0/1/2 色：主色 / [主色,次色]，
  对应 antd string | [string,string]）；零/单色时次色用 `theme.GeneratePalette(主色,false)[0]`
  （`@ant-design/colors` generate 已移植）；无 per-icon 色用全局 palette；
  包级 `SetTwoToneColor(colors ...geom.Color)`（1/2 个）与 `GetTwoToneColor() []geom.Color`
  （未显式次色返回 1 个 = 主色，显式次色返回 2 个——对应官方 string/[string,string]）；
  默认主色 `#1677ff` / 次色 `#e6f4ff`（`theme.Color.Primary` 同值）；并发安全。
- **D5 自定义 Icon（component 等价）**：新增 `IconShape{ViewBox geom.Rect; Paths []IconPath}` +
  `IconPath{D string; Fill geom.Color}`（Fill 零值=currentColor；支持多色 fixed fill）；
  `Icon.Custom *IconShape` 非空覆盖内置 Name；`component={HomeOutlined}` 等价 =
  直接用内置 `Name`（示例演示）。SVG parse 支持 M/L/H/V/C/S/Q/T/A/Z（A→cubic）。
- **D6 iconfont 等价**：新增 `Iconfont{Type string; Sources []IconfontSource; Shape *IconShape;
  Size float32; Color geom.Color; Rotate float32; Spin bool; TwoToneColor []geom.Color}`
  与 `IconfontSource{ScriptURL string; Symbols map[string]IconShape}`；wg 不做 DOM/网络
  脚本加载，`scriptUrl` 语义 = 宿主注入的符号集（按数组顺序后者覆盖重名）；`type` 解析
  `<use xlinkHref="#type">` 对应的矢量符号；`Shape` 非空等价 children 优先于 type；
  extraCommonProps 等价 = Iconfont 公共字段（Size/Color/Rotate/Spin/TwoToneColor）。
- **D7 尺寸/颜色**：官方 `width/height:1em`、`fill:currentColor`；`Size<=0` 取
  `ctx.ThemeOr().Font.SizeBase`（14，等价 1em 默认）；`Color` 零值取主题 `Text`（现有语义）。
  style 仅 fontSize→Size、color→Color；其余 CSS N/A。
- **D8 已知差异/N-A**：className/prefixCls/rootClassName/CSS style（除 fontSize/color）
  与 restProps（role/aria/tabIndex/onClick/onKeyDown 等 DOM 属性/事件）、富 Node children
  记 N/A；iconfont.cn 网络脚本加载（换成宿主注入 Symbols）；无 600+ 全集扩展（仅现有 99 名
  + 官方可用主题，未映射官方名以映射表为准）。
- **D9 示例**：官方 5 demo 卡（basic/two-tone/custom/iconfont/scripturl）+ 内置图标总览卡
  （对应文档图标列表/现有 gallery）；API 表全量（含 N/A 行）。
- **D10 测试**：单测（主题/资产完整性/rotate/spin/loading/双色/全局状态/自定义/iconfont/
  currentColor/1em/未知占位）；像素（三主题色、rotate 几何、spin 帧差、自定义多色、iconfont）；
  spec（6 卡，几何/颜色/旋转/双色/动画/结构）；§6A 100 实例静态 + 100 spin 动画帧；
  全量门禁。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | 仅 1 个线性近似主题，无 Filled/TwoTone，双色/填充缺失 | T1 |
| 2 | 无 rotate；spin 800ms 且 loading 不自动旋转 | T1 |
| 3 | 无 twoToneColor / get/setTwoToneColor | T1 |
| 4 | 无自定义 Icon（component/SetPath）；iconfont 等价缺失 | T1 |
| 5 | Size 默认 16（非 1em→14）；style 映射未列明 | T1 |
| 6 | 示例仅 2 卡 1 用例，API 5 行，spec count 84 过期（实 99） | T2/T3 |
| 7 | 无像素/动效/双色/主题单测；无 §6A 探针 | T1/T4/T6 |
| 8 | parity 行/旧 alignment card/coverage/README 过期 | T5 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归；T7 全量门禁。
- 不改引擎布局/渲染语义（只消费 CustomPaint/FillPath/Canvas 变换/Ticker）——若必须改引擎先停（架构取舍）。
- 数值证据优先（官方源码值、单测几何/色值/像素、audit spec、§6A 耗时）；截图不作验收。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 任务 | 依赖 | 主要产出 |
|---|---|---|---|
| T0 | 规格冻结与任务建档 | 无 | plan/progress/issues/coverage-matrix、task new、基线 |
| T1 | Icon 语义对齐实现 + 单测 | T0/D1 | `icon.go`、`icon_assets.go`（方案 A）、`icon_test.go` |
| T2 | 示例重写（6 卡 / API 全量） | T1 | `wg/examples/icon/main.go` |
| T3 | spec 重写 + `--audit` | T2 | `wg/examples/icon/spec.json`、audit 绿 |
| T4 | 像素/动效契约测试 | T1 | `wg/widgets/icon_visual_test.go` |
| T5 | 文档与台账同步 | T3 | parity 行、`alignment-cards/icon.md`、旧卡注记、coverage、README |
| T6 | §6A 性能探针 | T2 | `wg/internal/gate/probes/icon_test.go`、probe 注册 |
| T7 | 全量门禁与收口 | 全部 | verify → run → close；停真窗复验/提交授权 |

---

## 2. 任务详情

### T1 · Icon 语义对齐实现 + 单测

- 按 D1 拍板落地资产（方案 A：`icon_assets.go` 烘焙 190 个定义 + SVG 路径解析；
  生成脚本留 `.cache/antd-icon/`，提交成品 Go 源）；`iconDef`/`iconPainters` 迁移或替换。
- API 见 D2–D8；`Build` 施加 rotate/spin（绕中心）、currentColor、1em、TwoTone 双色、
  自定义 Shape、未知图标橙块占位；节点 Hit 标签维持 `icon`（必要时由示例包装设标签）。
- 单测矩阵：99 名每名至少一个官方主题非空且路径非空；三主题可用性对照官方 6.7.5；
  rotate/spin/loading 自动/1s 相位/冻结开关；twoToneColor per-icon 单/双色、全局
  set/get（1 色/2 色 calculated 语义、reset）；GeneratePalette 次色精确值；custom shape
  多色/currentColor；iconfont sources 覆盖顺序/Shape 优先/未知 type；Size 默认 14；
  Color 零值主题 Text；未知图标占位。

### T2 · 示例重写

6 卡（basic / two-tone / custom / iconfont / scripturl / 内置图标总览）；每卡定宽/舞台
样式与现有示例一致；API 表全量（通用 5 + 自定义 4 + SVG props 5 + 全局 2 + iconfont
options 2/组件 2 + 主题/尺寸/颜色 wg 映射 + N/A 行），apiRows 与 spec 一致。

### T3 · spec

- structure.sections = 6 卡标题；apiRows 与 main.go 一致。
- 用例：basic 6 图标存在 + Loading 自动旋转动画帧差 + Sync spin + Smile rotate 180 墨迹
  纵向翻转/几何；two-tone 三色主/次色占比（默认 #1677ff/#e6f4ff、#eb2f96/#fff0f6、
  #52c41a/#f6ffed）；custom hotpink/32px 盒/多色（Panda 固定色）/内置 Home 对照；
  iconfont 3 图标 + 颜色 #1877F2；scripturl 4 图标 + shoppingcart 取自后者资源（颜色/几何区别）；
  未知/主题匹配；`go run ./wg/examples/icon --audit` 三连 PASS。

### T4 · 像素/动效测试

- headless 像素：三主题墨迹（outline/filled/twotone 主次色计数）；rotate 90/180 几何
  （bbox/像素转置一致性）；spin 不同时刻帧差 + WG_FREEZE_SPIN 确定性；currentColor/主题
  Text；自定义 Shape 多色；iconfont 覆盖顺序像素；未知橙块；暗色主题 currentColor。

### T5 · 文档

- parity 主表 Icon 行改「对齐」重写（99 名/190 定义/三主题/rotate/spin 1s/loading 自动/
  twoToneColor/全局/自定义/iconfont/6 卡 N 例/N/A/已知差异）；更新下方 `icon-demo-basic`
  旧行；`alignment-cards/icon.md` 新卡（API 全量对照 + 官方源码基线 + demo 映射 + 差异）；
  `icon-extended.md` 注记被新卡取代；coverage-audit 更新 Icon 条目并补本轮；README 示例行更新。

### T6 · §6A

- `TestProbeIconParity100`（gateprobe）：100 个混合主题/自定义/iconfont 图标 mount+首帧、
  稳态、失效重绘；另 100 个 spin 图标动画帧 P95；阈值沿用展示组件口径
  （mount≤250ms、稳态≤16ms、失效 best≤30ms、spin 帧 P95≤16ms）；注册 `wg/gate.probes.json`。

### T7 · 全量门禁

`go build/vet/checkdeps/test ./wg/...`、wg-diag 全矩阵、全窗真窗审计、§6A、
`git diff --check`；`task verify → wg-gate run → task close`；停点：真窗复验（用户）→ 提交授权。

## 3. 明确不做（写进对齐卡）

富 Node/children（以字符串名/Shape/Widget 表达）；CSS className/prefixCls/style 其余属性与
DOM restProps（role/aria/tabIndex/事件）；iconfont.cn 网络脚本加载（宿主注入 Symbols 等价）；
RTL（官方图标列表搜索/分类/过滤/hover/复制已按 IconSearch 对齐，不再是差异）。

## 4. 反馈修订（2026-12-27，reopen 后）

- 轮 1：全量烘焙 @ant-design/icons-svg 4.6.0 **498 基名 / 848 定义**（Outlined 447 /
  Filled 251 / TwoTone 150）；`IconNames` 498、`IconCatalog` 848；5 demo 改 Space gap8/
  默认 1em=14/官方品牌符号（`symbols.go`）；旧 99 名与别名兼容。
- 轮 2：图标列表对齐官方 IconSearch——`catalog.go` 官方 6 分类顺序 848 项（SSR 842 +
  补 CopyrightCircle*/DollarCircle* 6 项 → 网站通用 486）；`gallery.go` Segmented 三风格
  过滤（官方内联图标）/搜索/6 列 136×100 网格/36px 图标/等宽组件名/hover 主色底白字
  scale1.3（TwoTone #8ecafe，0.3s ease-in-out）/点击复制 `<ComponentName />`+Copied! 2s；
  `widgets.Segmented.OptionIcons` 支持任意 option icon；spec 19 例（总 39 例）；
  probe covers 15 文件；文档/任务证据同步；全量门禁 → CLOSED → 停真窗复验/提交授权。
- 轮 3（真窗反馈 5 项）：Segmented 图标/文字重叠根修（对称居中：图标14+gap6+
  自然宽文本盒）；图标列表响应式 6 列等分（StageWidth，项高100/图标36px 上下
  margin8/名称 12px 等宽居中、名称盒 tileW-8、848 名完整）；Copied! 全项主色覆层
  横纵居中 2s；doc 卡片 CrossStretch+舞台行 fillWidth、浅色画布/舞台 #FFFFFF；
  examples 仅消费 Icon（Segmented 在 widgets 根修）；spec 总 40 例（gallery 20）；
  `gallery_test.go` resize/居中/间距/白画布回归；probe covers 17 文件。
- 轮 4（真窗反馈 5 项+通用）：图标列表置首（5 demo 在下，audit.ensureVisible 长页
  距离滚轮）；工具栏 Affix.Bound sticky 限列表容器；measureNodeWidth 实测 Segmented
  宽使搜索框不溢出；CPU 根修 host WM_PAINT 去 RequestFrame 忙循环 + Recorder.Restart
  容量 + nodeTicker 可见性门控（真窗空闲 0%/双旋转单核 106%→16%）；通用黑块修
  win32/lcl Presenter 新尺寸 staged 整帧 + win32 WM_MOVE 标脏；spec 40 例 findings
  110 failed=0，selfcheck nodes=4644 nonBg=8917；gallery_test 增 6 列/搜索贴合/
  sticky/可见性动画；Presenter staged 测试；probe covers 28 文件。
