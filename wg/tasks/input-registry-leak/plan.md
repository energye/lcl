# input-registry-leak — 输入/焦点登记表换树泄漏

## 现象（用户反馈，2026-12-10）

button 示例窗口运行 ~45MB；连点 "Block 占满"（无 OnClick，仅 Wave + 每次
点击触发根重建），工作集涨到 ~125MB 且不回收。

## 数值定位（当前源码复现）

- 真实窗口 + 周期自动点击（350ms）：工作集 58.7→142.7MB/70s；强制 GC 后
  live HeapAlloc 仍线性增长 ≈237KB/击；剖面差分 = scene.newNode 整棵旧树。
- 二分：纯重建（不经输入，`MarkDirty` 直推）零增长 → 泄漏在点击输入路径；
  点击但禁用控件焦点（canFocus=false）仍同样泄漏 → 排除 focus/IME 附着；
  headless"持久控件"页 ≈0，headless"每次 Build 新建控件"页 +47KB/击
  （复刻示例卡片闭包形态）→ 与**瞬时控件 + 换树**相关。

## 根因（两类同构登记表）

1. `input.Dispatcher.handlers`（节点 id → Handler）：换树时 `ForgetTree`
   只遍历"这次被移除的树"，并保留 hover 链/捕获路径里的旧节点；
   **更早树**留在 keep 集里的条目在后续换树中既不在新树也不在遍历面内，
   永久滞留。每个 Handler 闭包指向当时的瞬时控件实例，控件持有场景节点、
   节点 parent 链回到旧根 → 整棵旧场景树被钉住（示例页每次重建新建的
   控件越多，单次点击泄漏越大，真实窗口 ~250KB/击）。
2. `input.FocusManager` 焦点树：瞬时控件的 `FocusNode` 由 `attach` 挂到
   根后永不摘除；`FocusNode.Node` 同样指向旧场景节点（~47KB/击）。

## 修复（成熟语义：登记表随树清扫，hover/capture/focus 语义不降级）

- 换树装配完成后 `Dispatcher.RetainRoot(新场景树)`：按"新树 ∪ 活跃捕获
  路径 ∪ 悬停链"清扫全表；旧悬停节点 Leave 仍可达，仅不再为更早历史埋单。
- `FocusManager.PruneDetached(新场景树)`：递归剪除目标节点不在新树里的
  分支；当前焦点与失活暂存节点保留。
- 8MB 级图标/文本路径不动；纯重建路径零开销（无输入时不触发清扫）。

## 验收

- 真实窗口连点 ~200 次：工作集 58.3→60.1MB（修复前 58.7→142.7MB）；
  强制 GC live heap 12.9MB 恒定。
- gateprobe `TestProbeRebuildLeakFree`（headless，负载无关确定性断言）：
  120 次连点重建后 GC 堆增量 4–9KB ≤512KB、对象增量 30–38 ≤1024、
  焦点树根子节点 ≤40（修复前同场景 +6MB/+18000 对象）。
- 全量回归：`go test ./wg/...` 全绿（含 109 窗 headless gates、input/focus
  套件、TextArea/Wave/审计模板）；全量门禁（110 窗 audit）PASS。
