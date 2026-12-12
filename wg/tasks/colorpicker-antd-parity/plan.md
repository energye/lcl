# ColorPicker antd 5.29.3 现有 API 对齐 · 组件开发计划

> 状态：NEW → 实施中
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/colorpicker.go`
>
> 关联：`wg/examples/colorpicker/{main.go,spec.json}`、`wg/widgets/{input,inputnumber,display}.go`（组合复用）、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/alignment-cards/colorpicker.md`
>
> 基准：**antd 5.29.3** `components/color-picker/*` 源码 +
> `@rc-component/color-picker`（UMD 实测，缓存 `.cache/antd-colorpicker/umd`，本地 file://）。

## 0. 范围（“现有实现对齐”）

对齐现有 ColorPicker（值/回调/预设/面板取色）到官方 5.29.3 的视觉与交互结构；
官方超出既有语义的能力（渐变模式、自定义触发器、hover 触发、panelRender 等）
如实进台账缺口，不扩轮。

## 1. 官方实测基线（antd 5.29.3 UMD 真值）

### 1.1 触发器

| 项 | 官方值 |
|---|---|
| 盒子 | min 32（sm 24 / lg 40），radius 6（4/8），border 1 `#D9D9D9`，bg `#FFF`，padding 3，inline-flex、align-start、main-center，transition .2s |
| 色块 | 24（sm 16 / lg 32），radius 4（2/6）；conic 棋盘 `colorFillSecondary`（rgba(0,0,0,.06)）25%/透明 25-50/填充 50-75/透明 75-100，bg-size 50% 50%；盒 inset `0 0 1px 0` colorTextQuaternary(.25) + 内层 inset `0 0 0 1px` colorFillSecondary(.06) |
| hover | border `#4096FF` |
| 开态 | border `#1677FF` + `0 0 0 2px` controlOutline rgba(5,145,255,.1) |
| disabled | bg rgba(0,0,0,.04)，文字 .25，cursor not-allowed，hover border rgba(0,0,0,.15) |
| 文本（showText） | margin-inline 8 5，font 14（lg 16；sm 行高 16），align-self center，色 colorText(.88) |
| 文本格式 | hex：`#1677FF`；alpha<100：`#1677FF,50%`（无空格）；rgb：`rgb(22,119,255)`；hsb：`hsb(215, 100%, 100%)`；cleared：`透明`（zh_CN locale；UMD 默认 en=Transparent） |
| cleared 块 | 与色块同尺寸/radius，border 1 colorSplit rgba(5,5,5,.06)，红斜线 40×2 `#F5222D` rotate(-45°) origin calc(100% - 1px) 1px |

### 1.2 面板（Popover）

| 项 | 官方值 |
|---|---|
| 外壳 | Popover inner padding 12、radius 8、boxShadowSecondary（wg 用 Elevation[1] 近似）；内容宽 234 → 外观宽 258 |
| SV 面板 | 234×160，radius 4，overflow hidden；saturation overlay inset 0 + inset shadow .25；handler 16×16、border 2 white、radius 50%、shadow inset .25 + `0 0 0 1px` colorFillSecondary |
| select 区 | margin-bottom 12 |
| 滑条容器 | flex、gap 12、margin-bottom 12、高 28；预览块 28×28 radius 4（棋盘 + 内层 inset 1px .06）；滑条组 flex column justify-between |
| 滑条 | 高 8、radius 4、棋盘 tile 8、rail 渐变 + inset shadow .25；handle 8×8（hue=hsl(h,100%,50%) / alpha=rgba 色点），::after 12×12 border 2 white + shadow |
| disabledAlpha | 仅色相条，组 justify-center |
| 输入区 | 高 24；format select 37.67 宽（font 12、行高 24、右距 8、borderless、popup 68、HEX/HSB/RGB）；hex input flex1（radius 4、padding 0 8、prefix `#` .25、font 12 大写、行高 22）；alpha stepper 44 宽、左距 4、font 12、handler 16 |
| 操作栏（allowClear） | 高 24、margin-bottom 8；清除钮 24×24、radius 4、border colorSplit、hover `#D9D9D9`、红斜线（同 cleared 块） |
| 分割线 | 1px colorSplit，margin `12 0 8` |
| 预设 | Collapse ghost：组间 gap 4；表头高 20、padding 0、箭头 12 色 .25 尾距 4、label 12/20 .88；内容盒 padding `8 0`；items wrap gap 6；色块 24×24（棋盘+inner 1px .06）；hover 外环 28×28 radius 6 border rgba(0,0,0,.15)；选中勾 9.23×14.77、横竖 2px 白（bright 色 → rgba(0,0,0,.45)）；`defaultOpen` 默认 true；空组文案“暂无预设颜色” |

### 1.3 值与语义

- `cleared` 保留 RGB、alpha=0；面板继续显示原色位置；触发文本“透明”。
- alpha 百分比 = round(a×100)；trigger hex 文本 alpha<100 显示 `,NN%`。
- `format`（hex/rgb/hsb）影响触发文本与输入区；`onFormatChange` 回调。
- alpha 常驻（antd 无 showAlpha）；`disabledAlpha` 隐藏 alpha 滑条/步进并在提交时强制 alpha=1。

## 2. 决策（冻结）

- **D1 API 变更（破坏性，仅示例在用）**：删 `Width`（antd 触发宽由内容决定）、删
  `ShowAlpha`（改 antd 语义 alpha 常驻）；`Presets []string` → `[]ColorPreset{Label, Colors, DefaultOpen *bool, Key}`；
  新增 `ShowText/Size/Disabled/AllowClear/DisabledAlpha/Format/OnFormatChange/OnClear`。
  `Value/Defaults/OnChange/Show/Close/IsOpen` 保留；Value 仍为字符串 hex（`#RRGGBB`，alpha<1 时 `#RRGGBBAA`），
  cleared 时 OnChange 收 `""`。
- **D2 触发器**：默认仅色块（antd）；32 盒 + 24 色块；hover/开态/禁用按 1.1；hover 走原地
  SetBox（paint-only），开合/状态变更走重建。
- **D3 面板**：258 外壳（12 内距 + 234 内容）、radius 8、Elevation[1]、下距 4、放置 bottomLeft；
  wg 浮层无箭头能力，箭头如实标注为缺口。
- **D4 取色交互**：SV/色相/alpha 支持 down + drag 连续取色（引擎指针捕获语义），提交后
  **面板保持**；预设点击设置整色并清除 cleared。
- **D5 输入区**：持有持久 Input/InputNumber 实例（Transfer 手法），刷新时同步 Value +
  syncing 守卫防回调回环；format 下拉为面板内第二浮层（Tag colorpicker-format，68 宽）。
  输入合法性：hex 6/8 位；RGB 0-255；HSB h 0-360、s/b 0-100；alpha 0-100。
- **D6 预设**：分组表头静态展开/收起（无高度动画，缺口台账），勾选=RGB+A 全等
  （antd toHexString 语义）；bright 判定 `r*.299+g*.587+b*.114 > 192`（a≤.5 用 v>.5）。
- **D7 allowClear**：面板操作栏清除钮；cleared 触发块为红斜线样式；OnClear 回调；
  后续任何取色/输入恢复。
- **D8 组合复用**：输入区用现有 Input（Outlined small）/InputNumber（small）；不新造输入原语。
- **D9 主题**：棋盘用 `BgTextHover`（colorFillSecondary 别名）、分割线 `Split`、
  弱文字 `TextFaint/TextPlaceholder`、红斜线 `Danger`（antd red6 #F5222D，wg Danger 同值）。

## 3. 差异 → 任务映射（实施项）

| # | 差异（官方 → 现状） | 任务 |
|---|---|---|
| 1 | 触发盒 32/24 色块/无文字默认 → 42 输入框形态、恒显 hex | T1 |
| 2 | conic 棋盘底+内描边 → 无棋盘、圆角色块 | T1 |
| 3 | hover #4096FF / 开态主色环 / disabled → 无 | T1 |
| 4 | showText / size / allowClear(cleared) → 无 | T1/T4 |
| 5 | 面板 258/12 内距、palette 160/radius4、handler 16 → 236/12、220×160、12 方块 | T2 |
| 6 | 滑条组（预览 28 + hue/alpha 8 高）→ 无预览、条 14 高、滑块竖条 | T2 |
| 7 | 输入区（format/hex/rgb/hsb/alpha）→ 无 | T3 |
| 8 | presets Collapse 分组+选中勾 → 扁平 20 色格子 | T4 |
| 9 | 操作栏清除钮 + cleared 语义 → 无 | T4 |
| 10 | 拖拽连续取色 → 仅点击 | T2 |
| 11 | 值文本格式（rgb/hsb/alpha% 组合）→ 原样 hex | T1/T3 |
| 12 | 官方 demo 全集映射：base/size/disabled/allowClear/format/presets/text-render 建卡；trigger/trigger-event/panel-render/line-gradient/controlled/pure-panel 台账不支持 | T5 |

## 4. 任务拆分

- **T1 触发器**：尺寸/色块/棋盘/hover/开态/禁用/文本格式/cleared 块。
- **T2 取色面板**：palette/handler/hue/alpha 滑条 + 预览 + 拖拽。
- **T3 输入区**：format 下拉、hex input、RGB/HSB/alpha 步进、触发文本联动。
- **T4 预设与清除**：分组折叠、勾选态、bright、allowClear 操作栏与 cleared。
- **T5 示例与审计**：官方 demo 映射 7 卡、spec 用例、`--audit failed=0`。
- **T6 单测/像素回归**：转换/格式化/cleared/输入提交/geometry/颜色。
- **T7 §6A 探针**：100 实例 mount/首帧、开面板、取色刷帧、格式切换。
- **T8 文档台账**：antd-parity、coverage-audit、alignment-cards/colorpicker.md。
- **T9 全量门禁**：build/vet/checkdeps/单测、diag 矩阵、110 窗 audit、四目标编译、探针。

## 5. 已知缺口（如实台账，不在本轮）

- 渐变模式（`mode`/`ColorValueType` 数组）、自定义 children 触发器、`trigger="hover"`、
  `panelRender`、`showText` 函数形态、`open` 受控/`destroyOnHidden`/`placement`/箭头、
  `onChangeComplete`（拖拽完成单独回调）。
- 浮层无箭头；wg 无 CSS 过渡（边框/勾选瞬时切换）；presets 展开无高度动画；
  InputNumber 步进器常显、无 `%` 后缀文本。
