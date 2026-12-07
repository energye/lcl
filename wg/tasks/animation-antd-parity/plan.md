# 动画能力 antd 语义对齐（Motion token / Controller / ReduceMotion）· 开发计划

> 状态：NEW（基线已盘点，未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 能力面：`wg/theme`（MotionTokens/Curve）、`wg/ui/animation.go`（Controller/Implicit/Tween/Now）、
> `wg/ui/widget.go`（BuildContext.Motion/FrameNow）、`wg/container.go`（帧时钟快照/ReduceMotion）、
> `wg/host`（系统动效设置）
>
> 关联：`wg/widgets/{feedback,nav,anchor,carousel}.go`（消费端）、
> `wg/examples/animation/`、`docs/wg-engine/04-UI-INTERACTION.md` §A4、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/animation.md`
>
> 基准：**antd 5.29.3** `components/theme/themes/seed.ts`（motion 段）、
> `components/theme/themes/shared/genCommonMapToken.ts`、`components/theme/util/alias.ts`
> （`motion === false` → 三档时长 `0s`）与 [Ant Design 动效规范](https://ant.design/docs/spec/motion-cn)
> （自然/高效/克制；出场更快、整块直接消失）；无对应项按成熟框架语义
> （CSS Transitions / Flutter AnimationController / WPF SystemParameters）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/ui/animation.go`（Controller/Implicit/Tween 现状：墙钟步进、无帧时钟）；
3. `wg/theme/theme.go` 的 `Curve` 与 `MotionTokens`（现状 120/200/320ms + 二次曲线）；
4. `wg/ui/widget.go` 的 `BuildContext.Motion`（ReduceMotion 归零）；
5. `wg/container.go` 的 `FrameOnce`（`now := c.clock.Now()`）与 `SetAnimatingClaim`；
6. `wg/widgets/feedback.go`（Alert 320ms）、`wg/widgets/nav.go`（Tabs 0.2s EaseOut 覆盖层）、
   `wg/widgets/anchor.go`（450ms 墙钟）、`wg/widgets/carousel.go`（fade 300ms）；
7. `wg/examples/animation/{main.go,spec.json}`；
8. 官方源码：`seed.ts` 的 8 条 `motionEase*` + `motionUnit:0.1 / motionBase:0`；
   `genCommonMapToken.ts` 的 `motionDurationFast/Mid/Slow = 0.1/0.2/0.3s`；
   `alias.ts` 的 `if (mergedToken.motion === false) 三档时长 = '0s'`。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 token 值**：`Fast/Mid/Slow = 100/200/300ms`（antd `(motionBase +
  motionUnit×n)`，`toFixed(1)s`）。现 120/320ms 是历史近似，本轮纠正。
- **D2 曲线集合**：`MotionTokens` 暴露 antd 全部 8 条命名曲线（EaseOutCirc/
  EaseInOutCirc/EaseOut/EaseInOut/EaseOutBack/EaseInBack/EaseInQuint/EaseOutQuint），
  逐值等于 CSS `cubic-bezier(...)`；旧名 `EaseIn/EaseOut/EaseInOut` 保留并映射到
  antd 语义（EaseOut/EaseInOut 同名 token；EaseIn 无官方 token，取 EaseInQuint
  加速曲线并注明）。
- **D3 cubic-bezier 求值**：按 CSS 语义实现（x 控制点钳制 [0,1]、y 不钳制、
  输入 t 钳制 [0,1]、输出不钳制——Back 曲线过冲是特性）；Newton 迭代 +
  二分兜底，精度 ≤1e-5；以浏览器 WAAPI（transform 采样，未截断）真值做 oracle。
- **D4 Controller 语义 = CSS Transitions**（antd 的动画基底）：
  - 中断/反向从**当前值**出发、按**全时长**重定向（不是剩余时长）；
  - 目标未变且正在动画 → **no-op**（CSS 重设相同值不重启过渡）；
  - 时长 0（含 ReduceMotion）→ 同帧落终值并置 `AnimCompleted`，`OnUpdate`
    恰好一次（“状态变更照走”，等价 `transition-duration:0s` 的即时终态）；
  - 值不变（from==to）不重复回调；终帧严格钳到目标（过冲只存在于中间帧）；
  - 相位来自**单调帧时钟**，不是帧计数（C15）。
- **D5 帧时钟**：`BuildContext.FrameNow func() time.Duration` 提供**本帧快照**
  （容器每帧取一次，同一帧内恒定）；`ui.Now(ctx)` 为 nil 安全入口（无宿主时
  退回包级单调时基）。所有动画起止时刻都用同一时钟，manual 时钟下确定可复现。
- **D6 续帧**：动画续帧只走两条通道——`SetAnimating(owner,on)`（paint-only
  60Hz，绝不触发整树重建）或 `RequestFrame`（会改布局的状态变更）；结束必须
  释放声明（无 60Hz 空转，C14）。
- **D7 ReduceMotion 语义**：等价 antd `theme.token.motion=false`——三档时长
  全部归零；状态变更与完成回调照走、无中间帧。数据源：Windows
  `SPI_GETCLIENTAREAANIMATION`（关闭“显示动画”）+ `WG_REDUCE_MOTION`
  环境变量覆盖（1/0 均可强制）；`Container.SetReduceMotion` 供运行期/测试
  切换并触发重建。Flutter `AnimationBehavior` 的“缩短时长”差异如实标注。
- **D8 消费端 token 使用**：Alert 离场 = `motionDurationSlow`(300ms) +
  `motionEaseInOutCirc`（官方 `alert/style` 原文）；Tabs ink-bar = 官方
  `transition: width/left/right 0.3s`（CSS 默认 `ease`，非 token；此前
  0.2s/EaseOut 为近似，本轮纠正）；Carousel fade 用 `Motion.Slow`；Anchor
  滚动 450ms 为官方硬编码（非 token），保留并注明。
- **D9 不新增组件 API**：只动引擎/主题能力与消费端内部；示例窗只做能力演示。
- **D10 无物理弹簧**：antd token 不含 spring；不新造未定义曲线。
- **D11 兼容性**：`theme.EaseIn/EaseOut/EaseInOut` 从函数改为同签名函数值
  （调用语法不变）；`MotionTokens` 只增字段不改旧字段名；`BuildContext`
  只增 `FrameNow` 字段。
- **D12 性能**：100 实例动画帧 P95 ≤16ms（§6A 失效重绘线）、稳态 ≤2ms；
  curve 求值 O(1)、无分配；动画帧禁止整树重建（paint-only 优先）。
- **D13 门禁**：headless 全量（build/vet/checkdeps/test）+ 任务探针跑完即停；
  真窗全量审计与提交留给用户（本轮明确停点）。
- **D14 文档**：04 §A4 代码块改为真实 API（旧稿的 `Repeat()/Config` 并未
  实现，删除虚构项）；对齐卡记录浏览器 oracle 数值与差异清单。

### 差异 → 任务映射

| # | 差异（现状 vs 官方） | 任务 |
|---|---|---|
| 1 | Fast 120ms / Slow 320ms（官方 100/300ms） | T1 |
| 2 | 曲线为自写二次缓动，非官方 cubic-bezier | T1 |
| 3 | 无通用 cubic-bezier 求值器（无过冲曲线能力） | T1 |
| 4 | Controller 同目标重设会重启（减速） | T2 |
| 5 | 值不变时仍触发 OnUpdate | T2 |
| 6 | 动画相位各消费端自读 `time.Now()`，无帧快照 | T3 |
| 7 | ReduceMotion 宿主未接系统“显示动画”设置 | T4 |
| 8 | Alert 320ms + EaseInOut（官方 300ms + EaseInOutCirc） | T5 |
| 9 | Tabs 0.2s EaseOut（官方 0.3s CSS ease） | T5 |
| 10 | 示例只有进度条 + 静态 Implicit，无 token/曲线/中断演示 | T6 |
| 11 | 无 100 实例动画帧性能探针 | T7 |
| 12 | 04 §A4 文档 API 与实现不一致（Repeat/Animate 虚构） | T8 |

## 1. 任务拆分（T0–T9）

- **T0 基线**：任务/计划/矩阵；跑现有 ui/theme/widgets 动画单测与
  animation 窗 selfcheck，记录基线数值。
- **T1 主题 token + 曲线**：MotionTokens 值/字段、`CubicBezier` 求值器、
  8 条官方曲线；浏览器 WAAPI oracle 单测（含过冲/钳制/端点/单调性）。
- **T2 Controller/Implicit/Tween 语义**：同目标 no-op、无变化不回调、
  中断连续性、零时长完成、终帧钳制、过冲中间帧；单测。
- **T3 帧时钟**：`BuildContext.FrameNow` + `ui.Now(ctx)` + 容器帧快照；
  迁移 animation 示例 / Tabs / Anchor / Carousel / Alert；manual 时钟确定性单测。
- **T4 ReduceMotion**：`host.ClientAreaAnimationEnabled`（SPI）+ 容器
  `WG_REDUCE_MOTION` 覆盖 + `Container.SetReduceMotion`（重建）；单测。
- **T5 消费端对齐**：Alert（300ms + EaseInOutCirc）、Tabs（0.3s + CSS ease）、
  Carousel（Motion.Slow）、Anchor（注明 450ms 非 token）；相关单测/文案同步。
- **T6 示例窗**：token 三档 + 8 曲线画廊 + 中断/反向 + Implicit/Tween +
  ReduceMotion 演示；spec.json 分区/用例/API 行同步；headless selfcheck 绿。
- **T7 §6A 探针**：`TestProbeAnimation100`（100 实例逐帧 Step/帧耗时 P95、
  mount/首帧、ReduceMotion 直落）；注册 `wg/gate.probes.json`。
- **T8 文档**：`alignment-cards/animation.md`、`antd-parity.md`（新增 Motion
  行；Alert/Tabs 行修正）、`coverage-audit.md`、04 §A4 重写。
- **T9 收口**：headless 全量门禁（build/vet/checkdeps/test ./wg/...）+
  task verify；输出真窗复验与提交交接清单（停点）。

## 2. 验收命令（headless，本轮执行）

```bash
go build ./wg/...
go vet ./wg/...
go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/examples/animation --selfcheck
go test -tags gateprobe ./wg/internal/gate/probes -run '^TestProbeAnimation100$' -count=1
```

真窗（用户复验，本轮停点）：

```bash
go run ./wg/examples/animation --audit
WG_REDUCE_MOTION=1 go run ./wg/examples/animation   # 手动观察直落
go run ./wg/cmd/wg-gate run                         # 全量门禁（提交前）
```
