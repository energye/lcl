# x11-xwayland-present · 计划（2026-12-18）

> 来源：用户 GNOME Wayland 会话用 X11 后端启动：界面默认没渲染；
> 调整窗口大小内容不同步。归属：Host/Shell（X11 壳呈现链路）。

## 1. 根因（源码）

1. `Start` 只 `MapWindow` 即返回，未等 `MapNotify/Expose`；首帧
   `ShmPutImage` 在窗口不可见时被服务器丢弃，壳无 MapNotify 处理，
   唯一 Expose 若在 staged 为空时消费则不再重放 → 默认空白。
2. `upload` 在 `segmentFor` 失败/容量不足时静默 return，但
   `RepaintNow` 仍清 dirty → 帧永久丢失。
3. `onConfigure` 在 staged==nil 时直接返回；`comp.Resize` 错误忽略；
   XWayland 高频 configure 下内容停在旧尺寸。
4. `ShmPutImage`/`ShmAttach` 异步错误未校验；X 握手零认证
   （XWayland 需要 XAUTHORITY/MIT-MAGIC-COOKIE 时需支持）。

## 2. 重写架构

- **启动可见性状态机**：Create→Map→等 MapNotify→等 Expose→首帧
  Submit；MapNotify/Expose 均置 fullDirty 并请求帧；超时兜底重试。
- **呈现事务**：`upload` 返回 success/err；失败保留 dirty+needsFull，
  下一事件重试；段重建成功才清账；`ShmPutImage` 后 Sync 验异步错误。
- **Configure 状态机**：先更新窗口尺寸与 backing；staged==nil 请求
  整帧；段不匹配重分配；过渡帧（旧内容 1:1 交集+主题底色）保持。
- **认证**：支持 `XAUTHORITY` cookie（MIT-MAGIC-COOKIE-1）；无认证
  服务器保持现有零认证路径。
- **验收不得依赖 `--shot`**（`--shot` 的 PresentNow 全帧重放会掩盖
  首帧缺陷）；用合成器截图/窗口反读。

## 3. 实施步骤

- T0 VM 基线与日志：GNOME Wayland 会话 `input --host=x11`，记录
  Map/Expose/Configure/ShmPutImage 时序与空白现象。
- T1 启动可见性状态机 + MapNotify 事件解析 + 重放。
- T2 呈现事务（upload 返回值/失败重试/Sync 错误）。
- T3 Configure/resize 状态机与段重建；backing 一致性。
- T4 XAUTHORITY/MIT-SHM 预检。
- T5 单测/探针 `x11-xwayland-present`：Xvfb :99 集成 + 静态护栏。
- T6 VM 验收：XWayland 冷启动 5 次 1s 内出画面；拖动 800×600→
  1200×800→640×480→最大化内容 1:1；Xorg :99 回归。

## 4. 验收

- XWayland 首显 1s 内完整界面，不依赖点击/--shot。
- 缩放/最大化/还原内容按新视口同步，无黑块/旧尺寸残留。
- Xorg :99 与既有 x11 审计不回归；全量门禁 PASS。

## 5. 非目标

- 不改引擎布局/视口语义；不改 Wayland 壳呈现。
