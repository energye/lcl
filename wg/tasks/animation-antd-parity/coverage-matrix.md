# 动画能力 antd 语义对齐 · 覆盖矩阵

> 状态：已覆盖 = 有回归单测/探针证据；待真窗 = 需用户真窗复验。
> 基准：antd 5.29.3 motion seed/map tokens + Motion 规范；无对应项按
> CSS Transitions / Flutter / WPF 语义。

| # | 语义点 | 官方依据 | 状态 | 证据/用例 |
|---|---|---|---|---|
| F1 | Fast/Mid/Slow = 100/200/300ms | `genCommonMapToken.ts` | 已覆盖 | `TestMotionTokensMatchAntd` |
| F2 | 8 条命名曲线逐值等于 CSS cubic-bezier | `seed.ts` | 已覆盖 | `TestCubicBezierBrowserOracle`（WAAPI 真值表，2e-4） |
| F3 | cubic-bezier 求值语义：输入钳制/过冲输出/端点/线性退化 | CSS Easing Level 2 | 已覆盖 | `TestCubicBezierSemantics` |
| F4 | Controller 墙钟相位、掉帧不变慢 | C15 | 已覆盖 | `TestControllerWallClock` |
| F5 | 中断/反向从当前值、全时长重定向（CSS） | CSS Transitions | 已覆盖 | `TestControllerRetargetFromCurrent` |
| F6 | 同目标重设 no-op（不重启减速） | CSS Transitions | 已覆盖 | `TestControllerSameTargetNoRestart` |
| F7 | 值不变不重复 `OnUpdate` | CSS（无过渡不发事件） | 已覆盖 | `TestControllerNoUpdateWhenUnchanged` |
| F8 | 时长 0（ReduceMotion）同帧完成 + 回调一次 | `alias.ts` motion:false | 已覆盖 | `TestControllerZeroDurationStillCompletes`、`TestImplicitReduceMotion` |
| F9 | 终帧严格钳到目标；过冲只存在于中间帧 | CSS Transitions | 已覆盖 | `TestControllerOvershootSnapsToTarget` |
| F10 | Implicit 同目标不重启、改目标续走 | 隐式动画语义 | 已覆盖 | `TestImplicitDoesNotRestartOnSameTarget` |
| F11 | Tween 曲线插值/端点/过冲/Lerp | — | 已覆盖 | `TestTweenAt`、`TestTweenCurveOvershoot` |
| F12 | 单帧时钟快照（同帧恒定，manual 确定） | Flutter frame timestamp | 已覆盖 | `TestFrameNowStablePerFrame` |
| F13 | `ui.Now(ctx)` 无宿主退化且单调 | 成熟框架 | 已覆盖 | `TestNowFallback` |
| F14 | 动画续帧不空转（结束即释放） | C14 | 已覆盖 | `TestAnchorClickScrollAnimation`、`TestTabsAnimEndsOnTicker`、探针 builds=1 |
| F15 | ReduceMotion ← 系统“显示动画”关闭 | antd motion:false / Windows SPI | 已覆盖 | `TestClientAreaAnimationEnabled`（查询无 panic）、`TestReduceMotionEnvOverride` |
| F16 | `Container.SetReduceMotion` 触发重建与归零 | — | 已覆盖 | `TestSetReduceMotionRebuilds` |
| F17 | Alert 300ms + EaseInOutCirc | `alert/style/index.ts` | 已覆盖 | Alert 单测（ReduceMotion/关闭流程） |
| F18 | Tabs 0.3s + CSS ease（官方 ink-bar） | `tabs/style/index.ts` | 已覆盖 | `TestTabsAnimEndsOnTicker`（帧时钟判定结束） |
| F19 | Carousel fade 用 Motion.Slow | 引擎 token 纪律 | 已覆盖 | `TestCarouselFadeTickPostsToUI` |
| F20 | 100 实例动画帧 P95 ≤16ms、零重建 | §6A | 已覆盖 | `TestProbeAnimation100`（240×8 ×100：P95≈7.0–8.7ms，builds=1） |
| F21 | 示例窗 token/曲线/中断/ReduceMotion 演示 + spec | 06 规范 | 已覆盖（headless） | animation selfcheck `demos=4 apiRows=10 degraded=0` |
| F22 | 文档 04 §A4 与实现一致 | 验收事实源 | 已覆盖 | `alignment-cards/animation.md`、04 §A4、总账/覆盖对账 |
| F23 | 真窗审计（animation + 全窗） | AGENTS 全量门禁 | 待真窗 | 用户执行 `go run ./wg/examples/animation --audit` |
| F24 | 选择性重绘：Ticker 只标动画节点（伤害<整窗） | 成熟框架 RepaintBoundary | 已覆盖 | `TestTickerSelectiveDamage`、探针 maxDamage=600399<1.8M |
| F25 | 起点首帧锚定（无开场跳变） | Flutter Ticker | 已覆盖 | `TestControllerStartAnchorsOnFirstTick` |
| F26 | 圆角裁剪精确（等价 antd overflow:hidden） | `progress/style` inner overflow | 已覆盖 | `TestClipRRectIsExact`（与 ClipPath 逐字节一致、药丸外 0 像素） |
| F27 | 进度药丸低进度填充不戳出圆角 | antd Progress line | 已覆盖 | `TestProgressLineClipsFillToPill`、探针 outsidePill=0（2–260px） |
| F28 | 空 scissor 帧不得污染蒙版缓存 | —（本轮缺陷） | 已覆盖 | `TestClipRRectEmptyScissorDoesNotPoisonCache` |
| F29 | 暂停帧滚动往返保持（blit/局部脏） | —（本轮缺陷） | 已覆盖 | `TestScrollRoundTripKeepsPausedAnimation` |
