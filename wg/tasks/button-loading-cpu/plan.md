# Button loading CPU · 计划

- T0 定位与基线：确认 Button loading 走 SetAnimatingClaim 粗通道（整窗
  标脏+关层缓存）；真窗稳态 10.5% 机器 CPU（8 核）；loading 可见性与
  占用无关。（完成）
- T1 迁移 Ticker 节点级通道：专用 owner、逐帧只标旋转图标节点脏、
  裁剪出视口零标脏、旧宿主兜底、注销清理。（完成）
- T2 探针与回归：button-loading-anim 探针注册（伤害≤图标 1.5×、滚出
  视口零呈现）；button 真窗审计、widgets/wg 测试全绿；progress 落档。
  （完成）
- T3 全量门禁与提交（待授权）：wg-gate task verify → run → close；
  文档（06 §6A 动画行/button 对齐卡如需要）同步。
