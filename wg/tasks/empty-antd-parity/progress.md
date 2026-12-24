# Empty antd 对齐 · 进度记录

## 2026-12-24 · T0 规格冻结与任务建档

### 基线

- `go test ./wg/widgets -run TestEmpty -count=1` → PASS（旧 1 条结构断言）。
- `go run ./wg/examples/empty --audit` → `pages=1 elements=0 failed=0`（旧 1 卡 4 用例）。
- `go run ./wg/examples/empty --selfcheck` → `demos=1 apiRows=3 nodes=118 ok=true`。

### 官方实测（antd 5.29.3；UMD 无头 Edge）

缓存 `.cache/antd-empty/`（antd-5.29.3.tgz、es/empty 源码、umd 实测页
`measure.html`/`measure2.html` 与 dom/out 结果）。

- 根：`margin-inline 8`、14/22、居中；parent 600 → 根宽 584；默认有描述高 130、
  无描述 100；simple 有描述 70、无描述 40；children 178；无描述 + children 148。
- simple 根加 `.ant-empty-normal`：`margin-block:32px`；simple 图区高 40、默认 100；
  图区间距 0、图下 8、footer 上 16（无描述时与图 8 塌缩取 16）。
- 默认图 svg attr 184×152，条 `.ant-empty-image` 高 100（max-width:100%），
  meet 后墨迹 121.05×100 居中于 184×100 盒；simple 64×41 → 墨迹 62.44×40 居中于
  64×40；`imageStyle.height=60`：图区/盒高 60。
- 颜色：描述 colorTextDescription；默认图 #F5F5F7/.8、#AEB8C2、#DCE0E6、#FFF，
  dark 整图 opacity .65；simple light #D9D9D9/#F5F5F5/#FAFAFA、dark
  #3E3E3E/#272727/#1D1D1D（token 合成）；默认图 gradient 引用无定义 → 不绘制。
- 官方 5 demo：basic / simple / customize / config-provider / description。

### 决策

见 `plan.md` D1–D10；差异 7 项映射 T1–T5。现状 Empty 为 40px 灰圆+两级文案+Width，
API/视觉均与官方不符；台账缺 Empty 主表行与对齐卡。

### 下一步

- T1：重写 Empty + 官方插图矢量绘制 + 单测（RED → GREEN）。

## 2026-12-24 · T1 Empty 重写 + 官方插图 + 引擎对齐修复

### 组件

- `wg/widgets/display.go` Empty 重写（破坏性 API，D1）：
  - `EmptyImage`（`EmptyImageDefault`/`EmptyImageSimple`）、`Src image.Image`、
    `ImageHeight float32`、`Description *string`、`Child ui.Widget`、
    `Width float32`（wg 布局扩展）；删除旧 `Text`/`Subtext`。
  - 外层透明 margin 盒（margin-block 0/32、水平 padding 8、FillWidth 或显式
    宽 W+16）→ `empty` 根列（FillWidth）→ `empty-image` CustomPaint +
    `empty-description`（TextDescription 14/22 AlignCenter FillWidth）+
    `empty-footer`（Child，FillWidth+MainCenter，顶距 16）。
  - 描述三态：nil 默认「暂无数据」；空串/纯空白隐藏；自定义文本；间距：图→
    描述 8、描述→footer 16、无描述时图→footer 16（CSS 外边距塌缩等价）。
- `wg/widgets/empty_art.go`：官方 5.29.3 SVG path 烘焙（arc→cubic、group
  translate 烘焙；无 defs 的 gradient 子路径与浏览器同口径跳过）；默认图固定
  色 + dark `SetOpacity(0.65)`；simple 三色由 `Color.Surface` + fill 透明度
  合成；SVG 盒规则（attrW / max-width 100% / height 100% / meet 居中）；
  自定义 `Src` DrawImage 双线性等比居中。

### 引擎修复（文本盒内对齐）

- 现象：多行/单行 `text.AlignCenter` 在节点盒内不居中（居中失效）。
- 根因：① `scene.desiredText` 把节点宽回填为排版目标宽，但绘制仍按
  `Layout.Size.W`（自然行宽）左起；② `raster/textdraw/painter.go` 计算
  `LineX(i)` 后字形仍用行内 `g.X` 绘制（搜索窗口用了 `xLine`，绘制漏加）。
- 修复：`scene/paint.go recordText` 按 `n.size.W - Layout.Size.W` 对
  AlignCenter/End 计算整体 `dx`（选区/下划线/文字同移）；painter 字形坐标
  `lx = LineX(i)+g.X`。
- 回归：`wg/scene/text_align_test.go`（Start/Center/End 盒内 + 多行居中）；
  `wg/widgets/empty_visual_test.go` 两行不同宽逐行居中。

### RED → GREEN

- RED：新 API 测试/旧实现编译失败；像素多行居中首轮失败（暴露 painter
  LineX 未生效）；默认图墨迹宽实测 106（viewBox 左留白 24，非 184 满幅）。
- GREEN：`go test ./wg/widgets -run TestEmpty`、`go test ./wg/scene -run
  TestTextAlign`、`./wg/raster/textdraw`、`./wg/raster/software` 全绿。

## 2026-12-24 · T2–T4 示例 / spec / 像素

- 示例 4 卡（官方 5 demo）：基本用法 / 选择图片（simple）/ 自定义
  （Src 位图 + ImageHeight 60 + 文案 + 立即创建按钮）/ 无描述
  （Description 空串）；config-provider N/A；API 10 行（含全量 N/A 处置）。
- spec 4 段 19 用例：几何（544×130/70/138/100、图区 100/40/60、xDelta 8、
  yDelta 32、描述距图 8、footer 距描述 16）、文本（默认/自定义/按钮/隐藏
  notContains）、颜色（#AEB8C2 0.305、#DCE0E6 0.457、TextDescription 0.092、
  simple 三色 0.584/0.907/0.179、自定义蓝 0.788；阈值已收紧）。
- `go run ./wg/examples/empty --audit` → pages=8 elements=1 failed=0
  droppedInput=0；`--selfcheck` demos=4 apiRows=10 nodes=249 ok=true。
- `go run ./wg/examples/list --audit` → pages=3 failed=0（List 空态改
  `EmptyImageSimple`+Description）。
- 像素：`empty_visual_test.go` 默认图几何/四色、simple 三色+描边、
  暗色默认 0.65 合成与 simple 暗色三色、两行逐行居中。

## 2026-12-24 · T5–T6 文档 / 探针

- 新 `alignment-cards/empty.md`；parity 数据展示节新增 Empty 行并勘误旧第二十五
  轮记录；coverage-audit 已对齐 28→29；README 示例行更新。
- 探针 `empty-antd-parity-100` 注册（gateprobe，covers 11 文件）：实测
  mount 9.6ms / 稳态 P95 0s（静态无脏源）/ 失效重绘 best 6.0ms（all 6–9ms），
  阈值 250/16/30ms 全达标。

## 2026-12-24 · 真窗反馈：示例卡在窗口内未居中

- 现象：示例窗里空状态偏左（不是组件居中失效）。
- 定位：组件自身在父容器内已居中（根 FillWidth + 描述 dx 居中）；示例为
  稳定几何采用固定 560 宽列，而白色演示面此前按内容自然宽左贴在演示卡。
- 修复：`emptySurface` 改为演示面铺满 `doc.StageWidth`、内部水平行
  `MainCenter` 居中 560 示例列（几何 544 宽/相对 xDelta/yAnchor 全部保持）。
- 回归：`empty --audit` pages=8 failed=0；`--selfcheck` ok（nodes=253）。
- 注：官方 SVG viewBox 自身左留白 24 导致墨迹包围盒相对盒子中心右偏
  +7.89px（UMD 实测同值），保留为官方对齐行为。
