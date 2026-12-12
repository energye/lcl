# Collapse antd 对齐（现有实现收口）· 组件开发计划

> 状态：功能对齐 + 三轮反馈修复完成（2026-12-12：官方 demo 全集 10 卡/
> API 12 行；块级宽度；动效缓存链修复；**B 方案布局刚性平移 blit**——
> 真页动效稳态帧 1080p 5.2ms / 1440p 4–9ms，A/B 逐帧像素等价）。待用户
> 真窗复验（停点）→ T8 全量门禁 → T9 收口/提交授权（停点）。
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/display.go`（Collapse / collapseItem）
>
> 关联：`wg/examples/collapse/{main.go,spec.json}`、`wg/widgets/display_test.go`、
> `wg/widgets/antd_parity_test.go`、`wg/examples/app/main.go`、`wg/compat/compat.go`、
> `docs/wg-engine/antd-parity.md`（Collapse 行）、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/collapse.md`（新）
>
> 基准：**antd 5.29.3** `components/collapse/{Collapse.tsx,CollapsePanel.tsx,style/index.ts}`
> + `rc-collapse@3.9.0`（`Collapse.tsx` / `Panel.tsx` / `PanelContent.tsx` / `hooks/useItems.tsx`）
> + 官方 demo（basic/size/accordion/borderless/ghost/custom/noarrow/extra/collapsible/mix）。
> 关键数值用官方 UMD（antd@5.29.3 + React18 + dayjs，`.cache/antd-collapse/umd`）本地
> 真实 DOM 实测复证（2026-12-12，Windows Chromium，reset.css + 计算样式）。

---

## 0. 新会话先读

1. 本文件 + `progress.md`；
2. `wg/widgets/display.go` Collapse 段（现状：36px 表头 + ▸/▾ 字符、Space.XS 面板间隙、
   无根容器、单开/多开语义为 Open/OpenSet 私有约定）；
3. `wg/widgets/display_test.go` `TestCollapseToggle`；
4. `wg/examples/collapse/{main.go,spec.json}`（2 demo / 5 用例）；
5. `wg/examples/internal/audit/spec.go` `tplCollapseToggle`（点击表头全帧变化）；
6. `docs/wg-engine/alignment-cards/collapse.md`（对齐卡：决策与差异清单）。

### 官方实测基线（2026-12-12，antd@5.29.3 UMD 计算样式）

| 项 | 实测值 |
|---|---|
| 根容器 | `bg rgba(0,0,0,.02)`（colorFillAlter）、`border 1px solid #D9D9D9`（colorBorder）、`radius 8`（borderRadiusLG）、padding 0、border-box |
| 面板项 | `border-bottom 1px solid #D9D9D9`；首项顶部圆角 8（`&:first-child` 项与表头）；末项无 border-bottom、底部圆角 8 |
| 表头 | `display:flex; flex-wrap:nowrap; align-items:flex-start`；padding **12px 16px**（headerPadding = paddingSM/padding）；字 14、行高 22、色 rgba(0,0,0,.88)（colorTextHeading）、cursor pointer；transition all .3s, visibility 0s；**高 46**（12+22+12） |
| 展开图标盒 | 高 22（fontHeight）、flex 居中、`padding-inline-end 12`（marginSM）→ 盒宽 24；默认 icon-position-start（DOM 序在标题前） |
| 箭头 | RightOutlined SVG 12×12（fontSizeIcon）、色继承 .88、`transition transform .3s`；展开 `svg rotate(90deg)`（收起 0°）；图标相对表头顶 5 居中 |
| 标题 | `flex:auto`；起 x = 描边 1 + 内距 16 + 图标 24 = **41**（相对根）；无 hover 视觉 |
| 内容区 | `bg #FFF`（contentBg）、`border-top 1px #D9D9D9`、色 .88；content-box `padding 16`（`padding 16 16`）；折叠后 `display:none`（首次展开后 DOM 保留隐藏，forceRender=false） |
| 内容高 | 空内容面板展开后 content 55 = 1 线 + 16×2 + 22 行盒 |
| 手风琴 | 初始**全收起**（无 defaultActiveKey）；`role=tablist` 根、表头 `role=tab`；点击已开项 → 全收；否则独占 |
| 多开（默认） | activeKey 为 key 数组，点击已开项移除、未开项**追加到数组尾部**（激活序）；onChange 收到最新 key 数组 |
| 键盘 | 表头 `role=button`（多开）/`tab`（手风琴）、`tabindex=0`、`aria-expanded`；**仅 Enter** 触发切换（Space 不触发） |
| 展开动效 | 内容 `height + opacity` 过渡 **0.2s**（motionDurationMid）`ease-in-out`（motionEaseInOut cubic-bezier(.645,.045,.355,1)）；箭头 transform **0.3s**（motionDurationSlow） |
| size=small | 表头 padding 上 8/右 12/下 8/左 8（paddingXS/paddingSM + paddingInlineStart=paddingXS=8）→ 高 38；icon 高22、`margin-inline-start 4`（paddingSM−paddingXS）、pad-right 12；content-box padding 12 |
| size=large | 项字 16/行高 24；表头 padding 16/24 + paddingInlineStart 16 → 高 **57.14**（表头行高按 unitless 1.5714×16=25.14，不取 lineHeightLG）；icon 高 24、margin-inline-start 8（paddingLG−padding）、pad-right 12；content-box padding 24 |
| bordered=false | 根无边框（bg 仍 fillAlter）；项间 1px #D9D9D9、末项 0；内容 bg 透明、无 border-top；content-box padding **4px 16px 16px** |
| ghost | 根透明无边框；项无 border-bottom；内容透明无 border-top；content-box padding **12px 16px**（paddingBlock=paddingSM） |
| icon-position-end | expand-icon `order:1`、pad-right 0、`padding-inline-start 12`（DOM 序仍在标题前） |
| collapsible | `header`：表头 cursor default、标题/图标 cursor pointer 且各自 role=button/tabindex=0；`icon`：仅图标可点；`disabled`：表头色 rgba(0,0,0,.25)、cursor not-allowed、tabindex −1、aria-disabled |
| 自定义 expandIcon | 替换图标本体，外盒 24×22 不变；类 ant-collapse-arrow（fontSizeIcon/transform 过渡） |
| token 对照 | colorFillAlter → wg `Color.SurfaceSunken`（light #FAFAFA / dark #1D1D1D 等价）；colorBorder #D9D9D9 → `Color.Border`；colorTextHeading .88 → `Color.Text`；contentBg #FFF → `Color.Surface`；colorTextDisabled .25 → `Color.TextPlaceholder` |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 对齐范围 = 官方 demo 全集（反馈轮扩展）**：语义核心（多开/手风琴/
  激活序/onChange）+ 默认视觉 + Size/Borderless/Ghost/Carded（wg 扩展，
  等价官方 custom demo 的 per-item style）/ExpandIcon/ExpandIconPosition/
  Collapsible + 面板级 Extra/ShowArrow；component-token demo 不建卡；
  `destroyOnHidden`/`forceRender`/classNames·styles/字符串 key 不实现，
  台账与对齐卡如实标注。
- **D1b 块级宽度（反馈轮）**：根 `SetFillWidth` + 标题 FlexTight 增长 +
  示例 `doc.StageWidth` 定宽包装；修复"收缩到最小宽、收起后表头文本被裁"。
- **D2 API 重排（破坏性，仅示例/测试在用）**：删除 `Open int` / `Multiple bool` /
  `OpenSet []bool` / `OnChange func(int)`；改为 antd 语义：
  - `Accordion bool`：默认 false = **多开（antd 默认）**；true 时独占单开；
  - `ActiveKeys []int`：当前展开面板下标，**数组顺序 = 激活先后**（antd activeKey 数组序）；
    初始即状态（wg 命令式模型，antd defaultActiveKey/activeKey 的受控双通道合并为直接字段，
    对齐卡标注）；
  - `OnChange func(keys []int)`：切换后回调最新数组（副本）；手风琴下点击已开项 → 空数组。
- **D3 结构映射**：根 Box（Fill=SurfaceSunken、Border=Border 1、Radius=LG）内 padding 1
  （官方 border-box 内容盒内缩，同 Card 手法）；项 = 无底 Box（被动锚 `collapse-panel`）
  竖排 [表头, 内容?, 项间分隔线?]；项间分隔线为 1px Fill=Border 通栏 Box（末项无）；
  内容盒 = Fill=Surface + 末项底角 LG，内竖排 [1px 顶线(Fill=Border), 内距 16 的 content-box]。
- **D4 表头**：横向 Flex、CrossAlign=Start、padding 12/16；[icon 盒(24×22, 12 图标右距 12,
  垂直居中), 标题(行高 22、flex 1、色 Text)]；高 46 自然成立（12+22+12）；命中整行
  （Label `collapse`，cursor Pointer）；无 hover 视觉（`setHoverVisual` 空回调防重建，
  同 Avatar 手法）。
- **D5 箭头**：`Icon{Name:"right"}` 12×12 色 Text（继承表头 .88）；展开切换为 `"down"`
  等价于官方 rotate(90°)（wg 两字形同为 24 视口折线，旋转 90° 与 down 逐点一致）；
  过渡由动画状态机按 0.3s 旋转 transform 节点实现（D6）。
- **D6 动效**：内容区 `height+opacity` 0.2s `Motion.EaseInOut`（Alert 关闭动画同款：
  Controller + 原地改节点高度/透明度 + 逐帧 RequestFrame；改用 `ctx.Ticker` 通道，
  回调在布局前执行）；箭头 transform 0.3s `Motion.EaseInOut` 独立 Controller；
  首帧出现不动画（官方 motionAppear=false）；`ctx.Motion()` 归零（ReduceMotion）时
  直达终态；中断/反向从当前值全时长重定向（Controller CSS Transitions 语义）。
  自然高度测量：Build 期按当前组宽 `Layout(LooseConstraints)` 实测（Badge 测量先例），
  未知宽度（首帧）不测量、不做 appear 动画。
- **D7 焦点与键盘**：表头可聚焦（Tab 链）；**仅 Enter** 切换（rc-collapse 语义，Space
  不触发）；Focus 环不实现（官方仅 :focus-visible 轮廓，wg 现有组件均无表头焦点环，
  对齐卡标注）。
- **D8 内容生命周期**：关闭后内容子节点不构建（antd forceRender=false 的 DOM 语义等价；
  差异：antd 首次展开后保留隐藏 DOM，wg 每次关闭移除、子控件实例状态由调用方持有）。
- **D9 示例与 spec**：demo 重写为 3 卡（基础多开含初始展开 / 手风琴 / 空内容或多开交互）；
  spec 断言根底部色/描边、表头 46、标题缩进 41、箭头 12×12 位置、内容区顶线/内距/白底、
  项间线、末项底角像素、开关几何与手风琴互斥、onChange 由单测覆盖。
- **D10 文档**：parity 行重写为「对齐（现有 API）」+ 缺口清单；对齐卡 `collapse.md`；
  coverage-audit 补本轮；API 行/spec 用例数同步。
- **D11 性能**：§6A 100 实例探针（mount/稳态/单实例失效重绘/切换开合帧）；
  动画期逐帧只改节点属性，不做整树 Build。

### 差异 → 任务映射

| # | 差异（改前） | 任务 |
|---|---|---|
| 1 | 无根容器（面板各自独立圆角描边 + Space.XS 间隙），官方=整组一个描边圆角容器 + 项间 1px 分隔线 | T1 |
| 2 | 表头 36 高、Space.MD 内距、无 icon 盒；官方 46=12+22+12、icon 24×22 | T1 |
| 3 | 箭头是 ▸/▾ 字符（SizeSM、TextMuted）；官方 12×12 colorText 箭头 + rotate | T1 |
| 4 | 内容内距 8/12/16 拼凑、无顶线色/白底语义、无末项底角 | T1 |
| 5 | 默认单开（Open=-1）、Multiple/OpenSet 私有语义、onChange(int)；antd 默认多开 + ActiveKeys 数组序 | T1 |
| 6 | 无动效；官方 0.2s height+opacity、箭头 0.3s | T1 |
| 7 | 表头 hover 触发整树重建（无视觉变化仍重建） | T1 |
| 8 | 无键盘切换 | T1 |
| 9 | 示例/规格断言基于旧形态（36 头、独立面板、无根色） | T2/T3 |
| 10 | 无像素回归（根/线/底角/内容底色） | T4 |
| 11 | 无 §6A 探针 | T5 |
| 12 | 台账 Collapse「对齐」说明基于旧实现（M9/M12 期） | T6 |

### 工程约束

- 先 RED 后实现；每轮结束跑聚焦回归，T9 跑全量门禁。
- 不新增定时器（动画走 ctx.Ticker）；不引入第三方依赖；不改无关组件。
- 验收以数值证据（token/几何/像素占比/耗时）为准，不用截图判定。
- 每轮把结果追加到 `wg/tasks/collapse-antd-parity/progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | 本文件、coverage-matrix、issues、progress；官方实测基线 |
| T1 | P0 | Collapse 重写（结构/语义/动效） | T0 | `display.go`、`display_test.go`、`antd_parity_test.go` |
| T2 | P0 | 示例重写（3 demo） | T1 | `wg/examples/collapse/main.go` |
| T3 | P0 | spec 重写（几何/颜色/互斥/开合） | T2 | `wg/examples/collapse/spec.json` |
| T4 | P1 | 像素回归（根/分隔线/底角/内容底色/箭头） | T1 | `wg/widgets/collapse_visual_test.go` |
| T5 | P1 | §6A 探针 collapse-perf-100 | T1/T2 | `wg/internal/gate/probes/collapse_test.go`、probe.json |
| T6 | P1 | 台账/文档同步 | T2 | parity 行、coverage、对齐卡 collapse.md、README |
| T7 | P0 | 聚焦审计 + **用户真窗复验（停点）** | T1–T6 | audit 报告、progress |
| T8 | P0 | 全量门禁（build/vet/checkdeps/test、diag 矩阵、110 窗、四目标） | T7 | gate report |
| T9 | P0 | 任务收口 verify→close → **提交授权（停点）** | T8 | task.json CLOSED |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

**步骤**：跑改前基线（`go test ./wg/widgets -run TestCollapse`、`go run ./wg/examples/collapse --audit`）；
建 coverage-matrix/issues/progress；写本文件。

**验收**：矩阵无空白项；基线命令输出存档；生产代码零改动。

### T1 · Collapse 重写

**步骤**：按 D2–D8 重写 `Collapse.Build` / `collapseItem.Build`；新增面板动画状态
（Controller + Ticker）；表头 Enter 键盘；hover 零重建；`wg/examples/app`、`wg/compat`、
`widget_usage_test.go` 跟随 API。

**验收**：`display_test.go` 新语义全绿（默认多开/手风琴互斥/激活序/onChange 数组/
键盘/ReduceMotion 直达终态/动画中间帧高度）；`antd_parity_test.go` 追加 Collapse 对拍。

### T2 · 示例重写

3 demo：基础多开（三节、初始第一节展开、可多开）、手风琴（互斥 + 点击已开项全收）、
开关状态回显（onChange 文本）。demo 宽度由 doc 页拉伸（通栏）。

### T3 · spec 重写

断言：根底部色 SurfaceSunken / 描边 Border / 圆角、表头高 46、标题缩进 41、箭头 12×12
与位置（x=17 相对表头 + 开态 x 不变）、内容白底 + 顶线 Border、内容内距 16、项间线 1px
Border、首开/再点收起、手风琴二开一收、点击已开项全收（内容消失）。

### T4 · 像素回归

- 根背景像素（表头区域）、描边像素（左缘）、项间线像素、末项内容底角（角点透明/根底
  过渡）、内容区白底、开态/收态整帧 diff>0 且 200ms 后稳定（动画结束无残影）。

### T5 · §6A 探针

100 个 Collapse（3 面板）同屏：mount 首帧、稳态帧、单实例失效重绘帧、开合动画帧；
注册 `wg/gate.probes.json`（gateprobe 标签），临时探针验证后清理。

### T6 · 台账/文档同步

- `antd-parity.md` Collapse 行：状态「对齐」+ 现有 API 收口说明 + 缺口清单；
- 新增 `alignment-cards/collapse.md`（实测基线/决策/差异清单/坑）；
- `coverage-audit.md` 补 collapse-antd-parity 轮；
- README 示例描述与 demo `What`/`API` 行同步。

### T7 · 聚焦审计 + 用户真窗复验（停点）

`go run ./wg/examples/collapse --audit` PASS；提交用户按官方 demo 逐项真窗复验
（表头点击/键盘/手风琴/多开/动画/几何）。

### T8 · 全量门禁

按 AGENTS.md：`go build/vet/checkdeps/test ./wg/...`、`wg-diag` 全矩阵、110 窗真窗审计、
四目标交叉编译、`git diff --check`。

### T9 · 收口

`wg-gate task verify → run → close`；等提交授权（**停点**）。

---

## 3. 引擎设计要点（实现契约）

```
Collapse.Build:
  root := Box{Fill: SurfaceSunken, Border: Border 1, Radius: LG} padding 1
  for i, panel := range Panels:
    item := Box(被动锚 collapse-panel) 竖排
    item.Add(header(i))                    // 表头（命中 collapse / Enter）
    if visible(i):                         // open || anim.value > 0
      item.Add(content(i))                 // 高度 = natural × value（动画期）
    if i < last: item.Add(divider 1px)     // 项间线
  if any animating: ctx.Ticker(c, c.tick)
```

```
toggle(i)（表头点击/Enter）:
  accordion ? (ActiveKeys=={i} ? [] : {i})
            : 已含 i ? 移除 : 追加尾部
  MarkDirty + OnChange(ActiveKeys 副本)

tick(now)（布局前）:
  for each anim:
    contentCtrl.Step / arrowCtrl.Step
    content.SetHeight(natural×p), content.SetOpacity(p)
    arrowTransform.SetTransform(rotate(90°×p))
    结束且目标=收 → MarkDirty（重建移除内容）
  全部结束 → ctx.Ticker(c, nil)
```

- 动画期只改节点属性（不做整树 Build）；中断/反向从当前值重定向。

## 4. 明确不做 / 已知差异（写进文档）

1. size / bordered=false / ghost / expandIconPosition / 自定义 expandIcon / showArrow /
   extra / collapsible / forceRender / destroyOnHidden / items classNames·styles / 嵌套 mix。
2. 受控双通道：antd activeKey + onChange 外部驱动；wg 直接改 `ActiveKeys` 字段（组件
   内部也会先改再通知）。
3. 焦点环（:focus-visible 轮廓）不绘制；表头可聚焦 + Enter 切换已实现。
4. 关闭后内容子节点不保留（antd 首次展开后保留隐藏 DOM）；子控件实例状态由调用方持有。
5. 内容文本行高由内容组件自管（Label 1.5×14=21；官方内容行高 22 由根 1.5714 继承），
   文本行盒差 1px 属内容组件语义（对齐卡标注）。

## 5. 每轮命令与门禁

聚焦（按轮）：

```bash
go test ./wg/widgets -run 'TestCollapse|TestProbeCollapse' -count=1
go test ./wg ./wg/ui ./wg/scene -run 'Collapse' -count=1
go run ./wg/examples/collapse --audit
```

收口（T8，全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 发现新差异按 `OPEN-*` 记录，确认后归入对应 T，不临时扩大当前轮；
- 用户真窗复验在 T7（停点），提交授权在 T9（停点）。
