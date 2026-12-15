# 运行时 DPI 缩放控件（SetZoom + app 工具条）· 计划

## 0. 新会话先读

1. 本文件（目标与取舍）；
2. `progress.md`（实现落地与坑）；
3. 前置：`hidpi-device-scale`（T1–T4 已 CLOSED，门禁 tree=59b5ae1b，
   **未提交**）提供绘制期 S 单点缩放；本任务在其上加"运行时改 S"。

## 目标（用户拍板 2026-12-15）

- 控件放 **app 示例窗**（窗口上方工具条，方便测试）；缩放能力本身是
  **引擎级全局通用**（任何窗口/内容生效，不针对某组件）。
- 形态：**DPI 按钮组（100/125/150/175/200%）+ 连续拖动滑块（100–200%）**。
- 语义：**浏览器 zoom**——物理窗口不动，S 变化后布局/文字/命中/浮层
  自动跟随重排重绘；拖动中同样自动跟随。

## 决策

- **D1 SetZoom 覆盖优先级**：运行时 `SetZoom(s)` > `Options.Scale`
  （--zoom 启动模拟）> `host.Scale`（系统 DPI）。`SetZoom(0)` 清除覆盖。
  `Container.Zoom()` 返回当前 effectiveScale。
- **D2 帧内合并**：SetZoom 只置状态（zoom 覆盖 + layoutAll + widget
  MarkDirty + 整根失效 + requestFrame），布局/重建/重绘在下一帧
  FrameOnce 统一执行——拖动事件 60Hz 也最多每帧一次全量，天然节流。
  （T2 的 `comp.SetDeviceScale` 变化即清层缓存 + 整屏脏。）
- **D3 工具条**：`launcher.MainApp` 统一加（app / app-container 全部
  app 型窗口生效；realWindow/audit/selfcheck 同构）。工具条 + 子内容
  组成纵向列；滑块实例跨重建持有（有状态控件纪律）。
- **D4 命中标签**：Button/Slider 增加 `HitLabel` 覆盖（空=现状）。工具条
  用 `zoom-btn` / `zoom-slider` / `zoom-percent`——不进审计启发式枚举，
  spec 显式驱动；Cursor 语义齐全（交互自检通过）。
- **D5 审计缩放安全**：specRunner/audit.Run 的像素采样改为**动态读**
  `c.DeviceScale()`（zoom 变化后采样坐标实时 ×S）；点击/滚动仍 DIP。
- **D6 验收**：单测（语义/合并/命中/往返像素等价）+ app spec 用例
  （按钮切 150%→百分比、滑块拖动→百分比变化、恢复 100%）+
  §6A 探针（连续缩放帧耗时）+ 全量门禁（110 窗）。

## 任务表

| ID | 任务 |
|---|---|
| T1 | Container.SetZoom/Zoom（覆盖优先级、帧内合并） |
| T2 | Button/Slider HitLabel 覆盖 |
| T3 | launcher app 工具条（按钮组+滑块+百分比；三模式统一） |
| T4 | 审计像素采样动态 DeviceScale |
| T5 | app spec 缩放用例（含恢复 100%） |
| T6 | 单测 + §6A 探针注册 |
| T7 | 文档（03-ENGINE §9.5 运行时段、coverage-audit 201 轮、README） |
| T8 | 全量门禁 + close；停提交授权（与 hidpi 任务合并提交） |

## 已知边界

- 拖动中每帧一次全量重排重绘：1080p 复杂页按现重建模型 CPU 有压力，
  以探针实测为准；若超预算再按"拖动中步进量化（如 5%）+ 松手精确"
  收敛（用户已同意先看数据）。
- 系统 DPI 切换（切屏）仍依赖 LCL 通知链，不在本任务。
