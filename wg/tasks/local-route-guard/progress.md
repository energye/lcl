# local-route-guard · 进度记录

## 立项（2026-12-24）

- 用户拍板方案：引擎违规标记（非必要整屏失效 / 根重建）+ 示例窗口统一状态条
  + 审计动作级断言；先跑全量得到全部组件违规清单，再按清单逐项根修。
- 任务创建：`wg/tasks/local-route-guard/task.json`（NEW，Engine）。
- 计划冻结：见 `plan.md`（R1–R5 / T1–T6 / 验收标准）。
- 约束：不改已有 §6A 门槛、不留特例双轨、Go 源码一律 Edit/Write、
  门禁全量、未授权不 commit/push。

## 人工反馈与漏报根因（2026-12-24，门禁任务已停）

- **HUD 漏报 alert 整页重绘（已复现）**：鼠标移入「平滑地卸载」关闭按钮
  （alert-close）触发一帧 `damageArea=845845`、1 块 `1001×845`（视口
  `1080×900`，约 87% 整页可见内容，含下方 API 表），但既无 InvalidateAll
  也无根重建（`violations=[]`）。链路：关闭按钮 hover → Alert Slot 重建
  → Slot 内容替换把布局脏冒泡到整块滚动内容边界 → 整页内容列重排/伤害
  并集覆盖全内容区（Alert 自身仅 420×37，无兄弟几何变化）。
- **判定口径调整（用户质疑面积阈值后的结论）**：不能用“伤害面积占视口
  70–80%”判违规（遮罩/全屏表格排序/Collapse 展开推动下方/页面切换等
  大面积重绘是正当的）。改为按原因/范围：
  1) 非白名单根重建；2) 非白名单 InvalidateAll；
  3) 越界伤害 over-damage：伤害超出「脏槽位旧/新绘制外包 ∪ 真实几何变化
  节点旧/新外包 ∪ 浮层遮罩/全局合法变化」的容差外部分。
  HUD/审计共用同一事实源；同时根修 Alert hover 触发的整页重排重绘。
- **API 表 bug（多组件共有）**：API 列表单元格长文本换行/显示不稳（曾
  表现为换行显示在单元格外/内、刷新后文本隐藏），不是 alert 特例，多个
  组件页同样存在；属 Table 单元格排版/裁剪渲染缺陷，独立记录，不作为
  局部路径判据。
- **Alert 关闭后内容上移渲染不完整**：关闭 Alert（平滑卸载）后窗口内容
  自动上移，上移部分渲染不完整，窗口右侧有宽度几十像素的竖条没有跟着
  更新，内容看起来被截断。初判与整页伤害矩形宽度不足（此前实测伤害宽
  1001 vs 视口宽 1080，右侧约 79px 未进伤害/搬运）及 move-blit/布局伤害
  覆盖范围有关，待数值复现定位。
- **Alert 还有其它问题待用户继续补充**。

## 阶段状态

- T1 引擎违规标记：已实现（route.go/container.go：root 重建 + 非白名单整屏
  失效 + 过度伤害 over-damage；白名单 mount/resize/theme/zoom/dpi/motion/
  RequestFullRepaint；原子快照 + 按游标明细；单测 route_test.go 4 项 + 过度
  伤害合成必红）。
- T2 统一状态条：已实现（launcher/hudbar.go：交互窗口底部 24 DIP 状态条，
  扣除内容视口；--audit/--shot 不挂载；独立子 Slot 只随快照变化刷新，自身
  不污染违规；正常/违规两态含整屏失效/根重建/过度伤害计数；hudbar_test 2 项）。
- T3 审计动作级断言：已实现（audit/spec.go 每条用例「准备→操作→断言→
  收尾」阶段游标，audit.go 启发式步骤游标；违规计 Check=局部路径 失败，
  detail 含动作类型/原因/伤害与溢出数值；route_assert_test 2 项）。
- T4 全量扫描违规清单：已完成（110 浅色 + 15 暗色全过，违规清单为空）
- T5 按清单根修：已完成（人工反馈通用问题已根修并回归；清单无额外违规）
- T6 全量门禁与收口：已完成（task verify tree `263acdba`；最终全量门禁
  PASS tree `d0e41b40`；任务 CLOSED，等待用户提交授权）

## 通用问题根修复（人工反馈，2026-12-24）

- **Alert hover 整页重绘（HUD 漏报根因）**：
  1) `scene.ReplaceChild` 用 `NaN != NaN` 比较未设固定尺寸，同尺寸槽位替换也
     向上冒泡整页布局脏；新增 `sameFixedExtent`（两者未设视为相等）。
  2) `scene.LayoutDirty` 原先把整个脏边界子树绘制外包的旧∪新记为伤害；改为
     布局前逐节点抓拍绘制包围盒、布局后逐节点差分（旧≠新/新加入/消失），
     只记真实几何变化节点旧∪新外包（多矩形合批）。
  3) 差分伤害使用局部坐标（Identity 基准）导致伤害矩形整体左/上偏移，右侧
     与底部条带漏重绘（Alert 关闭上移后右侧几十像素残留的根因之一）；新增
     `walkBaseMatrix` 以子树根父帧矩阵为基准。
  回归：`examples/doc/alert_route_test.go`（悬停伤害 ≤20% 视口、零违规、
  局部==全量逐像素；关闭上移后局部==全量逐像素、零违规）。
- **Table 单元格长文本换行溢出（全组件 API 表共有）**：固定行高且无裁剪的
  文本在 `scene.Text` 受父宽约束时二次换行，渲染溢出单元格/破坏局部重绘
  一致性；`widgets/table.go` 新增 `tableCellTextNode` 对默认/左右冻结列
  统一单行省略（`MaxWidth/MaxLines=1/Ellipsis="…"` 且同步 TextSpec 防重排）
  并保留右侧内边距。回归：`wg/table_cell_text_test.go`（三列长文本单行截断、
  节点几何不越界）。
- **过度伤害判定**：场景脏区 ∪ 重建非根槽位旧/新绘制范围（
  `frameSlotOldRects`/`frameRebuiltSlots`，布局后补新范围）∪ 浮层合法变更
  （overlay `TakeChangeRects`）作为解释区，伤害区域按物理像素与容差外扩后
  计算未覆盖溢出面积；纯滚动/刚性平移 blit、白名单全局帧、显式
  RequestFullRepaint、full/root 违规帧跳过；溢出 >2px² 记 `RouteOverDamage`，
  记录 `SpillArea/SpillRects/SpillRatio`；HUD/审计明细同步展示。

## T4 全量扫描（2026-12-24）

- 构建全部 110 个示例二进制（`.shots/route-scan/bin`），逐窗运行 `--audit`
  并按 `report.json` 汇总 `Check=局部路径` 失败项；浅色 110 + 暗色 15。
- 已扫描抽检（全部 exit=0、failed=0、routeFails=0）：
  alert / table / button / select / collapse / dropdown / drawer /
  datepicker / calendar / textarea / divider。
- 其余 99 浅色窗分 3 个 33 窗分片顺序扫描 + 15 暗色窗扫描：全部
  `exit=0 / failed=0 / specFailed=0 / routeFails=0 / otherFails=0`；
  `.shots/route-scan/summary-*.txt` 汇总无 `ERROR`/`FAILROUTE`/`OTHER`。
- **违规清单为空（110/110 浅色 + 15/15 暗色零 `局部路径` 违规）**；
  T5 无需额外组件根修（人工反馈的通用问题已先行根修并回归）。

## 临时验证与收口准备

- `wg-gate probe new` 已注册任务探针 `local-route-guard`（covers：
  route.go/container.go/scene//table.go/overlay/host.go/launcher//audit//doc/，
  command 覆盖 route/scene/Table/Alert/audit/HUD 回归测试）。
- 新增回归：`TestRouteDamageSpillArea`、`TestHudCauseTextOverDamage`；
  Table 长文本测试覆盖默认+左右冻结列。

## 首轮全量门禁与性能根修（2026-12-24）

- 首轮 `wg-gate run`（tree `724d055f`）：261 步仅 1 步失败——
  `probe:collapse-perf-100` 动画帧 P95=17.69ms（阈值 16ms）；其余全部 PASS：
  审计浅色 110/110、暗色 15/15、base build/vet/cross/test、机制探针等。
- 根因（pprof）：`LayoutDirty` 每帧 `map[*Node]Rect` 快照 + 逐节点
  `damageSet.add/normalize`（整棵子树平移时每个后代重复记账）；
  `diffPaintBounds`/damageSet 占 0.23–0.30s，且 mallocgc 明显。
- 根修（不改阈值）：
  1) 快照改为池化顺序切片（`layoutSnapEntry{node,rect,ok}`）：布局不改变树
     结构/可见性时与布局后 DFS 一一对应、零 map 查找；结构/可见性失配才
     回退池化 map 差分；`diffPaintBounds` 对已记录祖先变化范围覆盖的后代
     不再重复记账（子树刚性平移只记顶层，越界/阴影子节点仍单独记账）。
  2) 不向 `Node` 结构体加瞬态字段（会增大 20k 节点空闲遍历缓存足迹；
     CalendarBatch100 稳态 3.6→4.5ms 实证），保持 Node 体积与空闲帧局部性。
  3) 容器帧后段 `scene.CollectState()` 单趟汇总脏标记/伤害矩形/节点数
     （替代 `AnyDirty`+`DirtyRects`+`countNodes` 多次全树遍历）：CalendarBatch100
     稳态 P95 降至 2.5–3.0ms（阈值 4ms）。
  4) 审计输入隔离补齐窗口失活焦点保护：`ignorePlatformInput` 开启时
     `Container.BlurFocus()` 直接忽略（外部窗口抢焦点清空引擎焦点会让
     auto-complete「↓↓Enter 选中第二条」合成键序列静默丢失）；新增
     `TestRouteAuditFocusIsolation`。
  复测（独立进程，与门禁探针同口径）：`TestProbeCollapse100` 连跑 3 次
  PASS（animP95≈13.0–14.0ms，mount≈17–20ms / steady≈0.53ms /
  invalBest≈14.0–14.5ms / moveBlits=99）；`TestProbeCalendarBatch100` 连跑
  3 次 PASS（稳态 P95≈2.54–3.00ms，阈值 4ms）；`TestProbeDatePickerPerf100`
  连跑 3 次 PASS（时间列提交≈11.5–12.6ms，阈值 20ms）；scene 局部伤害与
  Alert/Table/route/HUD 回归均 PASS。

## 最终全量门禁与关闭（2026-12-24）

- 期间第二轮门禁曾因外部 WorldOfTanks 进程占用 260–320% CPU/抢焦点，出现
  `audit:auto-complete` 偶发丢键（已由 `BlurFocus` 审计隔离根修并压测 6/6）
  与 `probe:calendar-perf-100` 4.079ms 波动；空闲后复测所有关键探针通过。
- 最终 `wg-gate run`：**PASS tree=`d0e41b40c7561479ecba063f534de401430c7651`**，
  261 步全部 PASS、0 FAIL/TIMEOUT：
  - base build / crossbuild ×4 / vet / checkdeps / 全量 test 全 PASS；
  - `wg-diag` 全命令矩阵 + golden/bench/headless 全 PASS；
  - 102 个探针全 PASS，含新增 `local-route-guard`（7.4s）及
    `collapse-perf-100` / `card-perf-100` / `calendar-perf-100` / `datepicker-perf-100`；
  - 审计浅色 **110/110**、暗色 **15/15** PASS。
- `task close --id local-route-guard` 成功：任务 **CLOSED**，证据
  `wg/tasks/local-route-guard/task.json` / `probe-report.json`。
- 最终未 commit / 未 push，等待用户明确提交授权。
