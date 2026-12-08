# Button antd 对齐 · 进度

## R0 · 审计与规格冻结（2026-12-08）

- 审计输入：antd 5.29.3 `button.tsx`（433 行）/ `buttonHelpers.tsx` /
  `button-group.tsx` / `DefaultLoadingIcon.tsx` / `style/index.ts`（842 行）/
  `style/token.ts` / `theme/util/alias.ts` / demo 19 个；官方 UMD
  （antd@5.29.3 + React 18.3.1 + dayjs，本地 file:// 加载）真实 DOM 计算样式
  与 `theme.getDesignToken()` light/dark 实测。
- 关键实测：阴影三段（rgba(0,0,0,.02)/rgba(5,145,255,.1)/rgba(255,38,5,.06)）；
  两字中文 span=`确 定`（1 空格，letter-spacing 实测 normal——0.34em 规则因
  textContent 含空格不触发）；圆钮 padding 0 / minWidth 32；large radius 8；
  禁用 rgba(0,0,0,.04)；边界盒所有类型含 1px 边框。
- 差异清单 13 项（plan.md 差异→任务映射），范围外 9 项（issues.md KNOWN）。
- 基线：`go test ./wg/widgets -run Button` PASS；`--audit` pages=8 failed=0
  droppedInput=2。

## R1 · T1 theme/Style + T2 Button 重写（2026-12-08）

- theme 新增 5 token（light/dark，官方 getDesignToken 实测）：ControlOutline
  rgba(5,145,255,.1)/rgba(23,117,249,.31)、ControlTmpOutline rgba(0,0,0,.02)/
  rgba(255,255,255,.04)、ErrorOutline rgba(255,38,5,.06)/rgba(238,38,56,.11)、
  DangerBgActive #FFCCC7/#5B2526、DangerBorderHover #FFA39E/#7E2E2F；
  theme_test 黄金值断言。
- ui.Style：disabled 底 SurfaceHover→**SurfaceDisabled**；StyleOf large 圆角
  **8**（ui_test 补断言）。
- button.go 重写：
  - 样式链 = StyleOf → dangerize（disabled 直返）→ ghost（禁用以 b.Disabled
    为准，loading 不掺）→ loading opacity；图标/文字颜色统一取 st.Foreground。
  - danger 全交互态：outlined/dashed hover 底白 + bd DangerBorderHover；
    text hover 底 DangerBg / active 底 DangerBgActive 且 fg 保持 DangerHover
    （官方 quirk）；link 仅前景；solid 仅底。
  - 两字中文官方机制：插 1 个 ASCII 空格（单文本节点），no 字距；新增
    `AutoInsertSpace *bool`（nil=true）；Icon/text/link/关闭时不插。
  - 几何：bw=1 恒占位（text/link 透明边框 +2px）；circle padding0+minWidth=h；
    icon-only=w=h；round=h/2；large 圆角来自 StyleOf。
  - 投影：default/dashed→ControlTmpOutline、solid primary→ControlOutline、
    danger→ErrorOutline（Dy=2, Blur=0）；text/link/ghost/disabled 无。
  - loading：`LoadingDelay`/`LoadingIcon`/`loadingNow()`（uiTimer 延迟标脏；
    延迟窗可点；光标 default；SetAnimating 跟随 effective loading）。
- 单测：`button_test.go` 新增 9 条（空格矩阵/几何/danger 全态/投影/延迟图标/
  ghost 配色/命中）；`button_visual_test.go` 3 条像素（三档投影条带混合色、
  danger text hover/active 底色、danger+disabled 禁用灰）。全部 PASS。

## R2 · T4 示例与 spec（2026-12-08）

- 示例新增 3 卡（两字中文自动空格 / 加载延迟与自定义图标 / 危险禁用）+
  iconRow 追加 circle 文本钮 `A`；API 行 11→14（AutoInsertSpace/LoadingDelay/
  LoadingIcon）；What 更新。
- spec：新增 danger hover 边框/底色 2 例、circle-A 宽 32 1 例、新 3 段 8 例；
  禁用 token 改 SurfaceDisabled（tol 收紧 3）；共 **9 段 34 用例**。
- **跨窗影响**：两字中文按钮文本锚变化（"确定"→"确 定"）。全仓扫描后按
  变体语义更新：animation 停止、app 刷新/导出、badge 消息、form 提交、
  modal 警告/错误、popconfirm 删除、alert 详情（Default+danger 插空格）；
  alert 撤销为 text 变体**保持"撤销"**（官方不插）。
- 真窗审计：button failed=0（pages=12；droppedInput=158——加载中按钮持续
  动画使平台输入屏蔽计数升高，非失败项）；animation/app/badge/form PASS；
  alert 首轮因旧锚失败、修正后待复跑；modal/popconfirm 待结果。

## R3 · T6 探针（2026-12-08）

- `wg/internal/gate/probes/button_test.go`（gateprobe）：100 实例混合
  type/danger/ghost/两字中文/图标/大小，mount+首帧、稳态 P95、hover/点击
  链路、失效重绘、loading 只重录不重建。
- 实测：mount≈16.8ms、steadyP95≈0、hover≈11.7ms、click≈10.0ms、
  inval≈13.5ms、spinP95≈13.5ms（全部达标）；已注册 `button-perf-100`。

## R4 · 用户真窗复验反馈修复（2026-12-08）

用户复验四问与处置：

1. **尺寸行未居中（示例）**：「图标/形状/尺寸/block」卡 Small(24)/Large(40)
   同行顶对齐 → 行改为 `CrossCenter`（antd Space 习惯）；spec 增
   「Small 与 Large 垂直居中」（vAlign Δ≤2）。
2. **Block 按钮 0×0（组件+引擎，真 bug）**：`SetFlex(1)` 在纵向 Flex 里
   分配的是高度 → 按钮塌成 0×0（用户看到"它在下面/是不是按钮"）。引擎
   新增 `scene.Node.SetFillWidth`（CSS width:100%，placeFlex/placeStackLike/
   placeWrap 落实，无界父宽退化自然宽）+ button 改用它；`TestFillWidth`
   锁定；spec 增「Block 占满父宽」（widthAtLeast 300，修复前 0 必红）。
3. **"+" 偏右下（组件，真 bug）**：icon 绘制链
   `Scale(k).Concat(Translate(1,1))` 的 Translate 在缩放前生效 → 24px 时
   +0.5px、14px 时 +0.58px 偏右下（icon-only 按钮肉眼可辨）。移除该平移
   （图标路径本就按 24×24 几何居中）；像素测试锁定 plus24 墨迹质心
   11.5（像素坐标；旧值 12.5）。
4. **ghost Default 点击无反馈（官方语义，非 bug）**：官方 default ghost 的
   hover/active 均无颜色变化（hoverStyle/activeStyle 为空，仅 background
   transparent）；antd 的点击反馈来自 **Wave 点击波纹**——wg 如实标注未实现
   （KNOWN-1），是否补 Wave 待拍板（新增引擎动画特性，量级一轮）。

复验结果：button `--audit` pages=12 failed=0（10 段 36 用例）；selfcheck
ok（nodes=315/degraded=0）；scene/widgets 全绿。任务 reopen → verify →
全量门禁 → close 重走。

## R5 · 复验追加：Block 文本居中（2026-12-08）

- 用户追问「Block 占满，按钮文本不应居中吗」：**组件 bug**——Block 走
  fillWidth 拉伸后，文字仍按 Build 时**自然宽**手算偏移（contentX），
  最终宽度由布局给出 → 文字贴左。
- 修复（antd 语义落地）：图标/文字改入**内容行 Flex(Horizontal, gap)**
  （MainCenter + CrossCenter + SetFillWidth），按钮盒 `SetAlign(Center)`
  垂直居中；居中由**布局时**求解（与 CSS justify-content:center 同构）。
  固定宽按钮几何不变（逐值同前）；删除手算 contentX/SetMargin 逻辑。
- 回归：TestButtonGeometry 新增 Block/固定宽文本中心断言（x±0.5、
  y±1）；TestButtonLoadingDelay 改查内容行子节点数；button `--audit`
  pages=12 failed=0；selfcheck ok（nodes=350）。任务 reopen → verify →
  全量门禁 → close 重走（tree 待记）。

## R6 · Wave 点击波纹（2026-12-08 用户点名补齐）

- 依 antd `_util/wave` 5.29.3 源码全量对齐：6px 光晕（box-shadow 0→6px
  0.4s EaseOutCirc + 透明度 .2→0 尾巴截断 1.2s，官方 2s 但 <1/255 不可辨）；
  click 触发（键盘 Enter/Space 同路径）；颜色=边框>底色>Primary（白色/
  透明过滤）；text/link 不包 Wave、loading/禁用排除；Checkbox 仅勾上向、
  Checkbox/Radio/Radio.Button 走 0.3s quick；Switch 正常时长（loading 中
  点击仍有波纹）。FloatButton/Segmented 经源码核对**不使用** Wave。
- 引擎：`scene.Node.SetPaintOverscan`（伤害按外溢扩边）+ 波纹驱动走
  `ctx.Ticker`（只标波纹节点脏 → 伤害区重画 + 保层缓存，非 SetAnimating
  整窗重录）；1.2s 后注销回调 + 重建移除，C14 零帧静止有测试锁定。
- 开关：`theme.Data.NoWave`（零值=启用，antd ConfigProvider wave.disabled
  等价；ThemeProvider 子主题=嵌套）。
- 挂接：Button（activate）、Checkbox（勾上 quick）、Radio（每次点击 quick）、
  RadioGroup Button 组（逐选项状态 quick）、Switch（tap，loading 中仍波纹）。
- 测试：wave_test.go 6 条（像素环带/开关/排除/控件触发/生命周期）；
  button spec +1（Default 外环带）、switch spec +1（轨道下缘外环带）；
  button-perf-100 增加 Wave 动画帧 P95（best-of-2 窗）。
- **真窗调试两处根因**：①起点若用事件时刻的"上一帧快照"，空闲窗里下一帧
  可能相隔较长 → 波纹瞬间过期（探查：400ms 存在 ×0）；改为 press 只登记、
  **下一帧 Build 帧时钟锚定**；②runCase 在 then 前固定 400+400ms 落帧等待，
  与 1.2s 波纹寿命赛跑 → colorDelta 恒 0.000；改 **`wave-ripple` 审计模板**
  （模板内点击 + 900ms 窗口密采样下缘外环带，任意帧 ≥1% 即过）。另加每用例
  前置 `settleWaves` 等波纹消失，修 switch loading no-op 残留假失败（0.058）。