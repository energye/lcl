# 布局协议单遍化（desired/place 两阶段重构）· 引擎开发计划

> 状态：T0–T8 完成；**T9 完成**（`wg-gate run` PASS tree=d7cc0738、
> audits=110/110、0 FAIL/TIMEOUT；门禁还暴露并修复了文本掩版生命周期
> 潜伏缺陷 CLOSED-13）。任务 CLOSED；lcl+docs 两仓待授权提交。
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主文件：`wg/scene/layout.go`（Layout / desiredSize / placeChildren /
> desiredFlex / placeFlex / desiredStack / placeStackLike / desiredScroll /
> fillWidthCons / childConstraints）、`wg/scene/node.go`（Constraints、
> fixedW/fixedH、ratio、min/max、fillWidth）、`wg/scene/constraints.go`
>
> 关联：`wg/container.go`（帧泵/伤害/层缓存）、`wg/ui/widget.go`
> （AfterLayout/Scroll 作用域）、`wg/widgets/basic.go`（Scroll/固定层/blit）、
> `wg/examples/layout/`（stress 窗）、`wg/cmd/wg-diag`（layout 矩阵）、
> `docs/wg-engine/02-ARCHITECTURE.md`、`06-COMPONENT-TEST-SPEC.md` §6A、
> `alignment-cards/calendar.md`「布局协议与性能」。
>
> 背景任务：`wg/tasks/calendar-antd-parity/`（已 CLOSED；其性能段记录了
> 本缺陷的实测与组件侧临时规避——Calendar 定宽路径——本任务修协议根因）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/scene/layout.go` 全文（协议核心）；
3. `wg/scene/node.go` 的 Constraints/fixedW/ratio/fillWidth 与 `Layout` 入口；
4. `wg/container.go` FrameOnce（重建→布局→伤害→重录/呈现 的分段）；
5. `wg/tasks/calendar-antd-parity/progress.md`「真窗卡顿修复」节
   （680 万次/帧实测与分桶数据）；
6. `docs/wg-engine/alignment-cards/calendar.md`「布局协议与性能」。

### 缺陷定性（已实测，2026-12-09）

引擎布局=「先量后排」两阶段，每节点只缓存最后一次约束：

- `Layout(c)`：`desiredSize(c)` 用松约束（0..max）量出自身尺寸 →
  `placeChildren()` 用最终尺寸重新给子节点约束并**重排**。
- 三种"二次约束"制造者：`fillWidthCons`（fillWidth 子从松测改为钉宽）、
  `placeFlex ③`（权重子 desired 被跳过、place 才按份额排）、
  `placeFlex ⑤`（CrossStretch 再排一次）；另有 shrink-to-fit 父的
  "约束 max ≠ 最终尺寸"差异。
- 交替约束使单入口缓存（lastConstraints）失效：子树整棵重算；嵌套
  每层翻倍，路径深度 k ≈ 2^k 倍工作量。
- 实测（doc 日历页 1080×1100，1512 节点）：**单次点选帧 6,809,784 次
  布局计算**；byKind：Box 1.86M / Text 2.52M / Flex 2.42M。fillWidth
  链：舞台→行→日历 root→header/body→行→盒→内层→值行 ≈ 12 层；
  200 节点/日历的内部链 ~6 层 ≈ 64×（单实例布局 ~1.2ms 佐证）。
- 后果：点选 440–460ms、最大化 618ms；任意含深层 fillWidth 的整页
  重建都按指数付费（其它页无整页重建交互所以不显性）。
- 临时规避（已完成，不在本任务回退）：`doc.StageWidth` + Calendar
  `Width>0` 全子树定宽；`Width<=0` 填充路径仍走旧协议（慢）。

### 验收目标（一句话）

同一页面（含深层 fillWidth 链）布局计算次数从 **指数** 降到
**O(节点数)**（≤2×nodes/帧），行为与现状逐像素一致，110 窗审计不变。

---

## 1. 设计决策（先冻结再实现）

- **D1 预测式单遍 + place 收敛**（T5 定稿，取代"place 纯定位"）：
  容器在 desired 阶段**在可预判处提前使用最终约束**（宽确定的 fillWidth
  钉紧、横向权重份额、确定交叉的拉伸、Scroll 内容/视口、终宽补钉），使
  后续 place 的收敛重排全部命中缓存——嵌套 fillWidth/flex 链因此保持每
  节点 ≤1 次（指数重排根因消除）。**不可预判处**（shrink-to-fit 系链、
  auto 交叉拉伸、auto 宽 fillWidth、文本终宽换行）保留旧 place 的收敛
  重排（有界旧成本），以像素平价（A/B diff=0）为先。T5 实证：预测无法
  覆盖全部旧语义，保留 place 收敛是逐像素等价的完备路径；性能合约收敛
  为"可预判链 1×、通用页旧成本（毫秒级）"。
- **D2 确定性宽度传播**（fillWidth 的闭合条件；T5 oracle 修订）：
  - 宽确定 ⟺ 入约束宽 tight（MinW==MaxW 有限）∨ 自身 fixedW；fillWidth
    的继承路径表现为父级已把本节点宽钉紧（入约束紧）。
  - 宽确定 → fillWidth 子以 tight=CW 单遍排定。
  - 宽不定（auto/shrink-to-fit 父）→ fillWidth 子先按 auto 参与内容测量；
    父终宽落定后，若内宽 Wc ∈ (0, ∞)，fillWidth 子按 tight=Wc 补钉一次
    （CSS 百分比对已定包含块宽度的解析；有界第二段 ≤2 次/子；Wc=0/无界
    不钉）。T5 A/B oracle 实证：不补钉会让 Width<=0 日历等填充兜底链的
    内部子树塌成 0 宽（可见回归）；补钉后交互序列逐字节 diff=0。
  - 高度不做确定性传播（fillWidth 仅钉宽；auto 高照旧由内容汇总）。
- **D3 flex 权重的主轴闭合**：
  - 主轴确定（tight/fixed/CW 确定）→ 单遍内按现有 placeFlex 公式分配
    份额（`unit=(main-used)/totalFlex`，FlexTight/Loose 语义不变）；
  - 主轴不定（如纵向 auto 高）→ 自由空间按 0 处理（与现状结果一致：
    现状 place 的 share 亦为 0），由 oracle 逐窗确认；
  - 权重子只排一次，desired 阶段即用份额约束。
- **D4 CrossStretch**：交叉确定 → 子交叉 tight（同现状 place ⑤ 结果）；
  交叉不定 → 子自然尺寸；一次排定，无二次 Layout。
- **D5 文本/图元**：文本布局只依赖最大可用宽（换行/右对齐填充），
  单遍下 desired 即最终；ratio 节点按 tight 判定维持现语义。
- **D6 缓存与诊断**：布局缓存保留（跨帧复用，键=约束）；新增**布局
  计数诊断**（wg-diag layout 输出 layoutCompute / nodes / per-kind），
  单帧比值作为门禁指标（stress 窗 ≤2×nodes）。
- **D7 A/B 迁移**：环境开关 `WG_LAYOUT_TWOPASS=1` 强制旧协议（迁移期）；
  新协议为默认。oracle：同一窗口/同一状态开关两路径逐像素 diff=0。
  全绿后删除旧路径与开关（D8），不留双轨。
- **D8 删除旧路径**是本任务的完成定义之一（禁止永久开关）。
- **D9 兼容设施**：Scroll（视口/内容/固定层/blit 契约）、AfterLayout
  钩子（Affix 结算）、overlay 锚点、命中/焦点、伤害/层缓存语义不变；
  Scroll 的 desired/place 同法单遍化（内容按内容宽、视口按视口宽）。
- **D10 组件侧临时规避保留**：Calendar 定宽路径（StageWidth）不回收
  （宿主给宽仍是好实践）；但引擎修复后 `Width<=0` 填充路径须与定宽
  路径**同阶**可用（验收项）。
- **D11 范围**：只改布局协议与其必要适配；不做增量布局（局部子树
  重建）、不改动画/绘制/合成管线。

### 语义矩阵（场景 × 期望）

| 场景 | 现状 | 单遍目标 | 验证 |
|---|---|---|---|
| 深层 fillWidth 链（CW 确定） | 指数重排 | 每节点 1 次 | 计数+像素 |
| fillWidth 在 auto 宽父级 | 先 intrinsic 后钉父终宽 | auto 参与测量 + **终宽补钉一次**（CSS 语义，≤2×） | 计数+像素 |
| fillWidth 在紧约束父级 | 2 次 | 1 次（tight=CW） | 计数+像素 |
| 横向行内权重子（行宽确定） | 2 次 | 1 次（份额先算） | 像素 |
| 纵向 flex 权重子（高 auto） | 2 次（share=0） | 1 次（share=0） | oracle |
| CrossStretch 子 | 3 次 | 1 次 | 像素 |
| 文本换行/右对齐填充 | not 二段（依赖 max） | 不变 | golden |
| ratio 节点 | tight 判定 | 不变 | 单测 |
| Scroll 内容/视口/固定层/blit | 两阶段 | 单遍等价 | 像素+滚动 oracle |
| 100 实例批量页 | 见 §6A | 计数线性 | probe |

**补充场景（T1 定稿新增）**

| 场景 | 现状 | 单遍目标 | 验证 |
|---|---|---|---|
| shrink-to-fit 父（约束 max ≠ 最终尺寸） | 子按入 max 测一遍、按最终尺寸再整棵重排 | 子只按入 max 布局一次；父尺寸由内容汇总，不回写子约束 | 计数+oracle |
| auto 高横向行内 CrossStretch 子 | 依内容定高后二次拉伸到行高 | 不拉伸（交叉不定 → 自然尺寸，D4） | 逐窗 oracle（16 处用法） |
| maxW 钳制的 auto 父内 fillWidth 子 | 钉到钳后终宽 | 按钳后终宽补钉（CSS 语义，同旧行为） | 计数+oracle |
| Grid 单元格行高拉伸 | measure 后再 tight 重排（2 次） | **保留两段**（行高依赖内容，CSS 亦为 intrinsic+layout 两段）；计为有界第二段，恒 ≤2 次/格 | 像素 + 计数预算 |
| Scroll 无界轴（视口轴无界） | 用上次布局的 contentSize（跨帧陈旧） | 本帧按内容定视口（desired 即布置内容） | oracle（OPEN-07） |
| Box/Stack 定位子（keepSize=false） | desired 跳过、place 铺满重排 | 自身尺寸算定后一次 tight 铺满（1 次） | 像素 |
| Wrap 内 fillWidth 子 | place 钉宽重排（2 次） | 宽确定一次钉；宽不定按**最终行宽**补钉并重建分行（≤2 次） | 像素 |
| 隐藏子 | Box/Stack/单子/Scroll 仍布局、Flex/Grid/Wrap 跳过 | **保持现状不变**（避免可见性切换的几何漂移） | 单测 |

### 约束收敛表（T1 定稿）

**确定性前提**（每节点、布局前可判，不依赖子内容结果）：

- **W+（宽确定）**：`c.IsTightWidth()` ∨ `isSet(fixedW)` ∨（自身 fillWidth ∧ 父内容框宽定）。
- **H+（高确定）**：`c.IsTightHeight()` ∨ `isSet(fixedH)`（无 fillHeight）。
- **主轴定**：横向 = W+；纵向 = H+。**交叉定**：横向 = H+；纵向 = W+。
- W+/H+ 时内容框 `inner = 最终尺寸 − padding` 可直接推出；否则子约束上界取
  入约束 `Max − padding`（可 Inf），不做内容回写。
- min/max/ratio 不参与确定性判定（ratio 收口语义不变；组件面无 min/max 用法，
  见 OPEN-05）。

| 容器 | 子类别 | 子约束（desired 即最终，一次给全） | 次数 |
|---|---|---|---|
| Text（叶） | — | target = MaxWidth>0 ? MaxWidth : 有界 MaxW；按 target 排版一次（LayoutW 缓存） | 1 |
| Path/Image/Empty/CustomPaint | — | 无子（自身尺寸由 spec/fixed 定） | 1 |
| Box/Stack | 普通子 | `Loose(inner)`：W+ → 0..inner.W；W− → 0..(MaxW−pad)；高同理 | 1 |
| Box/Stack | fillWidth 子 | W+ → 宽 tight = inner.W（width:100% 不扣 margin）；W− → 先 auto 测量，父终宽落定后按 tight=终宽内宽补钉一次（≤2） | ≤2 |
| Box/Stack | 定位子（keepSize=false） | 最终 inner 紧约束 `Tight(inner)`（自身尺寸先由非定位子/约束算定；定位子不参与尺寸） | 1 |
| Box/Stack | 定位子（keepSize=true） | `Unbounded()` | 1 |
| Flex 非权重子 | 普通 | 横向 `(0..Inf, 0..inner.H)`；纵向 `(0..inner.W, 0..Inf)`；交叉取 inner（交叉定=最终，否则入 Max−pad） | 1 |
| Flex 非权重子 | fillWidth | 同 Box 规则（W+ 钉；W− 终宽补钉一次） | ≤2 |
| Flex 权重子 | 主轴定 | `share=max(0, unit*flex−margin)`，`unit=(main−used)/totalFlex`；Tight `(share..share)`、Loose `(0..share)`；交叉同上 | 1 |
| Flex 权重子 | 主轴不定 | share=0（与现状 place 的 free=0 结果一致）；交叉同上 | 1 |
| Flex CrossStretch | 交叉定且子无显式交叉尺寸 | 交叉 tight = inner.cross − margin（与权重约束合并同一次） | 1 |
| Flex CrossStretch | 交叉不定 | 不拉伸（子自然交叉尺寸） | 1 |
| Wrap 子 | 普通 | `Unbounded()`（max-content；行判决用同一结果，定位不 Layout） | 1 |
| Wrap 子 | fillWidth | W+ → 宽 tight = inner.W；W− → 先 auto 测量，父终宽落定后按 tight=终宽补钉并重建分行（≤2） | ≤2 |
| Wrap | —— | 定位按最终主轴宽重建分行（读已测尺寸，不 Layout） | 0 |
| Grid 子 | 单元格 | 父宽有界：w = span 列宽，测 `(0..w, 0..Inf)`，行高=max，最终 `Tight(w, rowH)`；父宽无界：先 Unbounded 测内容定 cellW 再同法 | **2（唯一例外）** |
| Scroll 内容子 | 视口轴有界 | 纵向 `(inner.W 紧, 0..Inf)`；横向 `(0..Inf, inner.H 紧)` | 1 |
| Scroll 内容子 | 视口轴无界 | 该轴 `Unbounded()`（内容尺寸即视口尺寸，OPEN-07） | 1 |
| Scroll | —— | place 只 clamp 偏移 + 写 offset | 0 |
| Clip/Surface 子 | — | `Loose(inner)` | 1 |
| Transform/Opacity/Effect 子 | — | `Tight(inner)`（不改布局尺寸） | 1 |
| 所有容器 | 隐藏子 | 保持现状：Box/Stack/单子/Scroll 仍布局 1 次，Flex/Grid/Wrap 跳过 | ≤1 |
| 所有容器 | placeChildren | 只写 offset，**不再调用子 Layout** | 0 |

### 不变量（T1 定稿）

1. **单次传递（可预判链）**：fill/权重/拉伸等可预判链单帧每节点 ≤1 次
   （缓存命中除外）；收敛段只对"约束实际变化"的节点补排一次（旧成本，
   OPEN-12），且预测已命中的约束一律零计算。
2. **收敛约束+定位**：place 阶段只允许给一套**收敛最终约束**并定位；
   desired 与 place 的约束在可预判处必须一致（保证命中）；禁止其他位置
   出现第二套子约束。
3. **帧预算**：可预判链 `computes ≤ 2×nodes`（scene 单测 + stress/Calendar
   探针）；通用页按旧成本运行，以实测毫秒级与 A/B diff=0 为准。
   任何"预测本应命中却未命中"的重复计算视为协议违反。
4. **约束收敛**：子约束只依赖父入约束 + 自身 fixedW/H、fillWidth、flex 属性，
   不依赖子内容结果（Grid 行高与 fillWidth 终宽补钉为设计序例外，均 ≤2 段）。
5. **缓存语义不变**：键=约束（lastConstraints），跨帧复用；needsLayout /
   layoutBoundary / MarkNeedsPaint 不冒泡布局脏的纪律不变。
6. **契约不变**（D9）：Scroll 视口/内容/固定层/blit、AfterLayout 钩子、overlay
   锚点、命中、焦点、伤害与层缓存语义保持；place 改为纯定位后 Scroll 的内容
   布局移入 desired，contentSize 仍在布局内记录（时机语义不变）。
7. **文本与 Wrap**：文本按其 target 宽排版一次；Wrap 子按 max-content 测一次，
   行判决与定位复用测量结果。

**T2 实现形态**：`Layout(c)` = 缓存检查 → 各 kind 的 `layoutNode(c)`（内部：
按上表给子约束 → 得内容尺寸 → `finishBox + Constrain` 定自身尺寸 → 纯定位 →
置 laidOut/清 needsLayout）；原 `desiredSize/placeChildren` 双阶段删除
（A/B 期保留旧实现于 WG_LAYOUT_TWOPASS 分支，T7 删）。

---

## 2. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | progress.md、布局计数诊断、基线存档 |
| T1 | P0 | 协议设计与场景矩阵 | T0 | 本文件 §1 定稿、约束收敛表 |
| T2 | P0 | 核心单遍化：Layout/desired/place（Flex/Box/Stack/单子类） | T1 | layout.go 重构、scene 单测 |
| T3 | P0 | fillWidth/权重/CrossStretch/ratio/文本语义收口 | T2 | 不定宽回退、语义矩阵全绿 |
| T4 | P0 | Scroll/固定层/blit/AfterLayout 适配 | T2 | Scroll 单遍化、滚动像素 oracle |
| T5 | P0 | A/B oracle 与全窗等价 | T3/T4 | 黄金矩阵、110 窗 audit、A/B diff=0 |
| T6 | P1 | 性能：计数探针 + stress 窗 + Calendar 填充路径对照 | T5 | layout-count 探针、§6A 数值 |
| T7 | P0 | 删除旧路径与开关；diag 常驻检查 | T6 | 单轨协议、wg-diag 新步骤 |
| T8 | P1 | 文档同步 | T7 | 02 架构、06 §6A、对齐卡遗留转正 |
| T9 | P0 | 全量门禁与收口 | 全部 | verify→run→close、audits=110/110 |

---

## 3. 任务详情

### T0 · 规格冻结与基线
- 实现**布局计数诊断**（`wg-diag layout` 增 `--layout-count` 或新步骤）：
  scene 导出计数（build tag 或 SPI，不污染热路径），输出
  computes/nodes/byKind。
- 基线存档（写 progress.md）：
  - Calendar doc 页（1080×1100）：点选帧 computes=6,809,784 / nodes=1512；
    点选 439–460ms、最大化 618ms（旧协议；`WG_LAYOUT_TWOPASS` 建好后复测）。
  - 单日历（700 定宽）：Layout ~1.2ms（内部 fill 链 64× 佐证）。
- `scene` 现有布局测试基线全绿。

### T1 · 协议设计与场景矩阵（已完成，见 §1）
- 把 §1 D1–D11 与语义矩阵写入本文件终稿；补"约束收敛表"：
  每种容器 × 子类型 × 约束类别（tight/loose/不定）× 期望子约束与
  期望布局次数。（定稿：§1「约束收敛表」「不变量」「补充场景」）
- 明确**不变量**：单帧内每节点 Layout 计算 ≤1（缓存命中除外；Grid
  行高拉伸为唯一有界例外 ≤2）；父对子只发一次 Layout（desired 即
  最终）；place 不再 Layout。
- 新增语义边界记 issues.md OPEN-05…09（min/max+fillWidth、auto 高
  CrossStretch、Scroll 无界轴、Grid 两段、Wrap 填充子）。

### T2 · 核心单遍化
1. `Layout`：cache → 单遍 `layoutNode(c)`（desired+place 合并）→ finishBox
   → Constrain；`placeChildren` 变纯定位。
2. `Flex`：一次遍历算子约束（非权重按 D2/D4；权重按 D3 份额）；
   份额依赖的 used 先量非权重子（同帧不重排）；主/交叉游标定位不变。
3. `Box/Stack`：fillWidth 子按 D2；对齐定位不变（placeStackLike 的
   坐标逻辑保留，仅去掉重排）。
4. 单子容器（Clip/Transform/Opacity/Effect/Surface）与 Grid：同法。
5. `Wrap`：保持 max-content 子测量语义（其换行本身依赖测量，允许
   desired 内一次测量 + 定位，不二次）。
- RED 先行：`TestLayoutCountLinear`（深 fill 链 computes ≤2×nodes）、
  原语义测试全绿（golden 尺寸/位置）。

### T3 · 语义收口（已完成：scene/layout_single_test.go 13 例，issues 01/02/03/05/06/07/08/09/11 CLOSED）
- fillWidth 不定宽回退（auto）单测；横向权重份额/纵向 share=0；
  CrossStretch；ratio；文本右对齐填充（desiredText 的 max 依赖）。
- 语义矩阵逐行用例；任何行为差异先按 CSS/Flutter 语义裁定并记录。

### T4 · Scroll/固定层/blit（已完成：placeScroll 纯定位 + 契约回归，issues CLOSED-04）
- `desiredScroll/placeScroll` 单遍化：内容/视口/横竖条约束一次给全；
  滚动帧、固定层（Affix）、blit 契约与像素 oracle 不变。
- `AfterLayout` 钩子（布局落定后、伤害前）语义保持。

### T5 · A/B oracle（已完成：109/109 挂载帧 diff=0、交互帧序 diff=0、110/110 真窗 audit；D1 修订见 §1）
- 场景：calendar（定宽+填充两形态）、form、table、layout stress、
  dbmodeler 等重页；同一状态开关 `WG_LAYOUT_TWOPASS=1`/默认，抓帧
  逐像素 diff=0（含滚动/浮层/固定层）。
- 110 窗 audit 默认协议全绿；scene golden 全量一致。

### T6 · 性能（已完成：examples/layout 新增"深 fill 链压测"卡；探针 layout-single-pass 注册，阈值写死；旧 131,085 次 → 121 次）
- stress 窗（`wg/examples/layout` 新卡）：深 fill 链（≥12 层 × 多实例）
  基线 vs 单遍：布局计数、点选帧、最大化帧（目标：计数 ≤2×nodes；
  点选 ≤8ms、最大化 ≤16ms headless）。
- Calendar 填充路径对照：临时用 Width<=0 形态测点击 ≤ 定宽路径同阶。
- 注册 `wg-gate probe`（layout-count / fill-chain-perf），阈值写死。

### T7 · 删除旧路径
- 移除 `WG_LAYOUT_TWOPASS` 与旧 place 重排代码；wg-diag layout 增加
  "计数/aspect"常驻检查；防回归探针保留。

### T8 · 文档（已完成：03-ENGINE §3 重写、06 §6A.6 新增、calendar 卡遗留转正、05 §6 登记 --layout-count）
- `02-ARCHITECTURE.md`：布局协议章节按单遍重写（含确定性宽度传播、
  不定宽回退、份额规则）；`06 §6A`：新增布局计数指标与阈值；
  `alignment-cards/calendar.md`「遗留」段改为"已由 layout-single-pass
  修复"，并补引擎段落。

### T9 · 全量门禁
- build/vet/checkdeps/test ./wg/...；wg-diag 全矩阵；110 窗 audit；
  四目标交叉编译；全部探针；`wg-gate task verify → run → close`。

---

## 4. 风险与对策

1. **行为漂移**（最大风险）：fillWidth 不定宽、shrink-to-fit 父、文本
   右对齐填充、ratio、Scroll 双轴——用 A/B 像素 oracle + scene golden
   + 110 窗 audit 三层兜底；差异先语义裁定再改。
2. **权重/fl ex 主轴的边界**：纵向 auto 高容器内权重子（现状 share=0）
   必须原样保留；语义矩阵显式覆盖。
3. **Scroll/固定层/blit 联动**：T4 独立成轮 + 滚动像素 oracle（沿用
   scroll-blit 的既有断言集）。
4. **性能回退**：单遍化后跨帧缓存策略不变；计数值入探针防回归。
5. **迁移期风险**：先 A/B 开关默认新路径、旧路径可回切；完成即删双轨，
   不保留永久开关（D8）。

## 5. 命令

```bash
# 聚焦（按轮）
go test ./wg/scene -count=1
go test ./wg/widgets ./wg -count=1
go run ./wg/cmd/wg-diag -layout   # 计数诊断（T0 后）

# oracle（T5）
WG_LAYOUT_TWOPASS=1 go run ./wg/examples/<id> --shot a.png   # 旧
go run ./wg/examples/<id> --shot b.png                       # 新
# 对比脚本沿用 alignment-cards/scroll-blit.md 的逐字节方法

# 收口（T9）
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 明确不做

1. 增量布局（脏子树局部重排）、布局缓存重构以外的渲染优化。
2. 新的布局组件/API（Grid span、Wrap 行为变更等）。
3. CSS 百分比高度语义扩展（height:100% 仍按 fillWidth 的既有语义）。
4. 组件侧回退 Calendar 定宽规避（保留；宿主给宽仍是推荐实践）。

## 7. 交接

- 每轮开始先读本文件 + progress.md 最新一节；
- 发现新语义边界按 OPEN-* 记 issues.md，确认后归入对应 T；
- T2 完成后即可在 Calendar 填充路径上做体感验证（临窗对照，用户复验）。
