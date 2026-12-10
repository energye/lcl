# input-registry-leak · 进度

## 2026-12-10 · 复现与定位（T0–T1）

- 复现：真实 button 窗口 + 350ms 自动点按（最宽 button 命中节点，走真实
  窗口/帧泵/呈现），WG_MEM_LOG 强制 GC 采样：live heap 线性 +237KB/击，
  工作集 58.7→142.7MB/70s。用户手动同现象。
- 剖面差分（1200→2400 帧 live heap）：`scene.newNode` 整棵旧树保留
  （27.9MB/2400 帧），`scene.Text` 等随树布局一并保留。
- 二分：
  - 纯重建（`widget.MarkDirty` 直推，无输入）→ 零增长；
  - 点击 + `canFocus=false`（临时开关）→ 仍泄漏（排除焦点/IME 附着本身）；
  - headless 持久控件页 ≈0；headless 每次 Build 新建控件页 +47KB/击
    （复刻示例卡片闭包形态）。
- 结论：两类 id/实例登记表在换树后残留，见 plan 根因。

## 2026-12-10 · 修复（T2）

- `Dispatcher.RetainRoot(root)`：换树装配后按"新场景树 ∪ 活跃捕获路径 ∪
  悬停链"清扫 handlers 全表（ForgetTree 语义保留，补上更早树的历史项）。
- `FocusManager.PruneDetached(root)`：递归剪除目标节点不在新树里的
  FocusNode 分支（当前焦点/失活暂存保留）。
- `Container.swapContent` 在 `ForgetTree(old)` 后接两次清扫。

## 2026-12-10 · 数值（T3）

| 场景 | 修复前 | 修复后 |
|---|---|---|
| 真实窗口 ~200 击 工作集 | 58.7→142.7MB | **58.3→60.1MB** |
| 真实窗口强制 GC live heap | 线性 +237KB/击 | **12.9MB 恒定** |
| headless recreate 页 150 击 delta | +7.05MB | **0–6KB** |
| headless persist 页 150 击 delta | +0.09MB | -34KB（持平） |
| 焦点树根子节点（120 击后） | 随点击线性增长 | ≤ 存活控件数（21） |

- gateprobe `TestProbeRebuildLeakFree`：120 击 dAlloc=4–9KB、
  dObj=30–38、builds=122，3/3 稳定 PASS。
- 全量回归：`go test ./wg/...` 全绿（109 窗 headless gates 316.9s）；
  input/focus、TextArea、Wave、审计套件均通过。

## 下一步

- 全量门禁（task verify → wg-gate run → task close），提交需本轮明确授权。
