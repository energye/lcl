# input-registry-leak · 问题账

## CLOSED-01：Dispatcher.handlers 更早树 keep 条目永久滞留（~250KB/击）

- 根因：`ForgetTree` 只遍历本次被移除的树；每次重建把"当时"的 hover/
  capture 节点放进 keep 留存，下一次换树时这些 id 已不在遍历面内，但条目
  仍在表中——闭包→瞬时控件→节点 parent 链钉住整棵旧场景树。
- 修复：换树装配完成后 `RetainRoot(新树)` 全表清扫（keep 口径 =
  新场景树 ∪ 活跃捕获路径 ∪ 悬停链）。
- 回归：gateprobe `TestProbeRebuildLeakFree`（dAlloc ≤512KB/120 击）。

## CLOSED-02：FocusManager 焦点树对瞬时控件永不摘除（~47KB/击）

- 根因：瞬时控件每次 Build 新建，其 FocusNode 由 attach 挂根后无摘除
  路径；FocusNode.Node→旧场景节点同样钉住旧树。
- 修复：`PruneDetached(新场景树)` 递归剪枝；当前焦点/失活暂存保留，
  持久控件（Node 已重定向到新树）天然保留。
- 回归：探针断言焦点树根子节点 ≤40（存活控件 21）。

## 备注

- 真实 examples/button 页面卡片闭包是否新建控件取决于示例写法；本次用
  headless recreate 页（最坏形态）做机制回归，真实窗口用工作集口径验收。
