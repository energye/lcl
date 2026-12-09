# 动画粗通道通查与迁移 · 计划

- T0 通查：全量盘点 SetAnimating/SetAnimatingClaim 与渲染闭包墙钟动画
  （Button loading、Icon{Spin}、Spin、Skeleton×4、Anchor 平滑滚动、nav、
  multi-window 窗口级）。（完成）
- T1 统一迁移：nodeTicker 公共设施（逐帧只标节点脏、裁剪出视口跳过、
  旧宿主兜底）+ 各组件落地；Button 收敛为 Icon 自持旋转（去除宿主级
  ticker/owner 机制，顺带修复与 Wave 的 owner 冲突）。（完成）
- T2 验证：真窗 CPU 对测（旧/新树同机）、审计六窗、动画伤害探针
  （anim-scope-sweep）、审计模板 `disabled-no-op.of` 动画排除语义、
  widgets/wg 测试全绿。（完成）
- T3（待授权）：wg-gate task verify → run → close；文档同步（06 §6A
  动画行/switch 卡）与 lcl+docs 提交。
