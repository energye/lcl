# widgets-build-retention · 问题账

## CLOSED-01：Table.sorts / filterDropdowns 每 Build 只增不减（~280KB/次重建）

- 现象：table 示例（含 Sortable+Filters 列）任何根重建后 live heap 线性
  增长；真窗排序连点 17→39MB。
- 根因：两字段全仓无读者，Build 内无条件 append；漏斗 GestureDetector
  闭包捕获 ctx 与 funnel 节点，闭包随切片永久滞留 → 节点 parent 链钉住
  整棵旧场景树。
- 修复：删除字段与写入（`Handler()` 方法值持有 detector，随 handlers
  表换树清扫释放）。
- 回归：探针四场景之"Table 排序+筛选纯重建 120 次"（dAlloc≤512KB）。

## CLOSED-02：Upload.removeTaps 只增不减

- 同款只写不读、无复位；删除字段与 append。

## 备注：TextArea/Input 编辑路径

- 行节点缓存 + paint-only 是设计路径（不整树重建）；本轮回读 Value 自证
  键入生效后测堆，无泄漏。真窗窗口测试中合成键入未触发重建属该设计的
  正常表现，不代表缺陷。
