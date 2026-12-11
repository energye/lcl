# Cascader 对齐进度

## 2026-12-11 · T0 规格冻结与基线

- 官方源码：`components/cascader/{index.tsx,style/index.ts,style/columns.ts,
  style/panel.ts}`、`rc-cascader@3.34.0`（Cascader/OptionList/Column/
  useSearchOptions/useSelect/useValues/useActive）、`components/select/style/
  {index.ts,single.ts}` 与 antd checkbox 样式全量精读；缓存
  `.cache/antd-cascader/`。
- 官方 UMD 实测（antd@5.29.3 + React18 + dayjs，reset.css，Windows
  Chromium file://；基础/默认值/搜索/多选/maxTag/空态 6 场景）：
  - 触发框 184×32、padding 0 11、行高 30、占位 .25、开态值转占位色；
    hover #4096FF / 开态 #1677FF + 0 0 0 2px rgba(5,145,255,.1)；
    箭头 12 右 11 .25；清除钮 12×12 右 11 .25 hover .45；
  - 多选 padding 1 24 1 3、tag 24 高/.06 底/4 圆角/0 4 0 8/2 4 2 0；
    MaxTagCount 折叠 `+ 1 ...`；
  - 面板无边框圆角 8 三层阴影 padding 0 下距 4；列 min 111/高 180/
    padding 4/非末列 1px #F0F0F0；条目 32 高 5 12/圆角 4/hover .04/
    激活 #E6F4FF+600 文字不变；打开活动路径=值路径（3 列）；
  - 多选：行父级只展开不勾选、复选框整枝、SHOW_PARENT 回落父路径、
    半选 8×8 主色方块、未知值保留；tag × 取消整枝；
  - 搜索：单选只列叶子、limit 50、完整路径行、命中 #FF4D4F、
    宽=内容（237.56 实测）、高 180；空态 184×99。
- 现状基线：panel 180 列宽/240 列高/28 行高、激活=主色文字、多选精确
  路径集合、搜索含父级、触发框 220 无状态/清除。差异 10 项 → plan.md。
- 决策 D1–D14 冻结；新增 `overlay.Host.SetSize`（内容自适应尺寸）。

## 2026-12-11 · T1–T4 实现

- `overlay/host.go`：`SetSize(id, size)` 更新 Entry.Size 并 relayout
  （与 SetOffset 同型）；`host_test.go` 增用例（尺寸变化后定位 160×90、
  未知句柄 false）。
- `cascader.go` 重写：
  - 触发框 184 默认；hover/开态边框与 2px ControlOutline 环（paint-only）；
    开态值转占位色（quirk）；值文本省略（Src 全文/Layout 省略）；
    清除钮 12×12 灰圆白叉（hover .45）显隐 + 清值回调；
  - 多选 tag 官方几何、`+ N ...` 折叠、× 自绘（.45→.88）、tag 被动、
    行高 28 换行、触发器高自适应；
  - 面板内容驱动宽（列 min 111、文本+48/多选+72、搜索+32）、高 180、
    内距 4、1px Split 分隔、Scroll 池化保滚动位；条目 32 高 hover 原地刷、
    激活 InfoBg+Semibold、展开图标 12 Icon；
  - 打开活动路径=值路径；点父级/叶子按官方分流；
  - 多选 effectiveChecked 传导 + togglePath（整枝、祖先重算、
    SHOW_PARENT 去重、未知值保留）+ 复选框三态（勾/半选/常、hover 主色）；
    面板刷新 uiPost 投递（定时器统一契约，TestCascaderTogglePostsToUI 兼容）；
  - 搜索：Input 通道 + 包装节点 Capture 开合/hover；叶过滤/limit 50/
    完整路径 + 关键词 Danger 高亮；内容驱动宽；选中清搜索；
  - 空态 触发框宽×99 + 暂无数据；`DismissOutsideKeepAnchor` 触发框开合。
- 单测重写：conduction/SHOW_PARENT/半选、未知值、搜索叶过滤+limit、
  值路径/展开列数、关键词切分；`cascader_visual_test.go` 像素回归
  （边框三态/环带/分隔线/激活/hover/tag/半选/清除钮/搜索面板+红字节点）。

## 2026-12-11 · T5–T7 示例/真窗/回归

- 示例改官方 4 demo（基本/默认值/搜索/多选；英文数据；官方 disabled/
  disableCheckbox/responsive maxTagCount 未复刻）；spec 重写为 4 段
  24 用例（全部自包含：开面板/展开/勾选均在 when 内，适配审计每 case
  前 closeOverlays）。
- 调试修正：
  1) 触发框文本被预省略导致 text 断言只看到 "Zhej…"——Src 改保留全文，
     Layout 用省略串；
  2) 列宽公式漏 menu padding 8 → 第二列 "Hangz…" 截断（条目查找失败）；
     列宽改 文本+24+8+子级 16（多选另加 24）；
  3) 搜索触发框 Input 占位与值文本叠画——有值时 Placeholder 置空、
     值文本关闭态用正文色、开态转占位色。
- 真窗 `go run ./wg/examples/cascader --audit`：**pages=4 failed=0**
  （40 findings；触发框/面板/列/条目/激活/悬停/搜索/多选/tag/清除全 PASS）。
- 聚焦回归：`go test ./wg/widgets/ ./wg/overlay/` 全绿。

## 2026-12-11 · T8 §6A 探针

- `probes/cascader_test.go`（gateprobe）：100 实例混合（单/初值/多选/
  搜索）mount+首帧 10.6ms、稳态 P95 0ms、开面板 9.9ms、展开列 23.8ms、
  勾选 12.0ms、搜索键入重绘 P95 12.0ms（阈值 250/16/30/30/30/16）。
- `wg-gate probe new` 注册 `cascader-antd-parity`（covers 8 文件）。

## 2026-12-11 · T9 文档收口

- 新增 `docs/wg-engine/alignment-cards/cascader.md`（官方基线/决策/
  证据/9 项已知差异）；`antd-parity.md` Cascader 行改「对齐（现有 API）」；
  `coverage-audit.md` Cascader 段同步。
- 待：全量门禁 → verify → close → 提交授权。

## 2026-12-11 · 真窗反馈修复（引擎 picture 分叉表裁剪栈）

- 反馈：多选 Light 子项 hover / 滚轮滚动后滚动条消失；鼠标划入复选框
  复选框被白块盖掉；点击父节点恢复。
- 复现（headless 像素）：wheel 后 bar track/thumb=0；hover 行后滑块顶部
  被抹白。A/B：`DisableSubtreeCache=true` 即正常。
- 根因：子树缓存命中在 Save 作用域内切分 picture 指令流；
  `closePicture` 只重放 scissor、不重建 Save 栈；后端逐表回放时表内
  Restore 与上一张表的 Save 配不上对，旧裁剪（112×180 第一列菜单
  视口）常驻，裁掉第二列右缘/滚动条。
- 修复：`render.Recorder.Restart` 产出自含指令表——表头按激活裁剪栈
  合成 Save+设备裁剪（祖先逐级+当前），表尾补齐 Restore，每张表以
  0 深度收尾；跨表真实 Restore 落回正确父级裁剪。
- 回归：`render/recorder_test.go` 两例；`cascader_visual_test.go`
  新增滚动条保持像素回归（子行/复选框 hover + 滚轮 + 内容位移）；
  单窗 `cascader --audit` failed=0；render/composite/raster/overlay/
  widgets/wg 全绿。
- 探针 covers 增加 `wg/render/recorder.go`、`wg/render/recorder_test.go`
  并重新注册；任务需重新 verify（代码树变化）。

## 2026-12-12 · 多选语义收口（rc-cascader/rc-tree 对拍）

- 官方 UMD/源码逐项对拍发现：值序应按勾选插入序（conductCheck fill/clean
  序）而非 DFS；叶子行点击要先设活动路径再 toggle；复选框点击不改活动
  路径；多选+搜索组合触发框应为 tag 流+行内输入，搜索行带复选框
  （框点只勾选/行点设活动路径）；MaxTag 折叠 chip 点击等同触发框。
- 实现：
  - conductFill/conductClean 逐行为移植（种子序+向下补齐+向上父键追加；
    clean 自顶向下清子孙、自底向上删父键），casState/formatConduct 收口，
    togglePath 用传导序回填 Values（tag/onChange 顺序=勾选先后）。
  - pick：多选叶子行与父级行一样设 expandPath（官方 triggerOpenPath），
    列展开到叶子、父列+叶子高亮。
  - 多选+搜索：新增 buildMultiSearchTrigger（tag 流+行内 borderless Input，
    槽位/换行/tag×命中优先/Capture 聚焦开合）；buildSearchItem 多选带
    复选框（框点=清搜索+toggle 不改活动路径；行点=设活动路径+toggle）；
    搜索宽计入复选框。Input 增 focusFor（组合触发区点击聚焦编辑会话）。
  - MaxTag chip 改被动命中；搜索面板最小宽修正（原 min 逻辑恒 119）。
- 示例：新增第 5 卡「多选搜索」；spec 新增多选 3 例（叶子行活动路径/
  勾选顺序/清除钮）与多选搜索 4 例（行内过滤/框选/行选活动路径/tag×）。
- 真窗：cascader --audit pages=6 failed=0。
- 探针：100 实例 mix 的第 4 档改为多选+搜索组合触发框。

## 2026-12-12 · 多选折叠配置（antd maxTagCount）

- 新增 `MaxTagCountResponsive`（antd maxTagCount="responsive"，
  rc-overflow 语义）：单行按可用宽度贪心显示 tag，其余折叠 "+ N ..."，
  触发框保持 32 单行；Responsive 优先于数值 `MaxTagCount`（数值形态保留
  tag 可换行，上限 N + 折叠）。
- 折叠 chip 独立被动锚 `cascader-tag-more`（点它等同触发框开合）。
- 示例新增第 6 卡「多选折叠」；spec 新增 5 例（初态/勾选 3 值折叠
  1 tag+2 chip/单行 32/chip 开合/新增值 +3）；API 行同步
  MaxTagCountResponsive。
- 探针 mix 多选档改为 responsive+3 值（100 实例折叠布局预算）。
- 真窗：cascader --audit pages=7 failed=0。
