# Empty antd 对齐（现有实现收口）· 组件开发计划

> 状态：进行中（T0 规格冻结完成）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/display.go`（`Empty`）+ 新增 `wg/widgets/empty_art.go`（官方插图矢量路径/绘制）
>
> 关联：`wg/widgets/list.go`（EmptyText 组合复用）、`wg/widgets/display_test.go`、
> `wg/examples/empty/{main.go,spec.json}`、`wg/widgets/empty_test.go`（新增）、
> `wg/widgets/empty_visual_test.go`（新增）、`wg/internal/gate/probes/empty_test.go`（新增）、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/empty.md`（新增）
>
> 基准：**antd 5.29.3** `components/empty/{index.tsx,empty.tsx,simple.tsx,style/index.ts,index.zh-CN.md,demo/*}`
> + `es/locale/zh_CN.js`；数值以本地 UMD（antd@5.29.3 + React18 + dayjs + reset.css，
> `.cache/antd-empty/umd/measure.html` / `measure2.html`，无头 Edge `--dump-dom`，2026-12-24）
> 实测复证。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/display.go` 的 `Empty` 段（现状：40px 灰圆 + Text/Subtext 两级文案 + Width 固定盒）；
3. `wg/widgets/empty_art.go`（官方 5.29.3 SVG path 数据烘焙 + 颜色/缩放绘制）；
4. `wg/examples/empty/{main.go,spec.json}`（旧 1 卡 4 用例）；
5. `docs/wg-engine/alignment-cards/divider.md`（逐项 API 对照卡样板）。

### 官方 UMD 实测基线（antd 5.29.3，light/dark；关键数值）

tokens（getDesignToken）：

| token | light | dark |
|---|---|---|
| colorTextDescription | `rgba(0,0,0,.45)`（wg TextDescription #8C8C8C） | `rgba(255,255,255,.45)`（wg #7E7E7E） |
| margin / marginXS / marginXL | 16 / 8 / 32 | 同 |
| controlHeightLG | 40 | 40 |
| fontSize / lineHeight | 14 / 1.5714（22px） | 同 |
| colorFill | `rgba(0,0,0,.15)` | `rgba(255,255,255,.18)` |
| colorFillTertiary | `rgba(0,0,0,.04)` | `rgba(255,255,255,.08)` |
| colorFillQuaternary | `rgba(0,0,0,.02)` | `rgba(255,255,255,.04)` |
| colorBgContainer（bgContainer） | `#FFFFFF` | `#141414` |

DOM/布局（parent 宽 600，实测）：

- 根 `.ant-empty`：`display:block; margin-inline:8px; font-size:14px; line-height:22px;
  text-align:center` → 宽 **584**（600−16）；默认图 root 高 **130**（100 图+8+22 文案）；
  无描述时高 **100**（图下 8 外边距塌出根盒）；自定义 children 时高 **178**
  （100+8+22+16+32）；无描述 + children 高 **148**（100+16+32，8/16 外边距塌缩取大）。
- `.ant-empty-image`：高 **100**（默认）/ **40**（simple）；`margin-bottom:8px`；
  `text-align:center`；宽度铺满根内容宽。svg 盒：默认 attr 184×152、CSS
  `height:100%; max-width:100%` → 内容按 `meet` 居中缩放，实际墨迹 **121.05×100**
  居中于 184×100 盒；simple attr 64×41、高 40 → 墨迹 **62.44×40** 居中于 64×40 盒。
  `imageStyle/styles.image.height=60`：图区高 60，svg 盒高 60（simple 墨迹 64×41 居中，
  默认图墨迹按比例贴合）。
- `.ant-empty-normal`（**仅 simple 图片**时根加该类）：`margin-block:32px`，根颜色
  `colorTextDescription`；图区高 40。
- `.ant-empty-description`：`color: colorTextDescription`；14/22；超长按根宽自动换行
  （宽 284、长文 4 行=88 高）；`description={false}/null/""` 不渲染 DOM 节点；
  缺省（undefined）取 locale `Empty.description`（zh_CN「暂无数据」）。
- `.ant-empty-footer`（children 真值才渲染）：`margin-top:16px`（首个子内容用
  text-align center 居中，如 Button 32 高）。
- 自定义字符串图片：`<img>` 高 100% 图区高、宽按固有比例（`100×50` 图区高 100 →
  200×100 居中）。
- 插图颜色（源码实值）：
  - 默认图：`#F5F5F7`（地面椭圆 fill-opacity .8）、`#AEB8C2`、`#DCE0E6`、`#FFF`；
    dark 主题（`colorBgBase` HSL l<0.5）整 svg `opacity:0.65`。源码中
    `fill="url(#linearGradient-1)"` 但 SVG 无 gradient 定义——浏览器按无 paint
    处理（不绘制），wg 同口径跳过该子路径。
  - simple 图：由 token 在 `colorBgContainer` 上合成：light 边 `#D9D9D9` / 影
    `#F5F5F5` / 内容 `#FAFAFA`；dark 边 `#3E3E3E` / 影 `#272727` / 内容 `#1D1D1D`
    （1px 描边 + 内容填充）。

### 决策（先冻结再实现）

- **D1 API 全量映射（破坏性）**：删除 `Text`/`Subtext`；官方 props 直译：
  - `image` → `Image EmptyImage`（`EmptyImageDefault` 零值 / `EmptyImageSimple`）+
    `Src image.Image`（官方 string URL：wg 无网络/文件 IO，宿主注入解码位图，与
    `Image.Src` 同约定；非 nil 覆盖内置图）；
  - `imageStyle`（deprecated）/ `styles.image.height` → `ImageHeight float32`
    （0=默认 100/40；其余 CSS 样式 N/A）；
  - `description` → `Description *string`（nil=默认「暂无数据」；指向空串=不渲染，
    等价 `false/null/""`；非空=自定义纯文本；富 ReactNode N/A）；
  - `children` → `Child ui.Widget`（footer 内容；富 ReactNode 以 widget 组合）；
  - `Width float32` 保留为 wg 布局扩展（Alert/Result 同款口径：antd 块级宽度来自
    父级；wg 在父级有界时 `FillWidth` 等价 CSS 块级，无界/需显式宽时用 Width）；
  - 内置图片常量：`EmptyImageDefault` / `EmptyImageSimple`（对应
    `Empty.PRESENTED_IMAGE_DEFAULT/SIMPLE`）。
- **D2 CSS 类/DOM 属性 N/A**：className/rootClassName/prefixCls/style/classNames/
  styles（除 image 高度外）/restProps；`ant-empty-small` 是其它组件通过 className
  加的内部类（Empty prop 无此入口），N/A 如实入卡。
- **D3 根布局**：外层透明 margin 盒（垂直 margin 0/32）+ 水平 padding 8 模拟
  `margin-inline:8px`；内部 `empty` 根宽 = 父级内容宽−16（有界）/ `Width`（显式）/
  内容最大宽（无界）；`simple` 根高 70/无描述 40，`default` 130/100/148/178。
- **D4 图区缩放**：单个 CustomPaint 节点（`empty-image`，高 100/40/ImageHeight，
  宽铺满根）内按官方 SVG 盒规则 `boxW=min(attrW, rootW)`、`height=图区高`、
  `meet` 缩放居中绘制；默认图 dark 整节点 `SetOpacity(0.65)`；simple 颜色按公式
  与 `Color.Surface` 合成；自定义 `Src` 高=图区高、宽按比例、水平居中。
- **D5 文案**：`TextDescription`、14px、行高 22/14、`AlignCenter`、`FillWidth`
  自动换行（scene.desiredText 受限宽重排保行高）；首行顶 = 图区底+8；
  仅空白文本按浏览器折叠结果视为不渲染。
- **D6 footer**：`Child != nil` 时 `empty-footer`（FillWidth、MainCenter）挂
  buildChild；顶距 = 有描述 16 / 无描述 16（与图 8 塌缩取大）；无描述 + 无
  children 时 0。
- **D7 颜色**：描述 `Color.TextDescription`；默认图固定官方色 + dark opacity；
  simple 图由 `th.Color.Surface` + `th.Dark` 的 fill 透明度合成（light 黑 .15/
  .04/.02；dark 白 .18/.08/.04）；不新增 theme token（Empty 特例颜色由组件公式算）。
- **D8 命中锚**：`empty`（根内容盒）、`empty-image`、`empty-description`、
  `empty-footer`；无交互语义；`Child` 内部控件照常命中。
- **D9 官方 5 demo 映射**：基本 / 选择图片(simple) / 自定义（Src+ImageHeight+
  Child）/ 无描述（Description 指向空串）落地；config-provider（renderEmpty
  全局替换）N/A 如实标注（wg ConfigProvider 仅主题）。
- **D10 明确不做**：富 ReactNode image/description/children（以枚举/位图/字符串/
  Widget 表达）；网络/文件地址加载；CSS className/styles 覆盖；ConfigProvider
  renderEmpty；RTL；`ant-empty-small` 调用侧类。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | 40px 灰圆，无官方 184×152 / 64×41 插图与 dark 0.65 | T1 |
| 2 | API 自创 Text/Subtext/Width，缺 Image/ImageSimple/Src/ImageHeight/Description/Child | T1 |
| 3 | 无 description 默认/隐藏三态语义、颜色用错（TextMuted/TextFaint） | T1 |
| 4 | 无 footer children、无 margin-inline 8 / simple margin-block 32 / 间距 8·16 | T1 |
| 5 | 示例仅 1 卡 4 用例，断言旧视觉 | T2/T3 |
| 6 | 无单测/像素/§6A | T1/T4/T6 |
| 7 | 台账无 Empty 主表行/对齐卡 | T5 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归，T7 全量门禁。
- 不改引擎布局/渲染语义（只消费 FillWidth/Flex/Margin/CustomPaint/Text 通道）；
  发现需要引擎改动先停（架构取舍停点）。
- 数值证据优先（UMD 计算样式 + 单测几何 + 像素 + 真窗 audit）；截图仅作 UMD 测量。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 任务 | 依赖 | 主要产出 |
|---|---|---|---|
| T0 | 规格冻结与任务建档 | 无 | plan/progress/coverage-matrix/issues；任务建档；基线记录 |
| T1 | 组件重写 + 插图 + 单测 | T0 | `display.go` Empty、`empty_art.go`、`empty_test.go` |
| T2 | 示例重写（4 卡 + 1 N/A 映射） | T1 | `wg/examples/empty/main.go` |
| T3 | spec + 真窗审计 | T2 | `spec.json`、`--audit` 绿 |
| T4 | 像素/暗色/几何契约测试 | T1 | `empty_visual_test.go` |
| T5 | 文档与台账同步 | T3 | parity 行、`alignment-cards/empty.md`、coverage、README |
| T6 | §6A 性能探针 | T2 | `wg/internal/gate/probes/empty_test.go` + probe 注册 |
| T7 | 全量门禁与收口 | 全部 | verify → run → close；停真窗复验/提交授权 |

---

## 2. 任务详情

### T1 · 组件重写 + 插图 + 单测

- 新 API 见 D1；`wg/widgets/empty_art.go` 保存官方 5.29.3 SVG path 烘焙数据
  （`render.Path`，arc→cubic、group translate 已烘焙）与 `emptyArt` 绘制函数。
- 结构见 D3–D7：外层透明 margin 盒（margin-block 0/32、padding LR 8、FillWidth
  或 Width 定宽）→ `empty` 根列（`empty-image` CustomPaint + `empty-description` +
  `empty-footer`）。
- 单测矩阵：默认/simple 几何（宽 584、高 130/70/100/40/148/178）、description
  三态与自定义（nil 默认/空串隐藏/长文换行 4 行 88）、颜色 TextDescription、行高
  22、居中、footer 16 与居中 Child、ImageHeight 覆盖、Src 自定义位图、Width 显式、
  无界收缩（默认 max 184、simple 64）、List EmptyText 组合更新。
- RED：新 API 测试先落（旧字段编译失败即 RED）。

### T2 · 示例重写

4 卡：基本用法（默认图 + 默认文案）/ 选择图片（simple 图 + 32 上下外边距）/
自定义（示意位图 Src + ImageHeight 60 + 自定义文案 + 立即创建按钮）/
无描述（description 隐藏）。每卡定宽容器 560；API 表列全量映射与 N/A；
「What」如实写清插图/字体/间距/N/A。

### T3 · spec

- structure.sections = 4 卡标题；apiRows 与 main.go 一致。
- 用例：默认根宽 544/高 130、图区高 100、描述色 TextDescription、默认图主色
  #AEB8C2/#DCE0E6、simple 高 70/图 40/外边距 32/阴影 #F5F5F5、自定义高 60/文案/
  button 文案与 footer 顶距 16、无描述高 100 且无 description 文本、长文换行、
  隐藏/默认文案三态。
- `go run ./wg/examples/empty --audit` PASS（多次防 flake）。

### T4 · 像素测试

- headless 合成：默认图 light/dark（dark 0.65 合成色）、simple 图 light/dark
  三色（边/影/内容）、描述文字色 TextDescription、自定义 Img/Src 绘制、默认图
  几何（墨迹包围盒 121×100 居中）、simple 墨迹 62.44×40。

### T5 · 文档

- parity 数据展示节新增 Empty 行（对齐（现有 API）+ 实测值 + N/A）；
- 新建 `alignment-cards/empty.md`（Props 全量对照 + UMD 基线 + demo 映射 + 已知
  差异）；coverage-audit 补本轮；README 示例行更新；修正旧轮「Empty 对齐卡」
  不存在的历史注记说明。

### T6 · §6A

- 100 个混合 Empty（默认/simple/自定义文案/Child/长文案）：mount+首帧、稳态帧、
  失效重绘；阈值按既有展示组件口径（mount 250ms / 稳态 P95 16ms / 失效 best 30ms）；
  探针注册 `wg/gate.probes.json`（gateprobe 标签）。

### T7 · 全量门禁

`go build/vet/checkdeps/test ./wg/...`、wg-diag 全矩阵、110 窗真窗审计、§6A、
四目标交叉编译、`git diff --check`；`task verify → wg-gate run → close`；
停点：真窗复验（用户）→ 提交授权。

## 3. 明确不做（写进对齐卡）

富 ReactNode image/description/children（枚举/位图/字符串/Widget 表达）、网络/
文件地址加载、CSS className/styles/classNames 覆盖（仅 image 高度映射）、
ConfigProvider renderEmpty、RTL、`ant-empty-small` 调用侧类、description 非字符串
数值/布尔真值语义（仅 nil/空串/字符串三态）。
