# wg 示例索引

`wg/examples` 下每个目录都是一扇**可独立运行的功能窗**，共 108 扇：覆盖 antd 组件复刻与引擎能力演示。组件窗带说明 / 演示 / API 三段式文档页，交互元素带定位锚，`spec.json` 是 `--audit` 的声明式验收用例。

常用命令：

```bash
go run ./wg/examples/<id>          # 真窗运行
go run ./wg/examples/<id> --audit  # 真窗审计（报告在 .shots/audit/<id>/）

# DIP→物理设备缩放模拟（等价系统 DPI 的渲染路径；缺省 0 = 跟随系统 DPI）：
go run ./wg/examples/<id> --zoom=1.25           # 125% 物理 backing
go run ./wg/examples/<id> --audit --zoom=1.5    # 缩放下跑同一批 spec 用例
```

`--zoom` 映射到 `wg.Options.Scale`（DIP 布局 + 物理像素 backing + 绘制期
统一 ×S，见 docs/wg-engine 03-ENGINE §9）；审计的像素采样坐标自动 ×S，
点击/滚动注入仍是 DIP。门禁默认不传该参数（110 窗口径不变）。

app 型示例窗（[app](./app) / [app-container](./app-container)）顶部常驻
**DPI 缩放 + 主题工具条**：100/125/150/175/200 按钮 + 100–200% 连续滑块 +
当前百分比（运行时 `wg.Container.SetZoom`，浏览器 zoom 语义：物理窗口不动、
布局/文字/命中/浮层自动跟随重排重绘），右侧 浅色/深色 Segmented 一键换肤
（与文档页同款 `theme.FromSeed` 语义，浮层/窗口底跟随）。任意窗口也可直接
用 `Container.SetZoom(scale)` / `Container.SetTheme(t)`。

`doc/`（文档页框架）、`internal/`（审计与启动器）、`gates/`（全窗枚举门禁）是基础设施，不是功能窗。

| 示例 | 组件 / 能力 | 用途 |
|---|---|---|
| [affix](./affix) | Affix 固钉 | 滚动越过阈值后把元素钉在视口（真实固定层+等高占位；页面滚动或内层容器作 target） |
| [alert](./alert) | Alert 提醒 | 四类型语义底/边框、message/description、showIcon/自定义图标、banner 顶部公告、action 操作项、closable 平滑卸载（320ms 折叠 + onClose/afterClose） |
| [anchor](./anchor) | Anchor 锚点 | 页面/容器锚点导航：滚动高亮、点击 450ms 真实滚动、Affix 默认固钉、嵌套与水平墨条 |
| [animation](./animation) | 动画与隐式插值 | Controller、Tween 与隐式过渡的缓动演示 |
| [app](./app) | 应用工作台（最大化） | 真实后台界面，压测全屏复杂布局的滚动与交互手感 |
| [app-container](./app-container) | App 应用容器 | 应用级容器骨架与外部消息注入 |
| [auto-complete](./auto-complete) | AutoComplete 自动完成 | 输入关键字时弹出联想建议面板 |
| [avatar](./avatar) | Avatar 头像 | 官方 5 demo：基本（圆/方×5 档）/类型（完整文本+缩放）/自动调整字符大小/带徽标/Avatar.Group（重叠+组边框+max 尾项浮层） |
| [badge](./badge) | Badge 徽标 | 计数/文本/圆点角标与 status 语义点 |
| [breadcrumb](./breadcrumb) | Breadcrumb 面包屑 | 层级路径导航、自定义分隔符、前置图标与下拉菜单（hover/点击、末项菜单） |
| [button](./button) | Button 按钮 | 类型、图标、形状、尺寸、加载（delay/自定义图标）、禁用、ghost、block、danger 全交互态、两字中文自动空格 |
| [calendar](./calendar) | Calendar 日历 | 官方 basic/notice/select/lunar（+validRange）：年/月 Select+月·年模式组、42 格含相邻月、三回调分流、DateCellRender+MonthCellRender、农历（节气/节假日/日名/月名/干支生肖） |
| [canvas-primitives](./canvas-primitives) | 画布图元 | 矩形、圆角、椭圆、线、弧与路径七种图元 |
| [canvas-transform](./canvas-transform) | 变换与裁剪 | Save/Translate/Rotate/Scale 与局部裁剪 |
| [card](./card) | Card 卡片 | 官方分段：头 56/正文 24/actions 47、cover 出血、outlined/borderless |
| [carousel](./carousel) | Carousel 走马灯 | 多页轮播、箭头与淡入切换 |
| [cascader](./cascader) | Cascader 级联选择 | 多级列联动的路径选择面板 |
| [chart-bar](./chart-bar) | BarChart 柱状图 | 分组柱状对比 |
| [chart-gauge](./chart-gauge) | Gauge 仪表盘 | 百分比仪表盘 |
| [chart-line](./chart-line) | LineChart 折线图 | 面积填充与数据点折线 |
| [chart-pie](./chart-pie) | PieChart 饼图 / 环图 | 环形图展示分段占比 |
| [chart-scatter](./chart-scatter) | Scatter 散点图 | 按 X/Y 定位、Size 控制点大小 |
| [chart-wave](./chart-wave) | Waveform 波形图 | 多正弦叠加的采样波形 |
| [checkbox](./checkbox) | Checkbox 复选框 | 基本、半选、禁用与复选框组 |
| [clip-path](./clip-path) | 路径裁剪 | 矩形、圆角与三角裁剪区域 |
| [collapse](./collapse) | Collapse 折叠面板 | 官方 demo 全集（尺寸/手风琴/嵌套/简洁/自定义/幽灵/触发区域） |
| [colorpicker](./colorpicker) | ColorPicker 颜色选择 | 色板选择与透明度通道 |
| [compat](./compat) | 组件组合 API | 一行组合多种控件的兼容接口 |
| [container](./container) | 容器与生命周期 | Media 查询、清屏色与独立 main 骨架 |
| [damage](./damage) | Damage 脏区 | 相邻脏矩形清除与并集/遮挡 |
| [datepicker](./datepicker) | DatePicker 日期选择 | 日期、范围、禁用日期与时间联动 |
| [descriptions](./descriptions) | Descriptions 描述列表 | 基本/带边框/垂直/垂直带边框/自定义尺寸/整行/复杂文本/间距/扩展 |
| [divider](./divider) | Divider 分隔线 | 水平/带文字/间距档位/plain/竖直/线型变体/组件 token/自定义线色 |
| [drawer](./drawer) | Drawer 抽屉 | 四向/尺寸/header·body·footer/loading/extra/closable/mask/maskClosable/push/组件 Token（官方 16 demo→12 卡） |
| [dropdown](./dropdown) | Dropdown 下拉菜单 | hover/click/右键触发、六向+箭头+箭头指向、分组/子菜单/禁用/危险/extra/可选多选、受控 Open、Dropdown.Button（官方 18 demo→12 卡） |
| [effect-blur-glow](./effect-blur-glow) | 组模糊与发光 | 离屏滤镜的模糊与发光效果 |
| [empty](./empty) | Empty 空状态 | 官方默认/simple 插图（矢量路径+暗色 0.65）、描述三态、footer 按钮、ImageHeight/自定义位图（官方 5 demo→4 卡） |
| [flex](./flex) | Flex 弹性布局 | antd 5.29.3 语义：vertical/wrap/justify/align/flex/gap；官方 5 demo |
| [floatbutton](./floatbutton) | FloatButton 悬浮按钮 | antd 6.7.5 语义：40×40 圆/方固定按钮（1px 描边 hover/active、Wave 波纹、Content/icon/Badge/Tooltip）、FloatButton.Group（circle/square 面板 + click/hover 菜单模式 + 受控/placement 居中 100×100 盒）、FloatButton.BackTop（阈值显隐/450ms 回顶/showProgress 2px 进度环）；官方 6.7.5 可见 demo→12 卡（style-class/draggable/badge-debug/render-panel N/A） |
| [focus](./focus) | 焦点域与 Tab | 焦点域划分与 Tab 键遍历 |
| [form](./form) | Form 表单 | antd 6.7.5 语义：Form/Form.Item/Form.List/Form.ErrorList/Form.Provider/FormRule/FormInstance；布局（horizontal/vertical/inline/响应式列/标签标记）、校验规则与时机/依赖、动态增删行、多表单联动、状态展示与集成页（官方 demo 全量 44 卡 106 用例） |
| [frame-scheduler](./frame-scheduler) | 帧调度 | 请求下一帧与帧耗时分布 |
| [geom-matrix](./geom-matrix) | 几何与矩阵 API | 矩阵映射与矩形相交计算 |
| [gesture](./gesture) | 手势竞技场 | 点击、拖动与滚轮手势的竞争分派 |
| [grid-wrap](./grid-wrap) | Grid 网格 / Wrap 流式 | 栅格布局与流式换行 |
| [hit-path](./hit-path) | 命中路径 | 自定义命中区域与命中判定 |
| [host-dpi](./host-dpi) | DPI 与坐标换算 | DIP 与设备像素对齐 |
| [icon](./icon) | Icon 图标 | antd 6.7.5 全量：498 基名/848 定义（Outlined 447/Filled 251/TwoTone 150）、rotate/spin(1s+loading 自动)、twoToneColor/全局、自定义 IconShape、iconfont 多源；官方 5 demo 效果对齐 + 图标列表对齐官方 IconSearch（列表默认在前、Segmented 三风格过滤/搜索框精确贴合不溢出/官方 6 分类 848 项响应式 6 列网格/工具栏滚动 sticky 吸附视口顶/项高 100·图标 36 上下 margin8·组件名居中完整/hover 主色 scale1.3/点击复制 <ComponentName /> + 居中 Copied! 2s）；旋转动画按可见性启停（不可见 0 帧泵）+ 修 WM_PAINT 自激帧循环；浅色白画布与官方一致 |
| [image](./image) | Image 图片 | antd 6.7.5 语义：真实照片显示（内嵌解码）、cover 遮罩/placement、placeholder 水墨进度/自定义占位、全屏预览（遮罩/关闭/切换/翻转/旋转/缩放/滚轮/双击/拖拽/键盘）、ImageGroup 相册/计数/受控/Token；官方 17 demo→16 卡 |
| [ime](./ime) | IME 组合与选区 | 输入法组合串替换选区 |
| [canvas-editor](./canvas-editor) | 自绘文本输入 | 非 Input 的自绘编辑器：BuildContext.TextInput + textinput.Client 公开契约接入 |
| [textarea](./textarea) | 多行文本编辑 | TextArea：行高统一、只布局视口行与可视前缀（万行/千万字符长行）、跨行选择/导航/滚动 |
| [input](./input) | Input 输入框 | variant、status、前后缀、计数与多行自适应 |
| [input-number](./input-number) | InputNumber 数字输入框 | 步进、精度与键盘调整 |
| [keyboard](./keyboard) | 键盘事件 | 按键事件的 Kind/Code/Mods 回显 |
| [label](./label) | Label 文本 | 五档字号阶梯 |
| [layer-alpha](./layer-alpha) | 图层与半透明混合 | 组透明度叠层的合成 |
| [layout](./layout) | Layout 布局容器 | 经典侧栏 + 顶栏 + 内容区布局 |
| [list](./list) | List 键控列表 | 分页列表、空态与键控复用 |
| [mentions](./mentions) | Mentions 提及 | 输入 @ 弹出候选并插入提及 |
| [menu](./menu) | Menu 导航菜单 | 横向/纵向菜单、子菜单、分组与键盘导航 |
| [message](./message) | Message 全局提示 | 四种类型的轻量提示 |
| [migration](./migration) | 迁移诊断矩阵 | 12 个能力域的迁移对照 |
| [modal](./modal) | Modal 模态框 | 模态、预设系列、自定义 footer 与加载态 |
| [multi-window](./multi-window) | 多窗口 | 一进程多窗，每窗独立帧泵、事件与呈现 |
| [notification](./notification) | Notification 通知 | 角落通知卡片与语义图标 |
| [overlay](./overlay) | 浮层与关闭策略 | Tooltip 与 Select 浮层的关闭规则 |
| [padding-spacer](./padding-spacer) | Padding / Spacer / SizedBox | 内边距、弹性留白与固定尺寸 |
| [pagination](./pagination) | Pagination 分页 | 省略号、简易模式、pageSize 与快速跳页 |
| [popconfirm](./popconfirm) | Popconfirm 确认气泡 | 危险操作前的二次确认浮层 |
| [popover](./popover) | Popover 气泡卡片 | 点击弹出卡片内容 |
| [progress](./progress) | Progress 进度条 | 线形、圆环与仪表盘进度 |
| [qrcode](./qrcode) | QRCode 二维码 | 标准编码与纠错级别对比 |
| [radio](./radio) | Radio 单选 | 单选组与按钮组形态 |
| [raster-backing](./raster-backing) | 像素缓冲与统计 | 手写像素、混合与光栅统计 |
| [rate](./rate) | Rate 评分 | 星级评分与只读模式 |
| [render-displaylist](./render-displaylist) | 显示列表录制回放 | 录制 → 冻结 → 回放的指令流 |
| [render-gradient](./render-gradient) | 渐变与采样 | 线性/径向渐变与采样条 |
| [render-image](./render-image) | 位图与采样质量 | 三档采样质量对照 |
| [render-paint](./render-paint) | 画笔样式 API | 端帽、拐角与虚线样式 |
| [render-path](./render-path) | 路径构造 API | 曲线与图形的路径构造 |
| [result](./result) | Result 结果页 | 成功、错误、警告与信息页 |
| [scene-nodes](./scene-nodes) | 场景节点构造器 | 七种特殊节点的构造与布局 |
| [scroll](./scroll) | Scroll 滚动 | 纵向、横向与双轴滚动的视口 |
| [segmented](./segmented) | Segmented 分段选择 | 周期切换与 block 撑满形态 |
| [select](./select) | Select 下拉选择 | label/value 分离、分组搜索与多选折叠 |
| [shadow-blur](./shadow-blur) | 阴影与层级 | 模糊阴影、卡片层叠与 elevation token |
| [skeleton](./skeleton) | Skeleton 骨架屏 | 占位行、呼吸态与组合形态 |
| [slider](./slider) | Slider 滑块 | marks、range 双滑块、step 与禁用 |
| [spin](./spin) | Spin 加载指示 | 旋转相位、自动旋转与 tip 文案 |
| [splitter](./splitter) | Splitter 分栏 | 拖动分栏与编程驱动 |
| [stack](./stack) | Stack 层叠 | 子节点层叠定位 |
| [statistic](./statistic) | Statistic 统计数值 | 金额、用户数与倒计时/正计时 |
| [steps](./steps) | Steps 步骤条 | 水平/垂直、error 状态与自定义图标 |
| [switch](./switch) | Switch 开关 | 尺寸、文案与 loading 态 |
| [table](./table) | Table 表格 | 固定列、分页、展开行、行列合并与筛选 |
| [tabs](./tabs) | Tabs 标签页 | line/card 形态与 closable 关闭 |
| [tag](./tag) | Tag 标签 | preset 预设色、closable 与 checkable |
| [text-layout](./text-layout) | 文本排版与测量 | 断行/省略/对齐与字重度量 |
| [theme](./theme) | 主题 Token | 语义色板、明暗主题与缓动曲线 |
| [timeline](./timeline) | Timeline 时间轴 | 交替轴、右轴与自定义 dot |
| [timepicker](./timepicker) | TimePicker 时间选择 | 12 小时制、区间、步进与禁用时段 |
| [tooltip](./tooltip) | Tooltip 提示 | 悬停提示与多行文本 |
| [tour](./tour) | Tour 引导 | 锚定元素的分步引导 |
| [transfer](./transfer) | Transfer 穿梭框 | 左右穿梭、搜索与全选 |
| [tree](./tree) | Tree 树 | 复选、级联勾选与异步加载 |
| [treeselect](./treeselect) | TreeSelect 树选择 | 单选、多选与标签折叠 |
| [typography](./typography) | Typography 排版 | 标题层级、Text 语义、复制/编辑/省略 |
| [upload](./upload) | Upload 上传 | 上传中状态与拖拽上传区 |
| [watermark](./watermark) | Watermark 水印 | 单行/多行文本平铺水印 |
