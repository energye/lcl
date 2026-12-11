# Carousel antd 对齐（现有实现收口）· 组件开发计划

> 状态：IMPLEMENTED（2026-12-11；T1–T6 完成，单窗审计 failed=0，
> 待用户真窗复验 → 全量门禁 → close → 提交授权）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/carousel.go`
>
> 关联：`wg/examples/carousel/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`（Carousel 行）、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/carousel.md`（新）
>
> 基准：**antd 5.29.3** `components/carousel/{index.tsx,style/index.ts}` +
> `@ant-design/react-slick@1.1.2`（inner-slider/track/default-props）+
> 官方 demo（basic/autoplay/fade/arrows）；关键值用官方 UMD
> （antd@5.29.3 + React18 + dayjs，reset.css，Windows Chromium file://）
> 实测复证（2026-12-11）。

---

## 0. 新会话先读

1. 本文件 + `progress.md`；
2. `wg/widgets/carousel.go`（现状：SetVisible 切页、圆点行在页下方、
   32×32 黑底箭头、300ms 单页淡入）；
3. `wg/widgets/carousel_test.go`、`wg/internal/gate/probes/carousel_test.go`；
4. `wg/examples/carousel/{main.go,spec.json}`；
5. `docs/wg-engine/alignment-cards/carousel-arrows-fade.md`（上轮箭头/fade 卡）。

### 官方实测基线（2026-12-11，antd@5.29.3 UMD 计算样式）

| 项 | 实测值 |
|---|---|
| 根/滑块 | 无内距无边框；高度=页内容高（demo 160）；`.slick-list` overflow hidden |
| 圆点容器 | absolute、left/right 0、**bottom 12**、height 3、flex 居中、z-index 15（覆盖内容） |
| 圆点 li | content-box **16×3**、margin 0 4（**间距 8**）、radius 3（3px 高钳制为 1.5）、transition all **0.3s ease**、溢出 hidden |
| 激活圆点 | width **24**；li::after 白色实条（`--dot-duration` 未设 → animation-duration 0s，立即满宽） |
| 圆点 button | bg `colorBgContainer`（#FFF）、opacity **0.2**、hover **0.75**、transition 0.3s ease；button::after inset −4（命中区高度 11） |
| 箭头 | 16×16、left/right **8**、top 50% translateY(−50%)、color **#FFF**、bg 透明、opacity **0.4**、hover/focus **1**、transition opacity 0.3s、z-index 1 |
| 箭头 chevron | ::after 11.3125×11.3125、border-left/top 2px、radius 1、prev rotate −45° / next 135°（菱形两臂撑满 16×16，臂宽约 8） |
| fade 页 | 全部同 x 叠放（left=−i×w）、opacity 1/0、zIndex **999/998**、transition `opacity 0.5s ease, visibility 0.5s ease` |
| scrollx 页 | track 水平排布 + translate3d 动画 500ms；infinite 克隆两份 |
| autoplay | 默认 false、autoplaySpeed **3000**；react-slick 实际 interval=**autoplaySpeed+50ms**；pauseOnHover **true**；手动切页 `autoPlay("update")` 重置定时；pauseOnDotsHover false |
| speed / cssEase | react-slick speed 500ms、cssEase 默认 **ease**（antd `easing` prop 未接线，属死 prop） |
| dots 数量 | 单页也渲染 1 个圆点；箭头也渲染（infinite 默认 true） |
| 官方 demo 内容 | h3：margin 0、height **160**、line-height 160、text-align center、color #FFF、bg **#364D79**、font-size 16.38、weight 500 |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 范围 = 现有 API**：`Slides` / `Autoplay`(int ms) / `Width` / `Height` /
  `Arrows` / `Fade` 与 `Next()` / `Prev()` / `GoTo(i)` / `Current()`。
  官方 `effect=scrollx` 水平滑轨动画、`dotPosition`(top/left/right)、vertical、
  draggable/swipe、`infinite=false`、`speed`/`easing`、afterChange/beforeChange、
  `adaptiveHeight`、`waitForAnimate`、`initialSlide`、rtl、dots className、
  `autoplay={dotDuration}` 进度条、组件级 token 覆盖 **不做**，台账如实标注。
- **D2 结构**：根 `Stack`(w×h，label `carousel`) → 页层 `Stack`
  （label `carousel-slides`，`SetClip` 裁剪）+ 箭头层 + 圆点层（后两者覆盖）。
  **删除页框**（SurfaceSunken 底 + Border）与隐式 `Center` 对齐：
  官方页内容自负视觉、默认块级顶左；wg 页内容自行定尺寸/对齐。
- **D3 圆点**：覆盖层、底距 12、16×3、间距 8、radius 1.5、色 `Color.Surface`
  （=colorBgContainer）；非激活 opacity 0.2、hover 0.75、激活 1 且宽 24；
  激活宽迁移 300ms `theme.CubicBezier(.25,.1,.25,1)`（CSS ease）；
  命中壳 = 视觉条四周各外扩 4px（官方 button::after inset −4），
  视觉条 label `carousel-dot-bar`，命中壳 label `carousel-dot`。
- **D4 箭头**：`Arrows` 时总是渲染（单页也渲染，点击 no-op；官方实测如此），
  16×16、左右距 8、垂直居中、色 #FFF；opacity 0.4 / hover 1；
  chevron 自绘 2px 描边（约 8×16 两臂，radius 1 近似）；命中 label
  `carousel-prev` / `carousel-next`。hover 的 0.3s opacity 过渡不做
  （Button 轮先例：hover 颜色过渡差异如实标注），终态一致。
- **D5 fade**：`Fade=true` = 官方 `effect="fade"`；切页双向交叉淡入淡出，
  500ms CSS ease（react-slick speed/cssEase），进入页叠在旧页之上
  （官方 zIndex 999/998），旧页透明度 1→0、新页 0→1；过渡期间旧页
  不响应命中；结束后旧页 `SetVisible(false)`（官方保留 DOM opacity 0，
  视觉等价）。过渡中再次切页按新一段重启（官方 CSS 逐页中断语义近似，
  对齐卡标注）。`Fade=false` 保持 SetVisible 瞬间切页 = 官方 scrollx
  轨道动画的已知缺口（D1）。
- **D6 autoplay**：`Autoplay`(ms) 合并表达官方 `autoplay + autoplaySpeed`；
  `0`=关，`>0`=开启且间隔为该值；定时器实际间隔 = 值 + **50ms**
  （react-slick 实测 quirk）；**悬停整卡暂停**（pauseOnHover=true，根
  Enter/Leave），移出恢复；手动切页（点圆点/箭头/Next/Prev/GoTo）重置
  定时（官方 `autoPlay("update")`）；Build 不再每次重置；圆点悬停不暂停。
- **D7 尺寸**：`Width/Height` 为 wg 扩展（官方由内容决定高度）；默认值
  480/180 保持不变；示例统一 480×160（官方 demo 内容高 160）。
- **D8 示例**：照官方 demo 建 4 卡：**基本 / 自动切换 / 渐显 / 切换箭头**
  （位置/dot-duration/component-token 依赖未实现 API，不建卡）。页内容
  复刻官方 contentStyle：480×160、bg #364D79、白色数字 16.38/500 居中；
  自动切换卡 Autoplay=3000 保持真实轮播（审计不在该卡做像素/激活位断言）。
- **D9 颜色**：圆点 `theme.Color.Surface`；箭头官方硬编码 #FFF（暗色模式
  同为白）。页框删除后不再使用 SurfaceSunken/Border。
- **D10 测试锚**：`carousel`（根）、`carousel-slides`（页层）、
  `carousel-page`、`carousel-prev/next`、`carousel-dot`（命中壳）、
  `carousel-dot-bar`（几何/取色锚）。
- **D11 验证**：单测覆盖循环切页、fade 双向半程透明度、圆点几何/宽度迁移、
  autoplay 定时与悬停暂停；像素回归覆盖白条 16×3/24×3、底距 12、箭头
  0.4→1；§6A 探针覆盖挂载/切页/fade 帧/圆点迁移/箭头 hover/100 实例。
- **D12 文档**：antd-parity Carousel 行与 coverage-audit 同步；对齐卡
  `alignment-cards/carousel.md` 记录基线、决策与剩余缺口；上轮
  `carousel-arrows-fade.md` 保持历史。

### 差异 → 任务映射

| # | 差异（改前） | 任务 |
|---|---|---|
| 1 | 圆点 8/10px 圆形、Primary 色、位于页下方占布局、无过渡 | T1/D3 |
| 2 | 箭头 32×32 黑底圆钮（非官方透明 chevron） | T1/D4 |
| 3 | 每页自带 SurfaceSunken 底 + Border + 隐式居中 | T1/D2 |
| 4 | fade 300ms EaseOut 单页淡入（旧页瞬灭） | T1/D5 |
| 5 | autoplay 每次 Build 重置、无悬停暂停、间隔无 +50 | T1/D6 |
| 6 | 单页时箭头隐藏（官方渲染） | T1/D4 |
| 7 | 无圆点宽迁移过渡 | T1/D3 |
| 8 | 旧 spec：Primary 圆点、切页文本断言弱（隐藏页也在树中） | T3 |
| 9 | 示例内容非官方 demo 形态（两卡） | T3/D8 |
| 10 | 无本组件像素回归；旧探针仅箭头+fade | T4/T5 |

### 工程约束

- 先冻结规格（本文件）再实现；每轮跑聚焦回归，最终全量门禁。
- 不引入第三方依赖；不加与功能无关的重构；动画时长/曲线集中常量化。
- 验收优先数值/几何证据；审计断言用几何/像素，不依赖隐藏节点文本。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与 UMD 基线 | 无 | 本文件、progress 基线、task 创建 |
| T1 | P0 | carousel.go 重写（结构/圆点/箭头/fade/autoplay） | T0 | `wg/widgets/carousel.go` |
| T2 | P0 | 单测与像素回归 | T1 | `carousel_test.go`、`carousel_visual_test.go` |
| T3 | P0 | 示例 4 demo + spec 重写 | T1 | `wg/examples/carousel/` |
| T4 | P1 | §6A 探针注册与实测 | T1 | `wg/gate.probes.json`、probes、task probe |
| T5 | P0 | 聚焦回归 + 单窗真窗审计 | T2/T3/T4 | 审计报告、停点：用户真窗复验 |
| T6 | P1 | 文档/台账/对齐卡 | T5 | parity、coverage、alignment-card |
| T7 | P0 | 任务 verify → 全量门禁 → close | T6 | 门禁报告、task CLOSED |
| T8 | P0 | 停点：提交授权 | T7 | 双仓提交（等用户明确指令） |

---

## 2. 任务详情

### T1 · 组件重写

- 根 Stack + 页层 Clip；页无 chrome；fade 时按「旧页 → 进入页」重排叠放。
- 圆点覆盖层：flex 居中、底距 12；命中壳外扩 4；控制器驱动宽度迁移。
- 箭头：16×16 CustomPaint chevron；hover 即时 0.4→1。
- fade：500ms `theme.CubicBezier(0.25,0.1,0.25,1)`，16ms 续帧；
  `fadeFrom` 记录旧页。
- autoplay：uiTimer 跨 Build 持有，间隔 `Autoplay+50ms`；根 Enter/Leave
  暂停/恢复；手动切换重置。

**验收**：`go build ./wg/...`、`go test ./wg/widgets -run TestCarousel` 全绿。

### T2 · 单测与像素回归

- `TestCarouselStep`（保留）、`TestCarouselFadeState`（调整）、
  新增 `TestCarouselFadeCross`（半程两页可见且透明度和≈1）、
  `TestCarouselDotsGeometry`（16/24×3、间距 8、底距 12、叠加不占高）、
  `TestCarouselAutoplayPause`（定时/悬停）。
- 像素回归：白色条带 16×3 / 24×3、底距 12、箭头 hover 亮度变化。

**验收**：聚焦测试全绿；像素断言不依赖截图人工判读。

### T3 · 示例与 spec

- 4 demo：基本/自动切换/渐显/切换箭头，官方 demo 内容。
- spec 4 段：圆点几何与颜色、点击迁移、fade 切换、箭头几何/hover/回绕。
- `structure.apiRows` 与实际 API 行数一致。

**验收**：`go run ./wg/examples/carousel --audit` → failed=0、specFailed=0。

### T4 · §6A 探针

- `TestProbeCarouselParity`：mount ≤50ms、切页 ≤16ms、fade 逐帧 ≤16ms、
  圆点迁移 ≤16ms、箭头 hover ≤16ms、100 实例 mount ≤50ms。
- 注册 `carousel-antd-parity` 探针，covers 含 carousel.go、示例、测试。

### T5–T8

- T5 聚焦回归 + 单窗真窗审计 → **停点 1：用户真窗复验**。
- T6 文档/台账/对齐卡（对齐卡含剩余缺口清单）。
- T7 `task verify` → `wg-gate run` 全量门禁 → `task close`。
- T8 **停点 2：提交授权**（双仓分别提交，未授权不提交、不 push）。
