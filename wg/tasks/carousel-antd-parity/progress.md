# Carousel 对齐进度

## 2026-12-11 · T0 规格冻结与基线

- 官方源码：`components/carousel/index.tsx`、`style/index.ts` 全量精读；
  `@ant-design/react-slick@1.1.2`（default-props / inner-slider / track）
  核对 autoplay/fade/克隆语义。
- 官方 UMD 实测（antd@5.29.3 + React18 + dayjs，reset.css，本地 file://，
  600×160、4 页）：
  - 根/滑块高 160（内容决定）、无边框无内距；页内容 #364D79、h3 16.38/500；
  - 圆点 absolute bottom 12、高 3、flex 居中、z 15；li 16×3 content-box、
    margin 0 4、radius 3、transition all .3s ease；激活宽 24 实白；
    button bg #FFF opacity .2 hover .75、::after inset −4 扩命中；
  - 箭头 16×16、left/right 8、top 50% −50%、白、opacity .4→1、
    transition opacity .3s；chevron ::after 11.3125 border-left/top 2px、
    radius 1、prev −45° / next 135°；
  - fade：同 x 叠放、opacity 1/0、z 999/998、transition opacity .5s ease；
  - autoplay：autoplaySpeed 3000、实际 interval=3000+50、pauseOnHover、
    手动切页 autoPlay("update")；speed 500 / cssEase ease（easing 未接线）。
- 现状基线：`carousel.go` = SetVisible 切页 + 页下方 8/10 圆点（Primary）+
  32×32 黑底箭头 + 300ms 单页淡入 + Build 重置 autoplay。
- 差异 10 项 → plan.md 映射；决策 D1–D12 冻结。

## 2026-12-11 · T1–T4 实现与验证

- `carousel.go` 重写：根 Stack + 页层 Clip；页无 chrome；圆点覆盖层
  （16×3 白条、间距 8、底距 12、激活 24、命中壳 ±4、0.3s ease 宽迁移）；
  箭头 16×16 自绘 chevron（±8、垂直居中、0.4→1）；fade 500ms CSS ease
  双向交叉（进入页在上）；autoplay 跨 Build 持有、`Autoplay+50ms`、
  悬停暂停、手动切页重置。
- 单测：Step/FadeState/FadeCross/DotsOverlay/AutoplayPause；
  像素：DotPixel（白 24×3、非激活≈#5E7194、间距 8 透底、底距 12）、
  ArrowHoverPixel（0.4 无实白→悬停实白）、DotClickTransition（中间帧+
  终态 16/24）、SlideContentSwitchPixel（数字 1→2 墨水变化 37px）。
- 示例：官方 4 demo（基本/自动切换/渐显/切换箭头），480×160、
  #364D79、白色 16.38/500 数字居中；spec 4 段 10 用例。
- 诊断教训：
  1) `Label` 在受宽父级里按父宽排版且行起点 0（desiredText 取父 MaxW），
     文本靠左；demo 改用自然宽 `scene.Text` + Box Center（不改 Label API）。
  2) 细笔画数字的 colorRatio（>231）与页面切换 colorDelta 比值过低
     （0.3–0.9%），切换状态以圆点宽度迁移为主证；内容切换由单测像素与
     fade 单测/探针覆盖。
- 真窗 `--audit`：**failed=0**（7 pages / 37 findings）：
  圆点 24/16×3、间距 8.0、底距 Δ0（15 锚）、激活白占比 0.950、
  非激活 #5E7194 0.962、点击后 24/16 迁移；箭头 16×16、x 锚 Δ0（8/456）、
  垂直居中 Δ0；悬停 delta 0.213；fade/箭头点击后圆点迁移全 PASS。
- 探针 `TestProbeCarouselParity`：100 实例 mount ≤50ms、切页/hover/圆点帧
  ≤16ms、fade 双页+中间透明度观测，PASS。
- 聚焦回归：`go test ./wg/widgets` 全绿；`go test -tags gateprobe
  ./wg/internal/gate/probes -run TestProbeCarousel` 全绿；
  `go build ./wg/...`、`go vet`、`checkdeps` 通过。

## 2026-12-11 · 全量门禁失败项根修（audit clear）

- 首次全量门禁（tree 6749d438）唯一失败：textarea「粘贴长行后 Home
  视口回到行首」。失败签名：clear 未生效、视口停在上一 case 的分裂标记，
  说明 clear 的聚焦点击落空（满屏 TextArea 的节点中心在视口/裁剪外，
  `BoundsInRoot().Center()` 直接注入点到空处 → 焦点与后续键盘事件丢失）。
- 根修 `wg/examples/internal/audit/spec.go` Clear 分支：改用
  `clickPointIntoView`（与 Click 同口径：稳定点 + 注入点可命中 + 自动滚动），
  不再直接取节点中心。
- 复验：`go run ./wg/examples/textarea --audit` 连跑 2 次 failed=0；
  `go test ./wg/examples/internal/audit` 全绿；`go build ./wg/...` OK。
- 待重跑全量门禁（新 tree 含本修复 + 重新 verify 证据）。

## 2026-12-11 · 勘误：textarea clear 归因

- 上文「根修满屏 TextArea 中心点在视口外导致焦点落空」为**未证实归因**：
  失败 case「粘贴长行后 Home 视口回到行首」的目标是 140 高的首个
  TextArea（taSmall），其中心通常不在视口外；该失败在单窗 3 次均未复现。
  clickPointIntoView 改动因此定位为“加固”，不是根因修复。
- 机制收口移至 `tasks/textarea-audit-clear`：clear 点击后焦点自校验 +
  重试（耗尽显式失败），键序列 Down/Up 完整、文本未变化时重试；A/B 回归
  证明视口外中心点击不聚焦、新 clearTarget 滚动聚焦并真正清空。
