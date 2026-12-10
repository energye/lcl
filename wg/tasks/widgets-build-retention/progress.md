# widgets-build-retention · 进度

## 2026-12-10 · 复测（T0）

- 方法沿用 button 轮：真实窗口 + 周期交互 + 强制 GC 采样；新增可视性
  过滤与滚轮寻找（文档页首屏外目标点不到）。
- table：排序表头连点，live heap 线性增长（排序+筛选列场景）；纯重建
  同幅增长 → 与输入路径无关。demo 二分（临时 WG_DEMO_LIMIT）：含
  "列筛选"即触发，仅分页表格持平。
- textarea/input：窗口点击 20s live 恒定；合成键入未触发整树重建
  （TextArea 编辑为行缓存 paint-only 路径，属预期）→ 改 headless 以
  编辑器 Value 自证键入生效后测堆。

## 2026-12-10 · 根修（T1）

- `Table.sorts` / `Table.filterDropdowns`：只写不读、每 Build append，
  漏斗 detector 闭包捕获 ctx+funnel 节点 → 每重建钉住整棵旧树。按
  "无用即删"移除字段与写入（Handler() 方法值已持有 detector）。
- `Upload.removeTaps`：同款只增不减，删除字段与 append。
- 通查其余成员切片 append 均有 `[:0]` 复位（列表见 plan）。

## 2026-12-10 · 数值（T2）

| 场景 | 修复前 | 修复后 |
|---|---|---|
| 真窗 table 排序连点 live heap | 17→39MB 线性 | **14.8MB 恒定** |
| demo 二分 limit=2（含筛选）纯重建 | +1MB/6 builds | **12.2MB 恒定** |
| demo limit=7 纯重建 | +2.6MB/7 builds | **13.7MB 恒定** |
| headless Table 排序+筛选重建 120 次 | ~+20MB（估） | **13–17KB** |
| headless TextArea 编辑 120 次 | — | 15KB / 111 objs |
| headless Input 编辑 120 次 | — | 15–16KB / 113 objs |
| 真窗 textarea/input 点击 20s | — | 107MB / 12.5MB 恒定 |

- 探针 `TestProbeRebuildLeakFree` 扩为四场景，3/3 轮稳定 PASS。
- 全量回归 `go test ./wg/...` 全绿（109 窗 headless gates 313s）。

## 下一步

- 全量门禁（verify → run → close），提交需本轮明确授权。
