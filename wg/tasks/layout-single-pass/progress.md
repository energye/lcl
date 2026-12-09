# 布局协议单遍化 · 进度

## 2026-12-09 · 立项（Calendar 卡顿轮转入）

- 来源：calendar-antd-parity 真窗反馈修复轮定位——点选 440–460ms、
  最大化 618ms 的根因是布局协议在嵌套 fillWidth 链下指数级重排。
- 已有实测证据（归档）：
  - doc 日历页 1080×1100、1512 节点：单次点选帧 **6,809,784** 次布局
    计算（临时计数：Box 1.86M / Text 2.52M / Flex 2.42M / Scroll 1542 /
    Clip 3196），缓存命中 327,092。
  - 分桶：4 日历+Scroll 点选 31–34ms；加卡片壳 226ms；完整 doc 页
    440–460ms（fillWidth 链深 ~12 层）；单日历内部链 ~6 层 ≈64×
    （单实例 Layout ~1.2ms）。
  - 组件侧临时规避（已提交 14616f3 / dbfdac0）：doc.StageWidth 定宽 +
    Calendar Width>0 全子树定宽 → 点选 19–24ms、最大化 33ms。
- 本任务：按 plan.md 以单遍协议（Flutter 语义）修根因；迁移期 A/B
  （WG_LAYOUT_TWOPASS=1），结束删双轨。
- 状态：NEW（未动代码）。

## 2026-12-09 · T0 规格冻结与基线（本轮完成）

### 计数诊断落地（D6 前置）

- `wg/scene/layoutcount.go`：布局计数 SPI（不污染热路径——关闭时每次
  Layout 只多一次原子读）：
  - `SetLayoutCountEnabled(on)` / `ResetLayoutStats()` /
    `LayoutStatsSnapshot() → {Computes, CacheHits, ByKind[KindCount]}`；
  - `Layout()` 内仅计数缓存未命中（computes）与命中（cacheHits），按
    `Kind` 分桶；`LayoutStats.String()` 输出只列非零 byKind。
- `wg-diag --layout-count`（`wg/diag/layoutcount.go`）两个场景：
  - `fill-chain-N`（默认 12 层）：横向行/纵向列/带内距盒/值行四类容器
    循环交替，每层 SetFillWidth，外包舞台 Box（padding 16），叶子为
    固定排版文本——复刻 doc 页"舞台→行→日历填充路径"形态；
  - `matrix/<case>`：diag `--layout` 全部 20 例逐例计数（矩阵成本基线）。
- 示例自检出口：`WG_LAYOUT_COUNT=1` 时 `--selfcheck` 在 FrameOnce 前后
  开关计数，把 `[layout-count] id=… nodes=… surfaces=… computes=…
  cacheHits=… byKind: …` 打到 stderr（stdout 保持纯 JSON 供门禁解析；
  文档页与 app 窗两条路径都接了）。

### 基线数值（本轮实测，同口径可复测）

| 场景 | 节点 | computes | 比值 | 备注 |
|---|---|---|---|---|
| 合成 fill 链 1080×1100（12 层） | 14 | **16,383**（≈2^14−1） | 1170× | cacheHits=0；byKind text=8192 / flex=8190 / box=1；1.05ms —— 指数形态复现（T2 `TestLayoutCountLinear` 的 RED 证据） |
| 布局矩阵 20 例 | 1–5 | 全部 1.0–2.3× | ≤2.3× | 最大 flex-row-equal-weights 2.3×、unbounded-uses-content 1.7×；无指数 |
| Calendar doc 页 1080×1100（现定宽规避形态，mount+首帧） | 1512 | 22,115 | 14.6× | cacheHits=7,299；byKind box=6179 / text=7190 / flex=8626 / stack=36 / scroll=4 / custom-paint=80；nodes=1512 与 calendar 轮存档一致 |
| 旧协议 fill 路径（calendar 轮归档） | 1512 | 6,809,784（点选帧） | ≈4500× | 点选 439–460ms、最大化 618ms、挂载首帧 478ms；A/B（WG_LAYOUT_TWOPASS）建好后复测 |
| 单日历 700 定宽（calendar 轮 §6A 归档） | — | — | — | Layout ≈1.2ms（内部 fill 链 ~6 层 ≈64× 佐证） |

### 基线回归

- `go test ./wg/scene -count=1` 全绿（1.86s）。
- `wg-diag --layout` 20 组 failed=0（26.5ms）。
- gofmt / go vet（改动包）干净；`go build ./wg/...` 通过。

### 复测配方（后续轮次沿用）

```bash
go test ./wg/scene -count=1
go run ./wg/cmd/wg-diag --layout-count
WG_LAYOUT_COUNT=1 go run ./wg/examples/calendar --selfcheck \
  --width=1080 --height=1100    # 文档页默认即 1080×1100
```

- 下一轮 T1：§1 D1–D11 与语义矩阵终稿 + 约束收敛表。

## 2026-12-09 · T1 协议定稿（本轮完成）

- 产出：plan.md §1 定稿——「约束收敛表」（容器 × 子类别 × 单遍子约束 ×
  次数）、「不变量」7 条、「补充场景」8 行；D1–D11 维持冻结。
- 定稿要点（相对立项稿的收敛）：
  - 确定性前提 W+/H+ 定义：紧约束 ∨ fixedW/H ∨（fillWidth ∧ 父内容框
    宽定）；min/max/ratio 不参与（组件面无 min/max 用法）。
  - place 纯定位：定位子改在结算自身尺寸后一次紧铺（keepSize 者
    Unbounded）；所有容器 place 不再调用子 Layout。
  - 逐容器子约束表：Box/Stack（普通/fillWidth/定位子）、Flex（非权重/
    权重份额/CrossStretch 合并）、Wrap（max-content + fillWidth 独占行，
    place 复用已测尺寸）、Scroll（内容移入 desired；无界轴按内容）、
    单子容器（Loose/Tight）。隐藏子行为保持现状不改。
  - **Grid 为唯一有界例外**：行高依赖内容，保留"测量 → tight 行高"两段
    （CSS grid 同为 intrinsic+layout 分段），恒 ≤2 次/格；单测全局断言
    computes ≤2×nodes。
  - 新语义边界入 issues.md：OPEN-05（maxW 钳制+fillWidth 按 auto）、
    OPEN-06（交叉不定 CrossStretch 不拉伸，16 处用法待 oracle）、
    OPEN-07（Scroll 无界轴用本帧内容尺寸）、OPEN-08（Grid 两段）、
    OPEN-09（Wrap 填充子 desired 钉宽）。
- 代码未变（本轮纯设计）；T0 计数诊断与基线不变，scene 基线仍全绿。
- 下一轮 T2：Layout/layoutNode 单遍重构（Flex/Box/Stack/单子类），
  RED 先行 TestLayoutCountLinear（fill-chain ≤2×nodes）。

## 2026-12-09 · T2 核心单遍化（本轮完成）

### 实现

- `Layout` 单遍分派：默认走 `layoutNode`（新文件 `wg/scene/layout_single.go`）；
  `WG_LAYOUT_TWOPASS=1` 回切旧两阶段实现（A/B 用，T7 删除）。
- 全容器单遍：Box/Stack（Box 定位子沿用旧"参与内容测量 + 最终紧铺"
  语义；Stack 跳过）、Flex（非权重先排 → 份额一次算出 → CrossStretch
  与权重约束合并）、Wrap（max-content 一次测量，定位复用尺寸）、
  Grid（测量 + 旧 placeGrid 行高拉伸段）、Scroll（内容移入布局阶段，
  视口定宽优先）、单子容器（Clip/Surface 松、Transform/Opacity/Effect
  紧）。确定性判定 `widthDefinite/heightDefinite` + `definiteWidth/Height`。
- RED→GREEN：`TestLayoutCountLinear`（深 fill 链 computes ≤2×nodes）；
  `WG_LAYOUT_TWOPASS=1` 下显式 Skip（旧路径指数是预期）。

### 数值（T2 收口实测）

| 项 | 旧协议（TWOPASS=1） | 单遍（默认） |
|---|---|---|
| fill-chain-12（14 节点） | 16,383（1170×） | **14（1.0×）** |
| diag 布局矩阵 20 例 | 1.0–2.3× | 全部 **1.0×** |
| Calendar doc 页 1080×1100（1512 节点，mount+首帧） | 22,115（14.6×），cacheHits 7,299 | **1,529（1.01×）**，cacheHits 0 |

- 日历页单遍 byKind：box=424 / text=298 / flex=779 / stack=8 / scroll=3 /
  custom-paint=17（= 可见节点每节点恰一次）。
  （T5 修订：settle 定稿后该页按旧成本 22,115 次运行——像素平价的代价；
  fill-chain-12 复测 24 次。见 T5 节。）

### 回归与语义修正（迭代中发现并修复）

1. **Box 定位子参与内容**：desiredBox 将定位子计入内容尺寸（Stack 跳过）
   ——Collapse 面板壳与滚动条样式依赖此语义；单遍按 kind 区分，Box 定位子
   保持"松测内容 + 最终紧铺"两段（与旧同数，≤2 例外）。
2. **Scroll 视口定宽优先**：widgets.Scroll 的 view 是 keepSize 定位子
   （Unbounded 约束），fixedW 定宽必须优先于入约束；修复前内容按自然宽
   排、右侧条带白块（scroll-blit 逐像素门禁暴露）。同时无界轴弃用跨帧
   contentSize（OPEN-07 落地）。
3. **语义清理（记 OPEN-10）**：横向 Flex+CrossStretch 下 fillWidth 子
   保留钉宽（旧 place ⑤ 重排会丢钉宽）；Wrap 内 fillWidth 子钉可用内容宽
   （旧钉最终宽）。无已知组件依赖，T5 A/B oracle 覆盖。
4. **原语义测试全绿**：`go test ./wg/scene ./wg/widgets ./wg`（新旧两路径
   各跑一遍）；`go test ./wg/...` 全通过（含 72 窗 headless selfcheck 门禁）。

- 下一轮 T3：fillWidth 不定宽回退、权重/CrossStretch/ratio/文本语义矩阵
  逐行用例（含 OPEN-01/02/05/06/09 的语义裁定与审计）。

## 2026-12-09 · T3 语义收口（本轮完成）

- 新增 `wg/scene/layout_single_test.go`：语义矩阵逐行用例 13 条。语义
  变化项在 `WG_LAYOUT_TWOPASS=1`（旧协议对照）下显式 Skip；两协议一致的
  行为断言双端复用，单遍专属的"恰等 1×nodes"计数只在默认协议断言。
- 覆盖行（plan §1 矩阵 + 补充场景）：
  - fillWidth auto 父级回退（OPEN-01）/ maxW 钳制按 auto（OPEN-05）
  - 横向权重份额（gap 参与、位置、1×）/ 纵向 weight share=0（OPEN-02）
  - CrossStretch 交叉确定一次拉伸（1×）/ 交叉不定自然尺寸（OPEN-06）
  - 文本按 target 填充（右对齐填充依赖）/ 显式 MaxWidth 优先 / ratio 两向
  - Wrap 填充子独占整行（OPEN-09，1×）/ Scroll 无界轴本帧内容（OPEN-07）
  - Box 含定位子、Stack 跳过、keepSize 两态（OPEN-11）
  - shrink-to-fit 单遍计数（2 节点 == 2 次；旧协议 3 次）
  - Grid 行高拉伸（唯一第二段；容器固有高度沿用旧口径=各子高之和）
- issues.md 收敛：01/02/03/05/06/07/08/09/11 → CLOSED（各附锁定用例）；
  OPEN-04 留 T4（Scroll 固定层/blit），OPEN-10（语义差异 A/B 像素 oracle）
  留 T5。
- 回归：`go test ./wg/scene` 新旧两路径全绿；vet/gofmt 干净。T3 为纯测试
  与台账收敛，引擎代码无改动。
- 下一轮 T4：Scroll/固定层/blit/AfterLayout 适配与滚动像素 oracle。

## 2026-12-09 · T4 Scroll/固定层/blit 适配（本轮完成）

- `placeScroll` 单遍语义落地：内容已由 `layoutScrollSingle` 在布局阶段按
  最终约束排定，`SetScrollOffset` 路径改为**纯定位**——不再调用子 Layout
  （高频滚轮/拖条零布局计算），量程用 `contentExtent` 即时刷新（固定尺寸
  内容增长立即按新量程钳制）。旧协议（TWOPASS）保留原测量实现。
- 契约保持（滚动帧/固定层/blit 不变）：
  - `go test ./wg -run Scroll`：blit 与全量重画逐像素等价 ×3 组（纵向/
    横向/拖动态）全绿；
  - `go test ./wg/widgets -run "Scroll|Affix"` 全绿（固定层结算钩子
    AfterLayout 语义未变）；
  - diag `--hit --layers --layout` 矩阵 failed=0（含 SetScrollOffset
    交互路径的命中/层缓存断言）。
- 新增用例：`TestSemScrollPlacePurePosition`（SetScrollOffset 0 次计算、
  量程即时刷新、固定尺寸增长钳制）、`TestSemScrollSinglePassCounts`
  （Scroll 子树每节点恰算一次）。
- issues.md：OPEN-04 → CLOSED；剩余 OPEN-10（语义差异 A/B 像素 oracle）
  归 T5。
- 回归：`go test ./wg/scene ./wg/widgets ./wg` 新旧两路径全绿；gofmt/vet
  干净。
- 下一轮 T5：A/B oracle 与全窗等价（黄金矩阵、110 窗 audit、diff=0）。

## 2026-12-09 · T5 A/B oracle 与全窗等价（本轮完成）

### 关键发现与协议定稿（D1 修订：预测式 desired + place 收敛）

- A/B 逐字节 oracle 首跑（39 窗差异）暴露：单纯"place 纯定位"无法复刻旧
  协议的**最终约束效应**——文本按终宽换行/填充、shrink-to-fit 系的收敛
  重排、CrossStretch 终态、build 期预测量（滚动条滑块比例）都依赖旧
  place 的二次约束。这些差异是可见的（Collapse 面板不拉伸、Width=0 日历
  内部塌成 0 宽、doc 页文本高度差导致整页错位）。
- 定稿 D1：**预测式 desired + place 收敛**。desired 在可预判处提前使用
  最终约束（宽定 fillWidth 钉、横向份额、紧交叉拉伸、Scroll 内容、终宽
  补钉），使 place 的收敛重排全部命中缓存——fill/权重链大幅收敛；不可
  预判处（shrink 链、auto 交叉拉伸、文本终宽换行）按旧成本收敛（像素
  平价的代价，OPEN-12），且预测约束必须严格等于旧 desired+可证明命中的
  钉子（不得用 definite 收紧普通子，否则尺寸预测量与旧不一致——
  breadcrumb/affix 滑块案例）。
- 诊断设施：launcher selfcheck 增加 `WG_DUMP_BACKING`（合成缓冲裸像素）
  与 `WG_DUMP_GEOM`（场景树几何）两个环境钩子；三窗含墙钟相位自旋
  （Icon/Spin 的 `Icon{Spin:true}`）加 `WG_FREEZE_SPIN=1` 相位冻结开关，
  使 A/B 逐字节可比（同协议重跑本就不确定，实证 3 窗）。

### 证据

- **110 窗 headless 挂载帧 A/B 逐字节**（`WG_FREEZE_SPIN=1`，默认 vs
  `WG_LAYOUT_TWOPASS=1`）：total=110，**diffs=0**（109 个文档/应用窗逐
  字节一致；multi-window 为自定义 selfcheck 无挂载帧 dump，以审计生命周期
  覆盖）。
- **39 窗几何对比**（首轮差异集合）：最终 38 窗全同；flex 窗仅一个 0 宽
  隐形文本节点的 LayoutW/行高缓存标记差异（尺寸 0，不产生像素）。
- **交互态 A/B**（滚动 ×3 + 定宽/填充日历点选重建 + Select 浮层开选，
  含 14 帧/态动画沉降）：8 帧序列逐字节 **diff=0**（`wg/tasks` 临时探针，
  已清理）。
- **110 窗真窗 audit（默认单遍协议）**：`--audit` 全量串行实测
  **pass=110 / total=110，fail=0，timeout=0**（multi-window 生命周期
  EXIT=0 计入；其余读 `.shots/audit/<id>/report.json` 退出码 = 失败数）。
- scene golden/单测：`go test ./wg/scene` 新旧两路径全绿；`go test
  ./wg/widgets ./wg` 全绿（自旋冻结钩子加入后复跑）。diag
  `--layout/--hit/--layers` failed=0。

### 性能（settle 架构后复测）

- fill-chain-12：computes=**24**（1.7×，cacheHits=21；≤2×nodes 预算内）。
  T2 时的 14 次是"place 纯定位"版本，settle 定稿后为像素平价让出 10 次
  补排；对比旧协议 16,383 次（1170×）仍是数量级收敛。
- Calendar doc 页（定宽形态）：computes=22,115 / 1512 节点（与旧协议同
  成本——doc 骨架的 fixedW 边界让紧约束链断开，settle 走旧路径；挂载
  selfcheck 实测毫秒级，符合 OPEN-12 的通用页口径）。
- Calendar `Width<=0` 填充路径（原 6.8M 病灶）与 stress 窗的对照归 T6
  探针立项测量。

- 下一轮 T6：stress 窗新卡 + §6A 布局计数探针（layout-count 入
  wg-gate probe），Calendar 填充路径对照。

## 2026-12-09 · T6 性能探针与 stress 窗（本轮完成）

- 示例新增：`wg/examples/layout` 第二卡「深 fill 链压测」——4 实例 ×
  12 层 fillWidth 嵌套（历史指数重排形态）+「点选整页重建」按钮
  （锚 `layout-stress` / `layout-stress-stage` / `layout-stress-btn`）；
  spec 增 2 用例（森林结构 4 实例/宽 210；点选重建后文案与结构保持），
  `--audit` pages=2 failed=0，selfcheck nodes=160 degraded=0。
- 新探针 `layout-single-pass`（gateprobe；已注册 wg/gate.probes.json 与
  task.json，阈值写死）：
  - `TestProbeLayoutFillChainStress`：挂载帧/点选帧布局计数 ≤2×nodes；
    点选重建帧 best-of-5 ≤8ms；最大化帧 best-of-2 ≤16ms；挂载首帧 ≤80ms。
  - `TestProbeLayoutCalendarFillPath`：Calendar `Width=0` 填充路径与定宽
    路径点选帧同阶（≤2×定宽+2ms，且各自 ≤16ms）。
- 实测（本机 headless 1080×1100）：

  | 项 | 旧协议（TWOPASS） | 单遍（默认） |
  |---|---|---|
  | 压测页挂载帧布局计数 | 131,085 / 66 节点（≈1986×） | **121 / 67（1.8×）** |
  | 点选重建帧 | （旧协议挂载即指数超限） | **1.51ms**（阈值 8ms） |
  | 最大化帧 | — | **2.00ms**（阈值 16ms） |
  | Calendar 点选 fixed / fill | 1.63ms / 3.70ms（2.3×） | **1.56ms / 1.55ms（1.0×）** |

  - 单遍 byKind（压测页挂载帧）：box=11 text=13 stack=2 flex=93。
- 回归：`go test ./wg/examples/gates` 全枚举 selfcheck 绿（110 窗构建+
  出帧 289.7s）；`go test -tags gateprobe ./wg/internal/gate/probes -run
  ^TestProbeLayout` 默认协议全 PASS。
- 下一轮 T7：删除 `WG_LAYOUT_TWOPASS` 与旧 desired 路径（place 收敛段
  保留——它是像素平价的组成部分）；wg-diag 计数常驻检查。

## 2026-12-09 · T7 删除旧路径与开关（本轮完成）

- 删除 `WG_LAYOUT_TWOPASS` 开关与旧两阶段分派（D8 达成，双轨彻底移除）：
  - `Layout` 直接走 `layoutNode`（预测式 desired + place 收敛）；
  - 移除仅旧路径使用的 `desiredSize`/`placeChildren`/`desiredBox`/
    `desiredStack`/`desiredFlex`/`desiredScroll`；保留仍被新路径使用的
    `desiredText/Path/Image/Single/Wrap/Grid` 与全部 place 收敛段
    （`placeStackLike/placeFlex/placeWrap/placeGrid/placeSingle`）；
  - `placeScroll` 收敛为纯定位（删旧"无限约束测内容"分支）。
- `wg-diag --layout-count` 转**常驻门禁**：任何场景 computes > 2×nodes
  即非零退出（协议不变量 3）。首跑即抓到 `flex-row-equal-weights` 2.3×
  超预算——预测把 placeFlex ⑤ 拉伸提前，与 ①/③ 的松交叉约束不同键、
  反而多排一次；修正为"拉伸全部交给收敛段"后回到 1.5–1.7×（fill 链
  24/14=1.7×，矩阵全部 ≤2×）。
- 测试同步：`skipIfTwoPass`/`layoutTwoPass` 全部移除，单遍语义断言无
  条件执行；`TestLayoutCountLinear` 常驻。
- 回归：`go test ./wg/scene ./wg/widgets ./wg` 全绿；gateprobe 两测试
  PASS（mount 4.3ms / click 1.3ms / maximize 1.0ms；calendar fixed 1.60
  vs fill 1.06）；diag `--layout/--hit/--layers` failed=0；
  `wg-diag --layout-count` exit=0；layout 窗真审计 failed=0。
- A/B 迁移证据存档见 T5（109/109 窗逐字节 diff=0、110/110 audit）。
- 下一轮 T8：文档同步（02 架构布局协议章节、06 §6A 计数指标、对齐卡
  遗留转正）。

## 2026-12-09 · T8 文档同步（本轮完成）

- `docs/wg-engine/03-ENGINE.md` §3 布局协议按定稿重写（原计划写作
  02-ARCHITECTURE.md，实际章节在 03-ENGINE §3）：预测式单遍 + place
  收敛流程图；7 条关键规则（预测即命中、确定性宽度传播与终宽补钉、
  份额闭合、计数不变量、像素平价、缓存/纪律、Scroll 纯定位路径）；
  删除旧"两趟布局"伪代码与 ParentData 片段。
- `docs/wg-engine/06-COMPONENT-TEST-SPEC.md` 新增 §6A.6「布局协议计数
  指标」：可预判链 computes≤2×nodes（diag 常驻 + scene 单测）、压测页
  点选≤8ms/最大化≤16ms/挂载≤80ms（gateprobe）、Calendar 填充路径同阶、
  SetScrollOffset 零布局计算；附本机基准数字与计数口径。
- `docs/wg-engine/alignment-cards/calendar.md`：性能节"遗留（引擎通用
  问题）"改为**已修复**段落——记录协议根因修复方式与复测（压测页旧
  131,085 次→现 121 次、填充路径与定宽同阶、A/B 109/109 diff=0、
  110/110 audit、常驻计数门禁）。
- `docs/wg-engine/05-API-ROADMAP.md` §6 矩阵登记 `wg-diag
  --layout-count`（常驻门禁，超预算非零退出）。
- lcl 侧注释同步：examples/app statRow 注释去除 desiredFlex 旧名；
  widgets/calendar.go 定宽路径注释改"fillWidth 链收敛重排"。
- 下一轮 T9：全量门禁与收口（build/vet/checkdeps/test ./wg/...、
  wg-diag 全矩阵、110 窗 audit、四目标编译、探针、task verify→close）。

## 2026-12-09 · T9 全量门禁与收口（本轮完成）

- 门禁轮次 1（首跑）：text-engine 探针失败，暴露**文本子系统潜伏缺陷**
  （非本任务改动引入）——IDWriteGlyphRunAnalysis 在 CreateAlphaTexture
  时仍惰性读取创建时的 glyphRun 数据，而 run 的索引/步进/偏移数组若
  分配在被调函数栈上、返回后栈槽复用，会造成同字形两次栅格化的
  bounds/相位偶发漂移（单像素 0xDE 级与内点丢失两种形态；Roboto 探针
  字体 ~3%/渲染 复现）。
  修复（`wg/raster/textdraw/internal/dwrite/provider_windows.go`）：
  `glyphRunAnalysis` 合并为 `glyphMaskStage`——run 缓冲与"建分析→取
  bounds→取纹理"同生命周期，并在两次 COM 调用后 `runtime.KeepAlive`
  显式保活；Outline 测试同步新 API。实验：修复前 400 对 3 次抖动、
  修复后 **400 对 0 抖动**，text-engine 探针 5/5；`wg/raster/textdraw`/
  `wg/text`/`wg`/`wg/widgets` 全绿。
- 门禁轮次 2（正式）：`wg-gate run` **PASS**
  tree=`d7cc07389161e36c236b76b90bbb8c49345b1222`、**audits=110/110**
  （0 FAIL / 0 TIMEOUT）；报告
  `.shots/gates/report-d7cc0738916….json`。覆盖：
  - build + 四目标交叉编译（linux/amd64、darwin/arm64、android/arm64、
    ios/arm64）+ vet + checkdeps + `go test ./wg/...`；
  - diag 全矩阵（新增常驻 `--layout-count` 已入 gate 步骤集）；
  - 全部注册探针（含新增 `layout-single-pass`）；
  - 110 窗真窗审计。
- 手工补充矩阵：A/B 环境对照 bench（WG_AA=0 / WG_LAYERS=0 /
  WG_CACHE=0 / WG_DAMAGE=1）全部 ≥59 FPS（默认 116 FPS）。
- 任务状态链：verify（tree=3d66fd98）→ run PASS（tree=d7cc0738，相对
  verify 仅任务证据漂移）→ close（CLOSED）。
- 提交：lcl 与 docs 两仓待授权提交（本任务不自行 push）。
