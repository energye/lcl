# Checkbox antd 对齐（现有 API 收口）· 组件开发计划

> 状态：NEW（审计完成，规格冻结；未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/control.go`（Checkbox）、`wg/widgets/group.go`（CheckboxGroup）
>
> 关联：`wg/widgets/wave.go`、`wg/examples/checkbox/`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/alignment-cards/checkbox.md`
>
> 基准：**antd 5.29.3** `components/checkbox/{Checkbox.tsx,Group.tsx,style/index.ts}` +
> 官方 demo（basic / disabled / controller / group / check-all / layout；debug 3 个），
> 数值以本地 UMD（antd@5.29.3 + React18 + dayjs + reset.css）真实计算样式实测
> （2026-12-12，`.cache/antd-checkbox/umd/measure.html`）。

## 0. 官方实测基线（UMD，light）

- 盒子：16×16（`controlInteractiveSize`）、1px `colorBorder` #D9D9D9、圆角 4
  （`borderRadiusSM`）、底 `colorBgContainer`；transition all 0.3s。
- 勾选：底/边 `colorPrimary` #1677FF；勾形为 inner::after——5.703×9.141、
  2px 白色右边+底边（`lineWidthBold`）、transform rotate(45°) 后：
  - 中心线折线 A(12.608,5.400) → B(6.852,11.156) → C(3.526,7.830)（16×16 盒内坐标）；
  - 平头端帽 + 尖角（border 语义），无圆角。
- hover：未选边框 `colorPrimary`；已选底/边 `colorPrimaryHover` #4096FF
  （官方边 transparent，背景绘制在边框下故视觉等价）且勾保持白色；半选边
  `colorPrimary`、底仍白。禁用无 hover。
- 半选（indeterminate）：底白 + 边 **#D9D9D9**（非主色）；记号 = **8×8 实心
  方块**（`fontSizeLG/2`）居中于 (4,4)-(12,12)、无圆角，色 `colorPrimary`。
- 禁用：底 `colorBgContainerDisabled`（rgba(0,0,0,.04)≈#F5F5F5）、边 #D9D9D9、
  勾/方块 `colorTextDisabled`（rgba(0,0,0,.25)≈#BFBFBF）、label 同色；Wave 禁用。
- 布局：wrapper inline-flex、align baseline、盒 align-self center（22 行高内
  垂直居中：盒顶 +3）；label span `padding: 0 8px`（文字离盒 8、尾部再留 8）；
  无 label 时 wrapper 宽 = 16。
- 组：`display:inline-flex; flex-wrap:wrap; column-gap:8px`（无 row-gap）；
  项=Checkbox wrapper（含尾 8 内距）→ 文字到下一盒视觉间距 16。
- 组 onChange 值：`newValue.filter(registered).sort(options 顺序)`。
- Wave：`wave-quick` 0.3s；官方 `WaveEffect` 明确 **未选中（点击后 input.checked=false）
  不出现**——勾上方向才有；禁用无。
- 焦点环：`input:focus-visible + inner` → outline 3px #91CAFF offset 1（不实现，见 D8）。
- 动效：盒色 0.3s；勾形 scale(0)→1 `0.2s easeOutBack` 延迟 0.1s（不实现，见 D8）。

## 1. 差异清单（官方行为 → wg 现状 → 影响）

| # | 差异 | 官方 | wg 现状 | 任务 |
|---|---|---|---|---|
| 1 | 勾形几何/端帽 | 上述 A→B→C，方头尖角 | 手绘 (2.5,8)→(6.5,12)→(13.5,3.5)、圆头，整体偏大偏高 | T1 |
| 2 | 半选标记 | 8×8 实心方块 | 8×2 横杠 | T1 |
| 3 | 半选边框 | 默认 #D9D9D9，hover 转主色 | 恒主色 | T1 |
| 4 | 已选 hover | 底 #4096FF | 无变化 | T1 |
| 5 | 点击半选 | 只 toggle checked，indeterminate 由宿主管理（纯样式） | 自动清 Indeterminate | T2 |
| 6 | 标签尾部内距 | span 左右各 8（wrapper 含尾 8） | 仅 gap 8，无尾部 | T3 |
| 7 | 组布局 | wrap + column-gap 8 | Flex gap 12、不换行 | T3 |
| 8 | 组值序 | 过滤已注册值并按 options 排序 | 按勾选先后 append | T4 |
| 9 | 组受控同步 | value 变化刷新子项 | 子项 Checked 仅首次创建时初始化 | T3 |
| 10 | 焦点环/过渡动画 | 3px #91CAFF 环、色过渡与勾形弹入 | 无 | 台账标注（D8） |

## 2. 决策

- **D1 范围 = 现有 API**：`Checked/Indeterminate/Disabled/Label/OnChange/HitLabel` +
  `CheckboxGroup{Options []string, Values, Disabled, OnChange}`。不新增
  `defaultChecked/autoFocus/onFocus/onBlur/name`、Option 对象（per-option disabled）、
  children 形态、RTL、ConfigProvider 组件 token——台账如实标注。
- **D2 勾形按官方 transform 矩阵解析**为 16×16 内折线（A/B/C 三点、宽 2、
  默认 CapButt+JoinMiter），不再用近似路径。
- **D3 半选 = 8×8 居中方块**；边默认 Border、hover Primary；禁用方块 BorderStrong。
- **D4 hover 三态**：未选边 Primary；已选底/边 PrimaryHover；半选边 Primary；
  禁用不进入 hover。
- **D5 半选点击语义按官方“纯样式”**：只 toggle `Checked`，不清 `Indeterminate`；
  check-all 形态由示例宿主在 OnChange 里聚合更新（官方 demo 同构）。
- **D6 行尾内距**：带 Label 且默认 HitLabel 的独立形态在行尾加 8 内距（复刻
  wrapper 的 span padding-right）；嵌入形态（自定义 HitLabel / 无 Label）不加。
- **D7 组 = `Wrap(Horizontal, 8, 0)`**（等价 flex-wrap + column-gap 8，无 row-gap），
  Build 时从 `Values` 同步每个子项 `Checked`（受控同步）。
- **D8 不做**：`:focus-visible` 焦点环与 CSS 过渡/勾形弹入动画（与 Button 先例
  一致；引擎无 focus-visible 输入模态区分，鼠标点击也会亮环会偏离官方）；
  台账 / 对齐卡如实标注。
- **D9 示例 6 卡**：基本用法 / 不可用 / 受控的 Checkbox / Checkbox 组 / 全选 /
  布局（选项换行）。debug-line、debug-disable-popover、custom-line-width 为隐藏
  debug demo（Row/Space 行对齐、Tooltip、ConfigProvider token）不建卡；官方
  layout 的 Row/Col + children 形态不支持，用定宽换行演示 wrap 语义。
- **D10 嵌入视觉联动**：勾形/半选/hover 变化同样作用于 Tree/Transfer/Cascader 等
  池化 Checkbox（更接近 antd）；行尾内距不作用于嵌入形态，避免行布局漂移。

## 3. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 官方基准实测与规格冻结 | 无 | 本 plan + coverage-matrix（UMD 数值） |
| T1 | P0 | 视觉重写：勾形/半选/hover 三态/禁用 | T0 | `control.go`、单测 + 像素断言 |
| T2 | P0 | 半选点击语义（纯样式） | T1 | `control.go`、单测、wave 方向回归 |
| T3 | P0 | 布局：标签尾内距 + 组 wrap/gap/受控同步 | T1 | `control.go`/`group.go`、单测 |
| T4 | P0 | 组值序（排序 + 过滤） | T3 | `group.go`、单测 |
| T5 | P1 | 示例 6 卡（官方 demo 映射，真实交互） | T1–T4 | `wg/examples/checkbox/main.go` |
| T6 | P1 | spec 重写（段名=卡标题，数值断言） | T5 | `spec.json`、`--audit` failed=0 |
| T7 | P1 | §6A 探针 `checkbox-perf-100` | T1–T4 | `wg/internal/gate/probes/checkbox_test.go`、注册 |
| T8 | P0 | 嵌入回归（tree/transfer/cascader/form/app） | T1–T6 | 聚焦审计 + 单测证据 |
| T9 | P0 | 台账/对齐卡 + verify/全量门禁/close | 全部 | docs + `wg/tasks` 证据 |

## 4. 验收口径

- 单测：勾形路径三点/8×8 方块/边色三态/尾内距/组 gap/排序/受控同步/半选不清除；
- 像素：勾形白色墨迹 bbox 与官方 B(6.852,11.156) 相对中心偏移（±0.6px）、
  半选方块 8×8 主色占比；
- 真窗 `--audit`：failed=0；组换行 yAnchor、全选聚合状态链、hover 三态、禁用；
- 门禁：verify → `wg-gate run`（全窗 audits）→ close；缺口按 D1/D8 台账标注。