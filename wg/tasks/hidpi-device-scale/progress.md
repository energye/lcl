# HiDPI 物理 backing · 进度 / 新会话交接

## 0. 新会话开工必读（2026-12-15）

- 仓库：`E:\app\workspace\lcl`（module `github.com/energye/lcl`），文档仓库
  `E:\app\workspace\docs`。纪律见根 `AGENTS.md` 与 `docs/wg-engine`。
- **最近提交**：lcl `37910ce`（Divider 复验 + 光栅成熟语义，门禁
  tree=1d71d87c audits 110/110）；docs `cf9b0e0`。任务
  `divider-antd-parity`、`raster-mature-quality` 均已 CLOSED，勿重做。
- **本任务工作区状态（未提交、未跑门禁）**：
  - 已暂存：`wg/tasks/hidpi-device-scale/{task.json,plan.md,progress.md}`
    + `wg/tasks/ledger.json`；
  - **未暂存**：T1–T4 全部代码（见 §7 落地记录）；
  - 提交前必须 `task verify → wg-gate run → task close`（当前树无 PASS 报告）。
- 设计口径见 `plan.md` D1–D7；§2–§6 是实现蓝图与坑；§7 是落地记录。

## 1. 任务目标（一句话）

DIP 布局不变；**backing = 物理像素**（= 客户区物理尺寸），绘制期统一乘
设备缩放 S（系统 DPI 或 `--zoom`），presenter 1:1；S=1 全链路零变化。
验收 = 本机 `--zoom=1.25/1.5` 全窗可验；系统 DPI 由用户切屏复验。

## 2. T1 已完成（`wg/container.go`，未暂存）

- `effectiveScale()`（container.go:892）：host.Scale 优先，回退
  `opts.Scale`，默认 1。
- `rootConstraints()`（:879）：客户区物理尺寸 ÷ S 取整为 DIP 约束。
- `Resize()`（:1387）：host/comp 仍按物理 (w,h)；scene 尺寸 = w/S（DIP）。
- `buildContext()` Media.Scale 改走 `effectiveScale()`（DPIChanged/zoom
  后页面 Media 分支跟随）。
- 验证：`go build ./wg/...`、`go test ./wg ./wg/widgets` 绿（S=1 行为
  不变）。**此时 zoom≠1 画面尚不正确（T2 未做），属预期中间态。**

## 3. T2 实现蓝图（绘制期全局缩放，核心）

目标：composite 出口把 DIP 命令翻成物理像素；S=1 与现状逐像素一致。

1. **接口**（保持旧签名兼容，新增带 scale 的方法）：
   - `raster.Backend`（rasterizer.go:67）增
     `DrawScaled(dst *Backing, dl *render.DisplayList, clipDevice geom.Rect, scale float32) Stats`；
     software/gdi 实现；旧 `Draw` = `DrawScaled(...,1)`。
   - `composite.TextPainter`（compositor.go:21）增
     `PaintTextScaled(dst, dl, clipDevice, opaqueDest, scale)`；
     textdraw.Painter 实现；旧 `PaintText` = scale 1。
2. **软件后端 DrawScaled**（software/backend.go:137 的 Draw 循环内）：
   - 每条命令：`m2 = render.ScaleMatrix(scale)·cmd.Matrix`（DIP→物理）；
     `cmd.Rect/ClipRect` ×S；`OpClipRRect` radius ×S；`OpClipPath`
     mask 用 m2。
   - 描边：`paint.Dash/DashPhase ×S`（applyDash 前）；StrokeWidth 已随
     m2.ScaleFactor() 自动放大。
   - 渐变：inv 基于 m2，Shader 仍用户空间（GradientT(inv.MapPoint(dev))
     ✓）；抖动锚定已改内容局部坐标（勿回退）。
   - 文字不走后端：composite 单独调 PaintTextScaled。
3. **文字双缩放坑（必须核对）**：textdraw 现 `sizePx = Font.Size × dpi`
   （painter.go:165；dpi 来自 SetPlatformInputs=host.Scale）。真实窗口
   S 即 host.Scale；zoom 模拟时平台 dpi=1 而 S=zoom → **PaintTextScaled
   必须传 S 并用它代替 painter 的 dpi**（sizePx=Font.Size×S），否则
   zoom 下文字不放大。真实窗口 S 与 dpi 相等，行为一致。
   - 位置：`item.Origin`（DIP，recorder MapPointSubpixel）×S；
     `cmd.Matrix` 同乘 Scale(S)（painter 用 A*lx 参与定位）。
   - 垂直基线取整（floor(dy+0.5)）在物理空间执行；1/4 横向子像素
     分桶不变。
4. **层路径**（composite/draw.go:22 drawLayer / :66 drawPicture / :93
   drawGroup）：
   - `drawLayer` 的 ox/oy 改为**设备像素**：子层
     `ox + round((ch.origin.X)×S)`；`l.bounds`（DIP）与 clip（物理）
     比较前 ×S；`inheritClip` ×S。
   - `drawPicture`：`dl.OffsetBy(dx,dy)` 保持 DIP；clip 物理；
     调 `DrawScaled(...,S)` 与 `PaintTextScaled(...,S)`。
   - `drawGroup`：`backingSize()/filterPad/base/pad` 与 `cx/cy` 全 ×S；
     离屏缓冲物理尺寸；`buildMaskAt` 物理；`blendBacking` 位置物理。
   - `RasterCache` key 需含 S（或 DPIChanged/SetDeviceScale 时清缓存）。
   - 浮层（overlay.Host）同走 compositor，无需单独改。
5. **Damage/无效区**：container 的 Invalidate/伤害全在 DIP（scene 系）。
   - 统一在 `Compositor.Invalidate(region)` 边界 ×S（内部存物理）；
     `Compositor.Damage()` 读侧如需对外保持 DIP 口径（审计/diag/
     frame.Stats.DamageArea、PresentStats.LastDamage）按 /S 折算——
     **先核对赋值点再定**（S=1 不变是硬约束）。
   - 滚动/移动 blit 已按 host.Scale()!=1 禁用（container.go:2146 与
     纯滚动判定），S≠1 帧全量重绘，正确性优先。
6. **Presenter**：backing 物理、客户区物理 → 1:1 精确模式；S=1 不变。
   zoom 模拟=窗口物理尺寸不变、scene DIP=物理/S（浏览器缩放语义）。
7. **接线**：`Container.FrameOnce`（:1654，已有 scene.SetDeviceScale
   :1746）同处 `comp.SetDeviceScale(S)`；`DPIChanged`（:1357）后清
   层缓存并全根失效（已有 Relayout/Invalidate）。

## 4. T3 / T4

- T3 示例与审计：
  - launcher 增 `--zoom=`（解析区与 `--shot=`/`--theme=` 同处，
    launcher.go:86/97；`themedOptions` 注入 `opts.Scale`）；
    audit/selfcheck 默认 zoom=1（110 窗口径不变）。
  - audit spec 像素映射：`grab()`（examples/internal/audit/audit.go:177）
    返回物理缓冲；specRunner 增加 `pxScale`（=容器 effectiveScale，
    需导出只读方法），所有**像素坐标**换算点统一 ×S：sampleRect
    （spec.go:2342）入参、sampleInk/pickMaxInk、colorRatioOf/
    borderColorOf、模板 band、截图目录；ensureVisible/点击注入仍 DIP。
- T4 oracle（新增测试）：
  1. zoom 1.25/1.5 下 Divider 1px 线占 max(1,round(S)) 物理行、单行
     实色（物理行内无相邻 AA 行）；
  2. 文字物理字高 ≈ S×（与 S=1 缩放一致），无越界/裁切；
  3. 命中/点击：DIP 注入坐标在 zoom 下点中同一目标（几何断言）；
  4. S≠1 帧滚动正确：blit 禁用路径 vs 人工全量重绘像素相等；
  5. 110 窗默认 S=1 不受影响（门禁全量）。
- 参照：真实窗口 `--zoom` 用 launcher；headless 用 `Options.Scale`
  （注意 T1 后 Resize 语义：入参仍物理；`Resize(500,400)`+S=1.25
  → scene 400×320。affix_blit_test 等用 opts.Scale 的既有测试要核对）。

## 5. 门禁 / 停点

```bash
cd E:/app/workspace/lcl
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate task verify --id hidpi-device-scale
go run ./wg/cmd/wg-gate run          # ~70min，110 窗 + auditsDark 15
go run ./wg/cmd/wg-gate task close --id hidpi-device-scale
```
- 停点：①架构——若发现 presenter/LCL 客户区单位与「物理像素」假设
  不符（真机切屏时），先停并记录实测；②真窗复验——用户切 125%/150%
  屏幕验：窗口内容不变形、细线清晰、文字不虚、点击位置准；③提交授权。
- 文档收口：03-ENGINE（backing/缩放矩阵契约）、02-CANVAS §4.2、
  coverage-audit 第 200 轮、README（launcher `--zoom`）。

## 6. 已知坑清单

- 文字 sizePx 与 matrix 双缩放（§3.3）——最易错。
- 层 origin/bounds/clip 两套坐标（DIP vs 设备）混用。
- 缓存 key 不含 S → 切 zoom 后旧离屏层错位。
- Damage 口径 DIP/物理混用（Stats.DamageArea 断言敏感）。
- 1/64 子像素栅格、Hairline 吸附（已按 S）不要重复乘。
- S≠1 禁 blit（scroll/move）是正确性前提，勿放开。
- 既有 `opts.Scale≠1` 测试（affix_blit_test）受 T1 Resize 语义影响，
  先跑全量单测再进门禁。

## 7. 实现落地记录（2026-12-15，T1–T4 完成，待门禁）

### 缩放源与接线
- `effectiveScale()` 优先级修正：`Options.Scale`（--zoom 模拟/固定出图）
  **高于** `host.Scale`（系统 DPI）；`Container.DeviceScale()` 导出给审计。
- `FrameOnce` 每帧写 `scene.SetDeviceScale(S)` + `comp.SetDeviceScale(S)`
  + `binder.Normalizer().SetDPI(S)`（Pointer 物理像素 → DIP 命中的归一化
  跟随同一缩放源；DPIChanged 只写系统 DPI，zoom 覆盖逐帧收敛）。
- IME 光标锚点推送 ×S（IMM/TSF GetTextExt 是物理像素）。
- scroll blit / move blit 在 `effectiveScale()!=1` 时机制级禁用
  （调用点门 + scrollBlit 内部守卫双保险）。

### 绘制期全局缩放（composite 出口单点）
- `raster.ScaledBackend` 可选接口：`DrawScaled(dst, dl, clip, S, dx, dy)`，
  device = Translate(dx,dy)∘Scale(S)∘DIP；software/gdi 实现。映射点只有
  三类：cmd.Rect（收缩放）、cmd.Radius（圆角裁剪）、cmd.Matrix
  （路径 local+Matrix 形式天然跟随；dash/线宽由 m2.ScaleFactor 派生）。
- `composite.ScaledTextPainter`：textdraw.PaintTextScaled。**防双缩放**：
  sizePx = Font.Size×S 作为物理字号，字形栅格用 DIP 矩阵（em=sizePx×A），
  位置映射才用 ×S 线性部分；frac 1/4 分桶/垂直基线取整在物理空间。
- `Compositor.SetDeviceScale`：清 RasterCache + 整屏标脏（子树录制快照
  无需含 S——守卫矩阵每帧来自 Build）。S=1 全部走旧路径逐位一致。
- `Invalidate/ExtendPresent` 入口 DIP→物理 ×S；内部 damage 物理。
- drawLayer：ox/oy/子层原点 `roundDevice(v)=roundf(v×S)`；层 bounds/
  inheritClip 比较前 ×S（DIP 源）。drawGroup：backingSize×S 取 ceil、
  pad×S、base 设备原点、子层 cx=round(origin×S)−round(base×S)、
  mask（圆角半径/路径几何 ×S、设备容差展平）、滤镜几何（nodeSize/
  阴影偏移/模糊 σ/发光半径）全 ×S。

### 细线厚度契约补全（WPF SnapsToDevicePixels 等价）
- `scene.HairlineSize(thick,S)`：物理厚 tDev=max(1,round(thick×S)) 行的
  DIP 尺寸；`SnapHairlineOffset` 只做位置半边（文档早已声明厚度半边，
  此前未实现）。
- 吸附轴判定：①DIP 尺寸≈1（旧语义任意 S 吸附顶边）；②设备厚为 ≤4 整数
  （Divider 整物理行厚度）。S=1 行为逐位不变（110 窗同口径）。
- Divider：布局盒保持 1 DIP（antd 语义/几何断言），**绘制**按 tDev/S
  向下画满整物理行（实线 FillRect、虚点线等同厚描边、dash 随 S 等比）。
  真窗 zoom 审计抓出"盒厚=0.8DIP 违反 560×1 geometry"后改为绘制侧实现。

### 审计与开关（T3）
- `--zoom=`：launcher realWindow/auditWindow/selfcheck 注入 Options.Scale
  （缺省 0 → 门禁 110 窗口径不变）。
- audit 像素映射：specRunner/audit.Run 增加 px=c.DeviceScale()，
  所有**像素采样**矩形/点 ×px（color/colorDelta/borderWidth/borderColor/
  colorRatio/sampleInk 细线带/模板 band/sampleAt/meanAbsDiff），点击/
  wheel/ensureVisible 仍 DIP；wheel 注入点随场景宽自适应（zoom 后
  DIP 宽变小）。

### 验证证据（本轮）
- 新契约测试 `wg/hidpi_scale_test.go`：细线 tDev 行实色+邻行无残墨
  （S=1/1.25/1.5）、文字物理字高/墨顶 ≈×1.5、DIP 命中+设备墨迹=DIP×S、
  S≠1 滚动帧整视口伤害且 blit 开/关逐字节相等、DrawScaled(1)≡Draw 逐位、
  S=1.25 几何映射。全绿。
- 真窗数值复验（spec 的像素/颜色/几何断言即验收，无截图）：
  divider --audit --zoom=1.25/1.5、typography@1.5、switch@1.25 全部
  failed=0。

### 已知边界（停点/后续）
- 组件边框（recordBox 1px border）在 S≠1 下按 S 倍物理宽 AA（浏览器
  分数边框语义）；需要整行实色的组件走 SetHairline/Divider 机制。
- 系统 DPI 切换：LCL 无 WM_DPICHANGED 通知链；用户切 125%/150% 屏做
  真窗复验（窗口内容不变形/细线清晰/文字不虚/点击准），不吻合则按实测
  修 Host.ClientSize（plan D7 停点①）。

### 第一轮门禁（tree=d7cdaa1d）与根修记录
- 失败项：auditsDark message「暗色消息底为表面色」实测 #333032——逐带剖面
  + HEAD worktree A/B 定位为**文字层内落点偏移缺失**：`drawPicture` 把
  OffsetBy 收进了 `drawCommands` 的局部变量，S=1 时 Draw 走偏移视图、
  文字通道（PaintText 不认 dx/dy）却拿到未偏移指令表——滤镜离屏组
  （pad>0，如消息浮层阴影层）内文字整体上移 pad（本例 7px）。S≠1 路径
  显式传 dx/dy 故 zoom 审计不暴露。
- 根修：S=1 时 drawPicture 先 `OffsetBy` 并清零 dx/dy（Draw 与文字通道
  共用同一偏移视图=旧路径语义）；S≠1 保持显式设备平移。
- 回归测试：`TestDeviceScaleTextInsidePaddedGroup`（真实消息浮层场景，
  S=1/1.25 文字墨迹必须在浮层盒内）；A/B 自证：禁用修复 S=1 必红
  （墨迹 [16,28) 越出盒 16..42），启用后绿。
- 附带修复：sampleInk 细线判定改按**物理**厚度 ≤2px（此前
  `2*px+1` 在 S=1 把 H≤3 的采样窗误判成细线走墨迹扫描）。
- 复验：message 暗/亮、divider@1.25、typography@1.5 真窗审计 failed=0。
- 门禁前置全量单测暴露一处既有负载敏感 flake（非本轮代码）：carousel
  `TestCarouselDotClickTransition` 2s 墙钟预算在并行包负载下单帧合成
  百毫秒级时临界超时（失败时已收敛 95%）。修法=预算放宽 30s，收敛判据
  不变（卡死仍报错），注释记录根因。
