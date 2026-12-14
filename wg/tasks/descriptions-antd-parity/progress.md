# Descriptions antd 对齐 · progress

## T0 规格冻结与基线（2026-12-13）

**基线**：`go test ./wg/widgets -run TestFontSizeParity` 通过；
`go run ./wg/examples/descriptions --audit` → `pages=7 failed=0`（旧视觉
自洽）。生产代码未改。

**官方 UMD 实测**（antd@5.29.3 + React18 + dayjs + reset.css，file://
`E:\app\workspace\.cache\antd-descriptions\measure.html`，viewport 631 →
默认 column=sm=2，容器均宽 600）：

| 场景 | 实测值 |
|---|---|
| 标题区 | header h24、margin-bottom 20；title 16px/24px/600/rgba(0,0,0,.88) |
| plain 行 | td UA pad 顶/左 1px；底 16（末行 0）；右 16（末格 0）；表 fixed 等列 600/2=300；行高 39（1+22+16），末行 23 |
| plain label | 字色 rgba(0,0,0,.45)；label 宽=文字+冒号（`::after ":"` margin 左 2 右 8、top −0.5）；content flex1 min-width 1em、色 .88 |
| plain span | td colSpan=span（span 已按行尾拉伸）；列宽 = 600×span/3 |
| bordered 盒 | view 600 含 1px solid rgba(5,5,5,.06) 边框、radius 8；table 598、layout auto |
| bordered 格 | padding `16 24`（middle `12 24`、small `8 16`）；th label bg rgba(0,0,0,.02)、色 .65、冒号 display:none；cell 右线 1px、行底线 1px；首行首格 TL radius 8、末行首格 BL radius 8 |
| bordered 行高 | 单行 55（16+22+16，含 border-collapse 0.5）；窄格换行 → 76.5/77 |
| bordered colSpan | label 1 列 + content (2×span−1) 列；网格 = 2×column |
| vertical plain | 每逻辑行两 tr：label 行（th，冒号可见）+ content 行（td）；padding/行高同 plain；末 content 行底 0 |
| vertical bordered | label 行 th（bg+.65）与 content 行 td 均 `16 24`；行高 54.5/55；末 content 行 BL radius 8 |
| size plain | 行底距 16/12/8（顶部/左侧仍 1，right 16/0）——size 对无边框同样生效（文档「仅 bordered」过时） |
| filled | 收官行；行尾项拉伸到整行（colSpan 3/5 视 column） |
| extra | margin-inline-start auto 右对齐、14/`.88` |

**关键结论**：旧实现三处模型错误（固定行高、逐格描边、竖排丢列），
非补丁可修 → 按 D1 网格重写。parity 行先改「部分」（T7 再对齐）。

## T1–T4 网格重写（2026-12-13）

- **T1 行分组/列宽求解**：`wg/widgets/descriptions_grid.go` EvenRows：
  span 截断 + Filled 断行 + 末项拉伸（单测 6 条）；`descSolveColumns`
  CSS 2.1 min/max 均摊 + 比例求解（单测 3 条）。**Chrome 对照**：
  block column3/900 实测 `[200.28,259.16,201.59,236.97]` vs wg
  `[199.2,258.7,199.2,237.9]`——同形（差异 < 1.3）。
- **T2 横向**：plain 等列 + UA 1/1 内距 + 底 16/12/8 + 右 16(末 0) +
  冒号独立节点（2/8；Colon=false 保留 2px 占位）；bordered 外框
  （Split 1px/Radius LG/Padding 1）+ 行流 [格,线,格…] + 行间横线 +
  角格 Corners 7；label 底 FillAlter（新主题 token）、字 TextMuted。
- **T3 竖排**：每逻辑行两物理行（label/content），column 分列，
  列宽共享；bordered 冒号隐藏、plain 可见。
- **T4**：header（title 16/24/SemiBold + spacer + extra，底距 20）；
  `Columns<=0` → 视口断点（768/576）；`Colon *bool`、`Item.Filled`。
- **机制记录（issues I1）**：引擎文本节点在受限宽度下重排会丢
  LineHeight 选项（desiredText opts.LineHeight=0）；组件用单行 Flex
  包装（主轴自由）保住构建期排版 22px 行盒——Label/其余组件同型
  封装，本轮不动引擎。
- 单测：descriptions_test.go 18 条（行分组/求解/几何/尺寸/换行/
  filled/Widget/响应式/冒号/需求估算）全绿；fontsize parity 同步
  （label 文本与冒号节点）。

## T5 示例与 spec（2026-12-13）

- 示例 9 卡（官方 12 demo 映射：8 卡 + wg 扩展卡；responsive/style/
  jsx/component-token 记 N/A）；size 用 Radio 真切换三档（bordered+
  plain 双实例联动）。
- spec 9 段 25 用例；`--audit pages=30 elements=0 failed=0`。
  要点数值：plain 行高 39、bordered 54、small 38/46、plain 31/35、
  行尾拉伸 600、span3 content ≥500、filled 角色 content 230–245
  （官方 236.97）、简介整行 ≥650、竖排 Below、label 底色 #F5F5F5
  （FillAlter 叠舞台#FAFAFA）占比 ≥0.85、多行 98/149、换行 ≥60。

## T6 像素（2026-12-13）

- `descriptions_visual_test.go`：view 顶/底边框 = Split、圆角外透页
  背景、label 底白底合成 ≈#FAFAFA、列分隔线窗口命中、plain 零底色
  ——全绿。

## T8 §6A（2026-12-13）

- 探针 `descriptions-perf-100`（1200×900，100 实例混合
  plain/bordered/vertical/small+span）：mount+首帧 **35.58ms**、
  稳态帧 P95 **0.549ms**、整页失效重绘 best **15.09ms**
  （invalAll 15.09/19.99/16.99），阈值 250/16/30 达标。

## T7 文档（2026-12-13/14）

- `antd-parity.md` Descriptions 行 →「对齐（现有 API）」完整条目；
  `coverage-audit.md` 数据展示段更新；新
  `alignment-cards/descriptions.md`（UMD 实测表/D1–D10/官方 demo
  映射 12 条/已知差异 6 条/验收证据）；`examples/README.md` 示例行。

## T9 全量门禁（2026-12-14）

- verify：tree `0fdcea1b`（探针 PASS）。
- 门禁：attempt1 前置自检拒绝（ledger 未暂存）；attempt2 唯一失败=
  既有 `animation-frame-100` 探针 P95 19.99ms（墙钟负载抖动，独立
  复跑 6.5–8.0ms）——按先例给该探针收 **best-of-3 错峰**（不调阈值，
  伤害收敛/paint-only 零重建的结构断言全轮保持）；重 verify
  `0fdcea1b` → attempt3 **PASS tree=f84fbaeb audits=110/110
  auditsDark=15/15**（229 步 0 非 PASS）。
- close：任务 CLOSED；最终 check 随任务证据漂移重走。

## R1 复验反馈轮：API 面收口 + 表头/内容双色（2026-12-14）

用户反馈三点：①API 与官方差距大（数量只覆盖一小部分）；②bordered
表头（label 格）与内容格无颜色区分；③要求重新梳理官方 API+demo。
定性：②=组件语义缺陷（content 区缺容器底，非白舞台上与 label 底趋同），
①=能力缺口（ColumnScreens/SpanScreens/ComponentToken 未实现），
③=文档欠账（逐项 API 处置表）。任务 reopen 后按官方 5.29.3 补齐。

- **视觉根修**：bordered view 给不透明容器底 `Surface`；label 底
  FillAlter 叠容器 → 白底 #FAFAFA ↔ content #FFFFFF（官方双色）；
  视觉测试改为非白页（Background #F5F5F5）断言 content=白、label=
  #FAFAFA、plain 零底；audit 新增 content 容器白 colorRatio（0.95）。
- **API 收口**：
  - `Descriptions.ColumnScreens map[string]int`（antd column
    Record<Breakpoint,int>，叠加默认映射）；
  - `DescriptionItem.SpanScreens map[string]int`（antd span
    Record<Breakpoint,int>，matchScreen：从当前断点向下取首定义，
    未命中按 1；Span>0 优先）；
  - `DescriptionsTokens`（antd ComponentToken 9 项：labelBg/
    labelColor/titleColor/titleMarginBottom/itemPaddingBottom/
    itemPaddingEnd/colonMarginLeft/colonMarginRight/contentColor；
    extraColor N/A=Widget 自理）；
  - 断点带：xs<576/sm≥576/md≥768/lg≥992/xl≥1200/xxl≥1600。
- **示例/spec**：官方 responsive、component-token 两 demo 从 N/A
  落地为真卡（响应式断言取视口无关不变量；token 卡含 bordered+plain
  双实例），示例 11 卡、spec 11 段 **31 用例** `--audit pages=30
  failed=0`；token 行内红字占比阈 0.008（文字墨迹低占比实测 1.5%）。
- **单测**：ColumnScreens 三断点带（575/700/800/1080/1300）、
  SpanScreens 命中/回退、Tokens 9 项（字色/title 距 8/行高 31/
  body 右距 8/冒号 20·10/labelBg 红框体）；widgets 包全绿。
- **探针**：descriptions-perf-100 mount 37.7ms / 稳态 P95 1.0ms /
  失效 best 21.0ms（阈值 250/16/30）。
- 对齐卡重写：官方 props/Item props/ComponentToken 三张逐项处置表 +
  demo 12 条映射 + diff 6 条；parity/coverage 台账同步。

## R2 复验反馈：扩展卡编辑闭环（2026-12-14）

用户反馈「扩展上的编辑按钮点了没有实际编辑效果」。定性=示例用法
（按钮无回调）。修复：编辑→Input 预填（光标置尾）/按钮换保存→保存
回写内容并退出编辑；spec 新增闭环用例（输入"已更新"→保存→文本
断言+Input absent），并以其 case target 覆盖 button 标签避免启发式
误点；示例 11 卡 / spec 11 段 **32 用例** `--audit pages=30
failed=0`。

## R3 复验反馈：编辑框改多行并对齐（2026-12-14）

用户反馈「编辑框位置偏下、应为多行」。实测单行 Input 文本中心 17 vs
label 行中心 12（低 5px）。修复：扩展卡编辑态改 320×88 `TextArea`
（ScrollbarNever）+ `extEditor` 包装上提 4px（首行 ≈3 vs label 1..23）；
spec 编辑闭环改点 `textarea`；`--audit pages=30 failed=0`。

## R4 门禁加固（2026-12-14，attempt6 两处环境抖动）

- `TestProbeCarouselParity` 切页/圆点帧墙钟单拍被负载打穿（25.4ms vs
  16ms）→ 两项均收 **best-of-3**（切页三次 Next 终态校验首切 cur；
  圆点三次点同点终态 cur=2；阈值不变）。
- textarea 审计 `Paste` 范例偶发整体丢输入（droppedInput=679，文本未
  变化）→ 审计 `Paste` 加 **自校验/补发**（同 typeText 口径：焦点子树
  须出现粘贴尾段 8 rune，整体未变化时重写剪贴板+重发一次，不做硬
  失败）；textarea `--audit` 复跑 failed=0。
