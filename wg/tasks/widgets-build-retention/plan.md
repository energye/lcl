# widgets-build-retention — 组件 Build 级登记泄漏通查与根修

## 背景（用户第二轮反馈，2026-12-10）

"再用同样的方法测几个交互重的组件窗口（table、textarea、input），确认
其它组件没有类似的内存泄漏。"

## 方法（与 button 轮同款）

- 真实窗口 + 周期自动交互（按命中标签定位、视口内可见性过滤、必要时
  滚轮寻找）+ WG_MEM_LOG 独立采样器（每 2s 强制 GC 读 live heap）。
- 纯重建对照（`MarkDirty` 直推，不经输入）；demo 二分（临时
  `WG_DEMO_LIMIT` 环境变量，测完还原示例）。

## 发现与根因

### Table 页（泄漏，已修）

- 真窗：排序表头连点，强制 GC 后 live heap 仍 +330KB/帧；纯重建同样
  +280KB/次（与输入无关）。demo 二分：含"列筛选"（Sortable+Filters）即
  触发；仅"分页表格"持平。
- 根因：`Table.sorts` / `Table.filterDropdowns` 是**只写不读**的
  每 Build append 切片（全仓无读者）。筛选漏斗的 GestureDetector 闭包
  捕获 `ctx` 与 `funnel` 节点（table.go: `gf := ...fd.ShowAt(ctx, funnel)`），
  每次重建把该次构建的 ctx+节点存进 `sorts` → 节点 parent 链钉住整棵旧
  场景树；Dropdown 实例同理滞留。
- 修复：按"无用即删"移除两字段及写入——`Handler()` 返回的是
  `input.Handler{Pointer: g.handle}` 方法值，已持有 detector，生命周期
  随 handlers 表（换树清扫）自然结束；旧树随之释放。

### Upload（同款，已修）

- `Upload.removeTaps` 同样只写不读、无 `[:0]` 复位（注释假设"防 GC"，
  实际 Handler 方法值已持有）；删除字段与 append。

### TextArea / Input（无泄漏）

- 编辑是**行节点缓存 + paint-only** 路径（不保证整树重建）：真窗合成
  键入未触发重建属预期；headless 以编辑器 Value 自证键入生效（首击
  "a" 长度=1、循环后复位 ""），120 次编辑 GC 堆增量 15KB/111 对象。
- 真窗窗口点击/键入 20s：textarea 107MB / input 12.5MB live 恒定。

## 通查（全仓 widgets/ui/overlay/scene 成员切片 append）

`select.taps`、`tree.taps`、`formlist.deletedTaps`、`upload.draggerTaps`、
`autocomplete.rowNodes`、`mentions.rows`、`anchor.titles`、`textmenu.rows`、
`table.rowTaps/expandTaps/rowNodes/freezeNodes/freezeRNodes` 均有 `[:0]`
复位；仅 table.sorts/filterDropdowns 与 upload.removeTaps 是只增不减。

## 验收

- 真窗 table 排序连点 25s：live heap 14.8MB 恒定（修复前同场景 17→39MB）。
- gateprobe `TestProbeRebuildLeakFree` 扩为四场景（连点重建 / TextArea
  编辑 / Table 排序+筛选纯重建 / Input 编辑）：3/3 轮 dAlloc 0–17KB ≤512KB、
  dObj ≤114 ≤1024。
- 全量回归 + 全量门禁（110 窗 audit）PASS；任务收口后提交。
