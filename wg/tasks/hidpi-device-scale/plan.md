# HiDPI 物理 backing 与统一设备缩放（OPEN-01）· 计划

## 0. 新会话先读

1. 本文件（决策 D1–D7）；
2. `progress.md`（**开工必读**：当前工作区状态、T1 已完成、
   T2 实现蓝图、门禁/停点、坑清单）；
3. `E:\app\workspace\lcl\AGENTS.md`；
4. 代码锚点：`wg/container.go`（rootConstraints/effectiveScale/
   DPIChanged/Resize/FrameOnce/DPICHanged blit 门）、
   `wg/composite/{compositor,draw}.go`（DrawTree/drawLayer/drawPicture/
   drawGroup）、`wg/raster/rasterizer.go`（Backend 接口）、
   `wg/raster/textdraw/painter.go`（sizePx/dpi）、
   `wg/host/present_windows.go`（submitRegion）、
   `wg/examples/internal/launcher`（--zoom 解析）、
   `wg/examples/internal/audit`（grab/sampleRect 像素映射）。
5. 前置提交：lcl `37910ce`、docs `cf9b0e0`；任务
   `divider-antd-parity`、`raster-mature-quality` 已 CLOSED。
6. 当前 WIP：`wg/container.go` 未暂存（T1），隐藏任务文件已暂存；
   **未跑门禁，未提交**。

> 来源：raster-mature-quality 的 OPEN-01（真窗 125%/150% 物理 backing）。
> 用户拍板：以 zoom 模拟作为验收载体（渲染等价），完工后用户切屏 DPI
> 复验 LCL 接线。

## 决策

- **D1 统一缩放源**：`DeviceScale S` = 系统 DPI（host.Scale）
  或 `Options.Scale`/`SetZoom`（模拟开关，0=跟随系统）。场景仍以 DIP 布局。
- **D2 backing=物理像素**：容器逻辑尺寸（DIP）= 客户区物理尺寸 / S；
  合成 backing = 物理尺寸；presenter 1:1（S=1 时零变化）。
- **D3 绘制期全局缩放**：composite 出口统一把命令矩阵/矩形/裁剪/层
  离屏尺寸乘 S（DIP→物理一次完成）；文字掩版已按 S 栅格（sizePx），
  位置随矩阵缩放，保持一致。
- **D4 吸附/文字**：SetHairline 按 S 取整物理像素（已有）；
  文字垂直基线取整/1/4 横向子像素在物理空间（已有）。
- **D5 blit**：S≠1 继续禁用滚动/移动 blit（既有 gate）。
- **D6 审计映射**：spec runner 像素采样 rect × S（grab→物理缓冲）；
  命中/点击仍 DIP（输入层已归一化）。`--zoom=` launcher 开关。
- **D7 LCL 接线**：本库暂无 WM_DPICHANGED；系统 DPI 路径按“客户区为
  物理像素”假设接线，用户切屏复验；不吻合则按实测修 Host.ClientSize。

## 任务表

| ID | 任务 |
|---|---|
| T1 | 缩放源 + 容器逻辑/物理尺寸与 DPIChanged/SetZoom |
| T2 | composite 全局缩放（矩阵/裁剪/层缓冲/伤害/presenter） |
| T3 | 审计像素映射 + launcher --zoom |
| T4 | 契约/oracle：zoom 1.25/1.5 像素（细线单物理行、文字、命中、blit 禁用） |
| T5 | 文档（03-ENGINE/02-CANVAS/coverage 200 轮） |
| T6 | 全量门禁 + close；停用户真机 DPI 复验 + 提交授权 |

## 已知边界

- 系统 DPI 通知链依赖 LCL（当前缺）；上游切换后随 Host 接口补齐。
- 打印/导出路径不在本任务。
