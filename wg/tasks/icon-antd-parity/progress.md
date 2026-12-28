# Icon antd 6.7.5 对齐 · 进度记录

## 2026-12-26 · T0 规格冻结与任务建档
### 基线

- `go test ./wg/widgets -run TestIcon -count=1` → PASS（TestIconPaintersNonEmpty / TestIconNamesSorted）。
- `go run ./wg/examples/icon --audit` → `pages=1 elements=0 failed=0 droppedInput=0`（旧 1 用例）。
- `go run ./wg/examples/icon --selfcheck` → `demos=2 apiRows=5 nodes=355 degraded=0 ok=true`。
- 实际 `iconPainters` 99 名（旧文档/注释写 84，已过期）。

### 官方实测基线（antd 6.7.5 / @ant-design/icons 6.3.4 / icons-svg 4.6.0 / colors 8.0.1）

- 缓存 `.cache/antd-icon/`：`ant-design-icons-6.3.4.tgz`、`antd-6.7.5.tgz`、
  `ant-design-icons-svg-4.6.0.tgz`、`ant-design-colors-8.0.1.tgz`、`ant-design-fast-color-3.0.1.tgz`。
- 官方文档 `components/icon-cn.md`（webfetch 2026-12-26）：5 demo（basic/two-tone/custom/
  iconfont/scripturl）+ API 表（通用 5 / 自定义 4 / SVG props 5 / 全局 2 / iconfont 2+组件 2）。
- 渲染语义：`anticon` span role=img aria-label=name；svg 1em×1em fill=currentColor
  aria-hidden focusable=false；`rotate` 在 svg `transform:rotate(Ndeg)`；
  `spin` 动画 `loadingCircle 1s infinite linear`；`anticon-spin` 条件 `spin || name==='loading'`。
- 双色：per-icon `twoToneColor: string|[string,string]`；次色缺省 = `generate(primary)[0]`；
  全局默认 `#1677ff`/次色 `#e6f4ff`；实测 `#eb2f96→#fff0f6`、`#52c41a→#f6ffed`、
  `#333→#737373`；`getTwoToneColor` 未显式次色返回 string、显式次色返回 [p,s]。
- 自定义 Icon：`Icon component` → span `anticon`（component+spin 时 span 加 anticon-spin），
  svg props `{width:1em,height:1em,fill:currentColor,aria-hidden:true,focusable:false,color,
  className,style(rotate),viewBox}`；自定义组件收 `className/fill/height/style/width`。
- iconfont：`createFromIconfontCN({scriptUrl,extraCommonProps})`；`<IconFont type>` 渲染
  svg `<use xlinkHref="#type">`；children 优先；`scriptUrl` 数组后者覆盖重名前缀。
- 资产统计：官方 498 基名 / 848 定义（447 outlined + 251 filled + 150 twotone）；现有 99 名映射
  190 个定义（~97KB path d），仅 svg/path、viewBox 两档、少数 evenodd、双色仅 p/s 两角色、无固定色。

### 决策

- 见 `plan.md` D1–D10；**D1 资产策略（官方 SVG 烘焙 vs 保留自绘近似）为架构取舍停点，待拍板**。

### 下一步
- 等 D1 拍板 → T1 实现（RED→GREEN）+ T2 示例 + T3 spec + T4 像素 + T6 探针 + T5 文档 → 全量门禁 → 停真窗复验。

## 2026-12-27 · D1 拍板 + T1–T6 实现、示例、测试、探针、文档

### D1（用户拍板）
- 选择 **官方 SVG 路径烘焙**：现有 99 个 wg 图标名 → 官方 `@ant-design/icons-svg@4.6.0`
  路径（99 基名 / 191 定义：Outlined 99 + Filled 46 + TwoTone 46；290 路径 ~97KB d；
  viewBox 两档、少数 evenodd、双色仅 primary/secondary 角色、无固定色）。
  历史名映射：`clock→clock-circle`、`warning-circle→exclamation-circle`、
  `image→picture`、`tag-o→tag`、`info-body→info`；`alert-fill`/`close-square-fill`
  = `alert`/`close-square` + Filled 旧别名。旧“自绘近似”第一轮纪律写入新卡并给旧卡注记。

### T1 实现（wg/widgets）
- `icon_assets.go`（生成文件，126KB）：191 定义 raw 路径表 + 99 wg 名称表；生成脚本
  缓存在 `.cache/antd-icon/gen_icon_assets.js`（不随仓库提交）。
- `icon_svg.go`：SVG path 解析（M/L/H/V/C/S/Q/T/A/Z；紧凑 arc flag 支持；A/Q→Cubic；
  init 一次性解析）；`icon.go` 重写：
  - `IconTheme`（Outlined/Filled/TwoTone）+ `Icon{Name,Theme,Size,Color,Rotate,Spin,
    TwoToneColor,Custom,HitLabel}`；
  - 1em 语义（`Size<=0`→主题 Font.SizeBase 14）、`Color` 零值→主题 Text；
  - rotate deg 顺时针绕盒中心 + spin 1s linear + `Name=loading` 自动旋转；
  - `TwoToneColor []geom.Color` + `Set/GetTwoToneColor`（次色 generate：实测
    `#1677ff→#e6f4ff`、`#eb2f96→#fff0f6`、`#52c41a→#f6ffed`、`#333→#737373`；
    Get 未显式次色单色/显式双色）；线程安全；
  - `IconShape`/`IconPath`（Custom component 等价，固定色/currentColor/evenodd）；
  - `Iconfont{Type,Sources,Shape,...}`（Sources 后者覆盖；Shape 优先；宿主 Symbols）；
  - `iconGlyphNode` 统一 Drawer/Dropdown 旧 `iconPainters` 内联引用（旧 map/brush 删除）；
  - 未知图标/主题/符号橙块占位。
- `icon_test.go`（8 组单测：含全资产 TightBounds 护栏）+ `icon_visual_test.go`（7 组像素：三主题/双色/rotate/
  spin 帧差+冻结/自定义多色/iconfont 覆盖/明暗 currentColor）。

### T2–T3 示例与 spec
- `wg/examples/icon/main.go` 6 卡（官方 5 demo：基本用法/多色图标/自定义图标/
  使用 iconfont.cn/使用 iconfont.cn 的多个资源 + 内置图标总览 99）；API 17 行全量
  （含 N/A 行）；HeartSvg/PandaSvg 官方路径、宿主 iconfont Symbols 与两源覆盖数据。
- `spec.json` 22 用例：基本 6（14²/Text/rotate 14²/sync+loading animate/行序）、
  双色 4（三 demo 6 色占比）、自定义 3（hotpink 24²/Panda 32² 多色固定 fill/Home×2）、
  iconfont 3（#1877F2）、scripturl 4（shoppingcart 满盒覆盖 0.694）、总览 2（×99/非橙块）。
- 实测：`--selfcheck` demos=6 apiRows=17 nodes=548 degraded=0 ok=true；
  `--audit` `pages=9 elements=0 failed=0`（report ratio 见对齐卡）。
- 相关跨组件审计（button/alert/result/steps/timeline/upload/drawer/dropdown/
  checkbox/radio/switch/modal/notification/message/select/floatbutton）全 failed=0。

### T4 像素
- 见上 `icon_visual_test.go`：三主题 main/secondary + 橙块、two-tone 三 demo 色+全局
  pair、rotate 90° 中心、spin 250ms 帧差 + WG_FREEZE_SPIN 逐像素冻结、Custom 多色、
  iconfont 覆盖/Shape 优先/缺失橙块、明暗 currentColor — 全绿。

### 全量门禁首轮失败 → 根修（SVG 弧 sign）
- 首轮全量门禁（tree 8e35e1a8）audits=109/110，唯一 FAIL `audit:avatar`：
  自定义绿底图标（#87D068）colorRatio 0.000。排查：`svgArcToCubics` 初版把
  `sign` 条件写反（应 `largeArc == sweep` 时 -1），sweep 弧反向导致部分官方路径
  解析成巨块（UserOutlined 铺满头像）。
- 修复 `icon_svg.go` sign；新增 `TestIconAssetBoundsWithinViewBox`（全资产
  `TightBounds` 相对 viewBox ±48 护栏；官方少数路径自身略越界如 Key minX≈43/
  Setting y 61.5..962.15，留容差只拦解析爆炸）；更新紧凑 arc 期望。
- 复核：`go test ./wg/widgets -count=1` PASS；icon/avatar 审计 failed=0；
  定向 icon 消费窗（alert/result/steps/upload/timeline/modal/notification/message/
  drawer/dropdown/checkbox/radio/switch/select/button/floatbutton）全 failed=0。
- 修正后实测（写回对齐卡/round）：
  - icon --audit：SettingFilled 0.383、Smile 0.334/0.434、Heart 0.254/0.367、
    Check 0.323/0.434、animate 峰值 sync 22.8 / loading 23.2；
  - probe：mount=5.3ms、稳态 P95=0、失效 best=3.1ms（4.2/3.1/4.0）、spin P95=4.5ms、
    spin mount=3.0ms（maxDamage=95,264）。

### T6 §6A 探针
- `wg/internal/gate/probes/icon_test.go`（gateprobe，`TestProbeIconParity100`）：
  100 混合静态（三主题/自定义/iconfont/rotate）mount≈5.3ms（≤250）、稳态 P95=0（≤16）、
  失效 best≈3.1ms（all 4.2/3.1/4.0，≤30）；100 自动旋转 loading 动画帧 P95≈4.5ms（≤16）、
  mount≈3.0ms；伤害区最大 95,264（DPI backing+AA 外溢，4× 逻辑上限内）。
- 注册 `icon-antd-parity-100`（covers 10 文件）至 `wg/gate.probes.json` + `probe.json`。

### T5 文档
- 新 `alignment-cards/icon.md`（API 全量/次色表/资产映射/demo 映射/差异/证据）；
  `icon-extended.md` 历史注记；antd-parity Icon 主行与 demo 对照行重写、旧扩展段注记；
  coverage-audit 已对齐 30→31、Icon 条目/部分交付/优先级更新 + 第二百三十六轮；
  examples/README icon 行更新。

### 全量门禁（复跑）与收口
- 首轮全量门禁（tree=8e35e1a8）audits=109/110 仅 `audit:avatar` FAIL（SVG 弧 sign 反，
  绿底 0.000）→ 根修见上；`task verify` 重跑探针 PASS（tree=42d7fe00）。
- 复跑全量门禁 **PASS tree=`7925ac45487f64b847948c5b4c1dcda3910efbe5`**
  （267 步 0 FAIL/TIMEOUT，浅色 110/110、暗色 15/15，含 icon-antd-parity-100 探针）。
- `task close` → CLOSED；停真窗复验（用户）与提交授权（未 commit/未 push）。

### 下一步
- 等用户真窗复验；获本轮明确授权后按仓库分别提交（只提交本轮功能相关文件）。

## 2026-12-27 · 反馈修订轮（官方全量图标集 + 示例效果对齐，任务 reopen → IMPLEMENTED）

### 用户反馈
- “icon 图标怎么和 antd 官方做的不一样呢？antd 官方示例有很多啊。”
- “antd 官方 icon 组件的图标列表里显示有 498 个，有线框风格，实底风格，双色风格。我们怎么只做了几内置的？”
- “示例演示效果和 antd 官方的也不一致。”

### 修订
- **全量资产**：重新生成 `icon_assets.go` 烘焙 `@ant-design/icons-svg@4.6.0`
  全部 **498 基名 / 848 定义**（Outlined 447 / Filled 251 / TwoTone 150；
  1200 path / ~566KB d / 生成物 ~684KB）；特殊属性：`DotNetOutlined`
  `<g fill-opacity=.88>`（path opacity 折 alpha）、`XFilled` path 级 evenodd、
  `Login/Rest` 空 defs/style 忽略、52 svg 根 evenodd；旧 99 名及 7 个别名
  （clock/warning-circle/image/tag-o/info-body/alert-fill/close-square-fill）
  保留解析。
- **API**：`IconNames()` → 498 官方基名；新增 `IconCatalog() []IconRef`
  → 848 个 `(Name,Theme)`（按 Outlined→Filled→TwoTone、同名排序）；
  渲染 per-path evenodd/opacity（Icon 与 iconGlyphNode）。
- **示例效果对齐官方**：
  - basic/two-tone/custom/iconfont/scripturl 全部改 Space gap=8、默认 1em=14
    （仅 PandaSvg 32px；HeartSvg 回到默认 14）；多色/iconfont/scripturl 不再放大。
  - iconfont/scripturl 符号不再用占位块：生成 `wg/examples/icon/symbols.go`
    （官方 LogoutOutlined / FacebookFilled / TwitterOutlined / JavaScriptOutlined /
    JavaOutlined / ShoppingOutlined / ShoppingCartOutlined / PythonOutlined 形状，
    evenodd 保留）；第二资源覆盖 ShoppingOutlined→ShoppingCartOutlined。
  - 原「内置图标总览」改名「图标列表」：三风格分组（Outlined 447/Filled 251/
    TwoTone 150），每项 24px 图标 + 官方组件名（`AccountBookOutlined` 等，10px
    灰字单行省略，120px 单元 7 列）；`IconNames`/`IconCatalog` 写进 What/API。
  - API 18 行（增 IconNames/IconCatalog；图标全集行改“已覆盖”）。
- **spec**：section 名→图标列表；24 用例（新增 447/251/150 三风格计数）；
  Heart 几何 24→14；iconfont/scripturl 新官方图形色占比（tuichu .388/
  facebook .515/twitter .474/js .500/java .260/shoppingcart .429/python .510）；
  `--audit` pages=30 findings=61 failed=0；`--selfcheck` demos=6 apiRows=18
  nodes=4608 degraded=0 nonBg=49682 ok=true。
- **单测**：`TestIconAssetCoverage` 改 498/848/447·251·150 + Catalog 排序/唯一/
  可解析 + legacyIconNames 99 全可解析 + DotNet opacity≈.88 + XFilled evenodd；
  全资产 TightBounds 护栏通过；`go test ./wg/widgets` PASS；probe
  mount≈5.5ms/稳态0/失效≈3.8ms/spin P95≈5.0ms PASS。
- **定向审计**：icon pages=30 failed=0；avatar/alert/button/dropdown/drawer
  failed=0。
- **探针 covers**：增 `wg/examples/icon/symbols.go`（covers 11 文件）。

### 全量门禁（反馈修订轮）与收口
- `task verify` PASS（tree=01fdd230）→ 全量门禁 **PASS tree=`206cf66d171f18a5d9f4c8018e9effa39e90f637`**
  （267 步 0 FAIL/TIMEOUT，浅色 110/110、暗色 15/15，探针全 PASS）→
  `task close` → **CLOSED**。
- 未 commit / 未 push；停真窗复验与提交授权。

### 下一步
- 等用户真窗复验（官方 5 demo 效果 + 三风格 848 项图标列表）；获本轮明确授权后按仓库分别提交。

## 2026-12-27 · 反馈修订轮 2（示例页对齐官方 IconSearch，任务 reopen → IMPLEMENTED）

### 用户反馈
- “示例演示效果和 antd 官方的也不一致。”
- “你知道 antd 官方组件 icon 页面排版，功能效果是什么样的吗？”

### 官方基线（icon-cn SSR HTML + CSS chunk）
- Segmented：全部（AppstoreOutlined）/ 线框风格 / 实底风格 / 双色风格；后三项为
  docs 内联 1024 viewBox 自定义 SVG（非 icons-svg 成员）。
- 搜索框：`placeholder="在此搜索 498 个图标，点击图标可复制代码"`、large/filled、
  allowClear（close-circle）。
- 官方 6 分类顺序与计数：方向性图标 91 / 提示建议性图标 54 / 编辑类图标 45 /
  数据类图标 21 / 品牌和标识 151 / 网站通用图标 480（SSR 842 项）；官方
  icons-svg 存在但 docs 列表缺 CopyrightCircle*/DollarCircle* 6 项，补入网站
  通用图标 → 486，总 848 定义。
- 网格/项 CSS：6 列 `repeat(6,minmax(0,1fr))` gap 16、项 100 高/色 #555、
  图标 36px margin 12px 0、hover 主色 #1677ff 底+白字+图标 scale1.3（TwoTone
  底 #8ecafe）、点击复制后 Copied! 覆层 2s。

### 实现
- 新 `wg/examples/icon/catalog.go`：从官方 SSR 列表抽取 6 分类 842 项（非字母序
  官方顺序）+ 补 6 缺项 = 848 refs（`iconListGroup{Title,Refs}`）。
- 新 `wg/examples/icon/gallery.go`：`iconList`/`iconListTile`：
  - Segmented 过滤（全部/线框/实底/双色，OptionIcons 用官方内联风格 SVG +
    AppstoreOutlined）；
  - 搜索 Input（large/filled/allowClear+search 后缀，按基名/组件名子串实时过滤，
    空结果提示“未找到匹配的图标”）；
  - 官方 6 分类标题（`gallery-category`，空分类自动隐藏）+ 6 列 Wrap
    136×100 项/36px 图标/Consolas 12px 组件名；
  - hover：Controller 0.3s cubic-bezier(.42,0,.58,1) 插值底色/前景/图标
    scale1.3，TwoTone #8ecafe；节点跨重建稳定 Key 防 hover 差分误判重置；
  - 点击：写宿主剪贴板 `<ComponentName />` + 覆层 Copied!，帧时钟 Ticker
    2s 复位（headless 审计可用，不依赖 PostUI 队列）。
- 基座：`widgets.Segmented` 增 `OptionIcons []ui.Widget`（antd options icon
  ReactNode 等价，优先于 Icons 同名项；清理空 Icons 残留）+ `TestSegmentedOptionIcons`
  （渲染/切换/图标占位宽度）。
- 示例 Note 修正分类计数：方向性 91 / 提示建议 54 / 编辑 45 / 数据 21 / 品牌 151 /
  网站通用 486 = 848（官方 SSR 842 + 补 6）。
- spec：图标列表 19 用例（三风格计数 3、项/图标几何、6 分类标题/顺序、过滤 4、
  搜索 3、hover 4、点击复制/Copied! 2s 复位 2），总 39 用例。
- 实测：`--audit` pages=30 findings=105 failed=0（hover outlined #1677ff 0.962、
  TwoTone #8ecafe 0.845；过滤 447/251/150；smile 3 项 / HeartFilled 1 项；
  Copied! 2s 复位 PASS）；`--selfcheck` demos=6 apiRows=18 nodes=4641
  degraded=0 nonBg=49682 ok=true；`go test ./wg/widgets -run 'TestIcon|TestSegmented'`
  PASS；probe `TestProbeIconParity100` mount≈5.3ms/稳态 0/失效≈2.7ms +
  spin P95≈5.0ms/mount≈2.6ms。
- 探针 covers 15 文件（增 display.go/display_test.go/catalog.go/gallery.go）。
- 文档同步：alignment-cards/icon.md、antd-parity.md、coverage-audit.md（第 237 轮）、
  examples/README.md、tasks/{progress,issues,coverage-matrix,plan}.md。

### 下一步
- `task reopen` → 文档/git add → `task verify` → 全量门禁 → `task close`；
  停真窗复验与提交授权。

## 2026-12-27 · 反馈修订轮 3（真窗反馈 5 项，任务 VERIFIED 后继续修正）

### 用户真窗反馈（逐条）
1. 图标类型 Segmented 标签上的图标与文字重叠。
2. 图标列表组件名有的只显示一个字母、有的没左右居中、文字离图标太近。
3. 点击图标后 Copied! 没左右/上下居中。
4. Icon 示例所有卡不随窗口大小调整布局；浅色主题背景与官方不一致。
5. examples 示例层只是使用 Icon，不是实现 Icon 的（不把示例交互塞进 Icon 语义；
   通用控件问题在 widgets 根修）。

### 官方 CSS 实测（缓存 `.cache/antd-icon/`）
- style-acss：`li{display:inline-flex;flex-direction:column;justify-content:center;
  align-items:center;width:100%;height:100px;overflow:hidden;color:#555;
  transition:all 300ms ease-in-out}`；`.anticon{margin:8px 0;font-size:36px;
  transition:transform 300ms ease-in-out}`；名称 span `display:block;
  font-family:'Lucida Console',Consolas,...monospace;white-space:nowrap;
  text-align:center;transform:scale(.8)`；`::after{content:'Copied!';position:absolute;
  inset:0;width:100%;height:100%;line-height:100px;text-align:center;
  background:primary;color:white;opacity...}`；`ul{display:grid;gap:16px;
  grid-template-columns:repeat(6,minmax(0,1fr));margin:16px 0}`。
- 官网浅色 body 背景 #FFFFFF；`.code-box .code-box-demo` 背景 #FFFFFF；
  `.code-box` 白底描边；官方 Segmented label inline（图标 + margin-inline-start
  margin-sm/2=6 + 文字）。

### 实现
- **Segmented 根修**（`wg/widgets/display.go` `segmentItem`）：去掉 label 固定
  margin-left，内容按"图标 14 + gap 6 + 文本自然宽盒"整体计算并左右对称居中；
  文本节点 MaxWidth/LayoutW=自然宽（防 Box 有界约束拉成整项宽）；block 模式按
  段宽重算居中；`TestSegmentedOptionIcons` 增不重叠（gap 6）/左右对称断言。
- **图标列表**（`wg/examples/icon/gallery.go`）：
  - 项宽随 `doc.StageWidth(ctx)` 自适应 6 列等分（不再固定 900/136），窗口 resize
    重建后 tile 标脏重排；项高 100，图标 36px 上下 margin 8px；
  - 组件名 12px Consolas `AlignCenter`、MaxWidth/LayoutW=tileW-8、单行省略；
    名称盒中心=项中心，完整显示 848 名（StepBackwardOutlined 等，非单字母）；
  - Copied! 覆层：全项主色底 + 全宽 AlignCenter 14px 文本垂直居中（2s Ticker 复位）；
  - hover 主色底白字图标 scale1.3（TwoTone #8ecafe，0.3s ease-in-out）保持。
- **doc 卡片/画布**（`wg/examples/doc/page.go`）：demoCard `card` 改 CrossStretch、
  舞台内 row `SetFillWidth(true)`、舞台底色改 Surface（浅色 #FFF 对齐官网
  code-box-demo）；文档页根 Box 画布浅色 #FFFFFF（pageCanvas）、暗色保持 #000；
  所有卡随窗口拉伸重排。
- **spec**：图标列表 20 例（增"组件名完整且 848 项齐全"、Copied `centeredIn`、
  几何改为项高 100/宽≥110/图标 36/名称盒≥100）；总 40 例。
- **回归测试**：新 `wg/examples/icon/gallery_test.go`：
  `TestGalleryFollowsViewportResizeAndLayout`（1100→1500→760 项宽变化；项高 100；
  图标/名称中心对齐项中心；名称盒=tileW-8；图标↔名称 gap 8）、
  `TestGalleryLightCanvasMatchesAntdWhite`（浅色画布像素 #FFFFFFFF）。
- 实测：`--audit` pages=30 findings=110 failed=0（hover #1677ff 0.925、TwoTone
  #8ecafe 0.846；项宽 143/高 100/图标 36/名称宽 135/848 名称；Copied 垂直中心差
  0.0；过滤/搜索/2s 复位全 PASS）；`--selfcheck` demos=6 apiRows=18 nodes=4641
  degraded=0 nonBg=6324 ok=true；定向审计 segmented/flex/form/app/button/collapse/
  tag/typography/descriptions/empty 全 failed=0；截图核实浅色页面 (5,5)=#FFFFFF、
  网格名称完整居中。
- probe covers 17 文件（增 gallery_test.go、examples/doc/page.go）。

### 下一步
- 文档/git add → `task verify`（当前任务 VERIFIED 需重验新 tree）→ 全量门禁 →
  `task close` → 停真窗复验/提交授权。

## 2026-12-27 · 反馈修订轮 4（真窗反馈 5 项 + 通用窗口问题）

### 用户真窗反馈
1. 图标列表的图标类型标签+搜索框应滚动吸顶（悬浮固定视口顶部）。
2. 图标列表默认应在页面上，基础图标（基本用法等）在下面（顺序反了）。
3. 图标列表搜索框默认超出父容器宽度。
4. 基础用法两个旋转图标可见时 CPU 占用 20%+。
5. 可视区无动态图标时 CPU 2% 应为 0%。
通用：示例窗口超出显示器/调整大小后拖回可视区，超出显示器区域部分变黑。

### 根因与实现
- **顺序**：`main.go` Demos 把「图标列表」移到首屏第 1 卡，5 个官方 demo 随后；
  spec structure.sections 顺序同步；`audit.ensureVisible` 长页按目标距离折算
  滚轮档位（原固定 3 档×40 拍滚不到 848 项列表下方卡片）。
- **sticky 工具栏**：`ui.FixedItem` 增 `Bound *scene.Node`（CSS sticky 包含块），
  `widgets.Affix` 增 `Bound` 透传，`Scroll.settleFixed` 顶部固定 y 钳到
  `Bound.Max.Y - Content.H`；`gallery.go` 工具栏 `Affix{Child, OffsetTop:0,
  Bound:列表col}`，白底 + 8px 底内距，滚出列表随容器离开视口。
- **搜索框溢出**：原 `segNode.IntrinsicSize().W` 为 0 回落 260 导致 searchW 过大；
  新 `measureNodeWidth` 剥 Slot 后 `Layout(Unbounded)` 实测 Segmented 自然宽，
  `searchW = 容器宽 - segW - 16`；`gallery_test` 断言 search 不超出 bar、不覆盖
  Segmented track。
- **CPU（主因=WM_PAINT 自激忙循环）**：`host.Router` WM_PAINT 原先 `RequestFrame`，
  而 interactive `renderFrame` 每帧 Present 同步 Invalidate+Update 触发 WM_PAINT
  → RequestFrame → 立即再渲染（动画时单核 ~106%）；现 WM_PAINT 只消费 Presenter
  staged 帧不再申请帧。辅：`render.Recorder.Restart` 新表容量改按实际指令数
  （原 cap 继承导致单帧 600KB+ 垃圾、GC 30%）；`nodeTicker` 用 `AfterLayout`
  可见性门控（仅 `VisibleInTree && ClipRectInRoot 非空` 才注册 Ticker，滚出
  注销 → 空闲 0 帧泵）。真窗实测：空闲 0.000s/3s；双旋转可见 4.25→0.64s/4s
  （≈106%→16% 单核）。
- **通用黑块**：win32 `Presenter.Submit` 与 lcl `Presenter.Submit` 在 staged
  尺寸变化重建缓冲时强制 `damage=Rect{}` 整帧拷贝（原部分 damage 让新缓冲其余
  区域留零黑）；win32 `Binder.handle` 收到 `WM_MOVE` 时 `InvalidateRect(hwnd,
  0,0)` 重放完整 staged 帧恢复移入可视区域的显示器外部分；新增
  `TestPresenterNewStagedCopiesFullFrame`。
- **回归测试**：`gallery_test.go` 增 `TestGalleryToolbarSearchFitsAndSticky`
  （搜索贴合+sticky 贴顶+滚出释放）与 `TestSpinTickerOnlyWhenVisible`
  （首屏无帧泵→滚入启动→滚出停止）；`TestGalleryFollowsViewportResizeAndLayout`
  增 6 列断言（并修 `itemWidth` 整数 DIP 防 5 列）；`TestSegmentedOptionIcons`
  锁不重叠/对称；`TestPresenterNewStagedCopiesFullFrame`。
- 实测：icon `--audit` pages=30 findings=110 failed=0；`--selfcheck` demos=6
  apiRows=18 nodes=4644 degraded=0 nonBg=8917 ok=true；定向审计 animation/spin/
  skeleton/progress/affix/scroll/anchor/segmented/flex/form/app/button 全 failed=0；
  `go test ./wg/{host,render,platform/win32,widgets}` PASS。
- probe covers 28 文件（增全部引擎/平台/审计改动路径）。

### 下一步
- 文档/git add → `task verify` → 全量门禁 → `task close` → 停真窗复验/提交授权。

## 2026-12-27 · 反馈修订轮 5（吸顶工具栏穿透/残影）

### 用户反馈
- 图标列表，图标类型标签，在滚动窗口时或切换类型标签时，后面的图标文本，或图标类型文本会显示到标签前面。

### 处理
- `gallery.go` 工具栏 `bar` 改 `HitOpaque`（白底遮住滚动内容时同时阻断指针
  穿透到后方被遮住的图标项，避免 hover/copy 触发后方重绘穿透标签）。
- 新增 `TestGalleryStickyToolbarOpaque`：滚动吸顶后与切到实底风格/恢复全部后，
  吸顶工具栏区域与流内工具栏逐像素一致（含底部 8px 留白带无 #555 等后方文本），
  锁定无穿透/残影；`Resize(1100,1000)` 保证流内工具栏在视口内采样。
- icon `--audit` 复跑 pages=30 failed=0；`gallery_test` 全过。

### 下一步
- 文档/git add → `task verify` → 全量门禁 → `task close` → 停真窗复验/提交授权。

## 2026-12-27 · 反馈修订轮 6（吸顶工具栏文字穿透根因·通用渲染修复）

### 用户反馈
- 图标列表，图标类型标签，滚动/切换类型标签时，后方分类名/图标名文字显示到标签前面重叠；应显示在后面时被压住一半仍异常；用户定性为通用性问题，要求先搞清组件框架渲染再修。

### 根因
- `wg/composite/draw.go` `drawPicture` 先 `drawCommands` 画全部形状，再用 `paintText` 统一二遍回放文字；`wg/raster/textdraw/painter.go` 只遍历 OpDrawText、仅与 damage clip 求交，忽略指令流中的 OpClipRect 与后续填充顺序。滚动内容与吸顶固定层被展平进同一 picture 时，记录在白底填充之前的文字被二遍重绘到工具栏白底之上 → 穿透重叠。
- `HitOpaque` 只阻断指针穿透，无法阻止文字二遍覆盖，轮 5 未达根因。

### 修复（引擎通用）
- `wg/raster/rasterizer.go` 新增可选 `OrderedTextBackend`（`DrawOrdered`/`DrawScaledOrdered`）：后端遇到 OpDrawText 按指令流位置回调未缩放 DIP 指令 + 当前设备裁剪矩形。
- `wg/raster/software/backend.go` 实现有序回放；`Draw`/`DrawScaled` 保持兼容（textFn=nil）。
- `wg/raster/textdraw/painter.go` 抽出 `paintCmd` 并新增 `PaintCommand`（单指令按 scale/dx/dy/clip 绘制）。
- `wg/composite/compositor.go` 新增 `OrderedTextPainter`；`draw.go` 新增 `orderedTextReady`/`drawOrdered`，`drawPicture` 与扁平 `Draw` 优先有序回放，缺可选能力回退旧二遍；统计口径保持（回调累计 textLines/textTime，rasterTime 扣文字耗时）。
- `wg/platform/lcl/present.go` 新尺寸 staged 整帧拷贝分离 `copyDamage` 与记账 `damage`，修 `TestPresenterFrameAccounting`。
- 回归：`wg/composite/ordered_text_test.go` 3 例（文字后填充覆盖/先填充后文字/缩放有序）；`TestGalleryStickyToolbarOpaque` 增 37px×24 步全偏移扫描（滚动与切换风格各一轮）逐位比对吸顶与流内工具栏。

### 实测
- `go build ./wg/...`、`go vet ./wg/...`、`go run ./wg/internal/checkdeps` PASS。
- `go test ./wg/raster/... ./wg/composite/... ./wg/platform/lcl/... ./wg/examples/icon` PASS；`TestEveryFeatureWindowSelfCheck` 全功能窗 PASS（782.6s，`-timeout 20m`）。
- icon `--audit` pages=30 findings=110 failed=0；`--selfcheck` demos=6 apiRows=18 nodes=4644 degraded=0 nonBg=8917 ok=true。
- 37px 步长滚动扫描原多步坏帧 → 0；临时 zz 调试测试与 `container.DebugLayerTree` 已删除。
- 全量门禁轮 6（tree=2a11f60b）audits=109/110，唯一 FAIL `audit:datepicker`「打开后直接点另一个日期框切换」：根因通用浮层定位 `overlay.Resolve` 在 `fits` 命中后仍无条件 `shift`，把锚点滚出视口上方的 popup 夹回 y=0 粘在视口顶，拦截了对第二个日期框的点击 → 改为 fits 后仅 `shiftCross` 夹副轴（主轴跟随锚点离屏），两侧都放不下才 `shift`；新增 `TestResolveKeepsOffscreenAnchorAttached`；`datepicker --audit` failed=0，`go test ./wg/overlay` PASS。
- probe covers 增 composite/raster/overlay 引擎路径（共 36 文件）。
- 全量门禁（含 overlay 修复后）**PASS tree=`bcb7439f15f09271f7f26c6f64c32dcc903ba9b3`**（report `.shots/gates/report-bcb7439f15f09271f7f26c6f64c32dcc903ba9b3.json`，exit=0，audits 110/110、dark 15/15，probes 全 PASS）。用户真窗复验通过。

### 下一步
- `task close` → `git add wg/tasks` → 停提交授权（未授权不 commit/push）。
