# 运行时 DPI 缩放控件（SetZoom + app 工具条）· 进度

## 0. 开工必读

- 前置：`hidpi-device-scale`（CLOSED，门禁 tree=59b5ae1b，**未提交**）提供
  绘制期 S 单点缩放；本任务在其上加"运行时改 S"。
- 用户拍板（2026-12-15）：控件放 **app 示例窗**（窗口上方工具条）；
  **按钮组 + 连续拖动滑块都要**；**浏览器 zoom 语义**（物理窗口不动）；
  缩放能力**引擎级全局通用**（不针对某组件）。
- 设计见 `plan.md` D1–D6。

## 1. 实现记录（T1–T6 已完成）

- **T1 引擎 API**（wg/container.go）：`zoom` 覆盖字段；
  `SetZoom(s)`（s<=0 清除覆盖→回落 Options.Scale→系统 DPI）只置状态：
  layoutAll + widget MarkDirty + 整根失效 + requestFrame——布局/重建/
  整屏重绘在下一帧统一执行（**帧内合并**：拖动 60Hz 每帧最多一次全量）；
  `Zoom()` 返回当前 effectiveScale。`effectiveScale` 优先级：运行时 >
  Options.Scale > host.Scale。合成器 S 变化清层缓存+整屏脏沿用 T2。
- **T2 命中标签覆盖**：`widgets.Button.HitLabel` / `widgets.Slider.HitLabel`
  （空=现状 button/slider）；工具条用专属标签 `zoom-btn`/`zoom-slider`/
  `zoom-percent`，不进审计启发式通用枚举，spec 显式驱动。
- **T3 工具条**（wg/examples/internal/launcher/zoombar.go）：
  `wrapAppWithZoom(c, child)` = 顶部 bar（"DPI 缩放" + 100/125/150/175/200
  small 按钮组，当前档 primary 高亮 + 220px 连续滑块 100–200% 步进 1 +
  当前百分比）+ 内容 body(flex1)。滑块实例跨重建持有（有状态控件纪律）。
  `MainApp` 的 realWindow/audit/selfcheck 三模式统一挂载（app 与
  app-container 全部生效）。
- **T4 审计缩放安全**：specRunner `pxNow()/pxr/pxp` 与 audit.Run 的像素
  采样坐标改为**实时**读 `c.DeviceScale()`（用例中途改缩放后采样自动
  跟随 ×S；点击/滚动仍 DIP）。borderWidth 换算回 DIP 口径。
- **T5 spec**（wg/examples/app/spec.json 末段「DPI 缩放工具条」）：
  按钮切 150%→百分比文本 150%；滑块拖动 0.1→0.9→百分比≠100%；
  恢复 100%（保证后续启发式/审计口径回到 1）。
- **T6 测试**：
  - `wg/zoom_test.go`：浏览器语义（S=1.5 下 DIP 视口 267×200、DIP 命中
    生效）、帧内合并（三连 SetZoom 只重建 1 次）、往返像素等价
    （1→1.5→1 与全新渲染逐字节一致）。
  - §6A 探针 `TestProbeZoomSwitch`（wg/internal/gate/probes/zoom_test.go，
    探针 id `zoom-switch-perf`）：1200×900 / ~100 节点实测
    mount≈5.9ms、档位切换 best≈2.0ms、连续 30 步拖动 P95≈6.0ms
    （阈值 60/40ms）——拖动每帧全量在合成负载下成本很低。

## 2. 待办

- 真窗审计复验（app / app-container）；文档（03-ENGINE §9.5 运行时段、
  coverage-audit 第两百零一轮、examples README）；全量预检 → verify →
  门禁 → close；停提交授权（与 hidpi 任务合并提交）。

## 3. 坑

- 工具条按钮/滑块若沿用 "button"/"slider" 标签，审计启发式会在 app 窗
  逐个点击/拖动 → 中途改变缩放，审计口径全乱——必须用专属标签。
- 审计的 px 若在 Run 开始缓存一次，zoom 用例之后的所有像素断言都会
  错位——本任务已改为实时读 DeviceScale。
- 滑块实例必须跨重建持有，否则拖动中重建换实例，手势断链。

### 真窗审计暴露的根修（app 首轮，2026-12-15）
- **死锁**：`zoomBarApp.Build` 在容器锁内调用加锁的 `Zoom()` → 全进程
  deadlock。修：覆盖值存 `zoomBits atomic.Uint32`，新增无锁 `ZoomLive()`
  供 Build 期读（`Zoom()` 保留加锁语义）。
- **页面消失（用户报障）根因 = Viewport 契约单位**：
  `BuildContext.Viewport` 报的是**物理**客户区（文档却写 DIP）。zoom=150%
  时 app 按物理 1557 推算 `pane.Height=vp.H−64`，而场景 DIP 只有 1038 →
  内容按 1.5 倍 DIP 排版、大面积溢出窗口 = "页面消失"。修：
  `buildContext.Viewport = ClientSize/S`（DIP，S=1 逐位不变）。
- **goods 树不可点根因 = 纵向 Flex 权重子项丢 fillWidth**：
  `predictFlexSize ③ / placeFlex ③` 只给非权重子项钉宽；`fillWidth+flex`
  的外壳（工具条 body）收缩到内容自然宽 787≠2880 → 场景根后代的所有
  "整窗推算"（pane 视口 587×0）全错位、命中链断（含滚动视口 0 高 clip
  空）。修：③ 里权重子按 `fillWidth && widthDefinite⇒钉宽`；回归
  `TestLayoutFlexFillWidthWeighted`（scene）。
- **包装根约束**：场景根 Stack 对非定位子按 Loose 测量——包装根列必须
  `SetFillWidth(true)`；内容节点直接作为列的 `flex=1+fillWidth` 权重子
  （Box 中间层仍按 Loose 给自然宽）。
- **可用视口折减**：包装层向子内容报告 `Viewport.H − zoomBarHeight(36)`
  （浅拷贝 BuildContext 只改 Viewport，其余闭包原样），app 的
  `vp.H−64` 整窗推算与真实可用区一致。
- 复验：app 审计 failed=0（含新增缩放三用例）；app-container failed=0；
  额外 drive：150%/190% 下逐页切换（订单/商品/设置/总览）文本断言全过、
  恢复 100% 后口径复原。
