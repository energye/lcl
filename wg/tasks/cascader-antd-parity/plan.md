# Cascader antd 对齐（现有实现收口）· 组件开发计划

> 状态：IMPLEMENTED（2026-12-11；T1–T8 完成，单窗审计 failed=0、
> 探针达标；待全量门禁 → verify/close → 提交授权）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/cascader.go`
>
> 关联：`wg/examples/cascader/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`（Cascader 行）、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/cascader.md`（新）
>
> 基准：**antd 5.29.3** `components/cascader/{index.tsx,style/index.ts,style/columns.ts}`
> + `rc-cascader@3.34.0`（Cascader/OptionList/Column/useSearchOptions/useSelect/useValues）
> + `components/select/style/{index.ts,single.ts}`（触发框=Select 同源）+
> 官方 demo（basic/default-value/search/multiple）；关键值用官方 UMD
> （antd@5.29.3 + React18 + dayjs，reset.css，Windows Chromium file://）
> 实测复证（2026-12-11）。缓存：`.cache/antd-cascader/`。

---

## 0. 新会话先读

1. 本文件 + `progress.md`；
2. `wg/widgets/cascader.go`（现状：面板 180 列宽/240 列高/28 行高、
   激活=主色文字、多选精确路径集合、搜索含父级行、触发框 220 宽）；
3. `wg/widgets/select.go`（触发框悬停/开态样式先例）与
   `wg/widgets/control.go` Checkbox（indeterminate 已有）；
4. `wg/examples/cascader/{main.go,spec.json}`；
5. `wg/overlay/host.go`（Entry.Size/Offset、`Relayout`、`SetSize` 新增）。

### 官方实测基线（2026-12-11，antd@5.29.3 UMD 计算样式）

| 项 | 实测值 |
|---|---|
| 触发框根 | 宽 **184**（`controlWidth`）、高 **32**、圆角 6、边框 1px `#D9D9D9` |
| 单选 selector | padding **0 11px**、文字 14/行高 30、占位色 `rgba(0,0,0,.25)`；值文本尾部留 18（箭位）；**开态值文本转占位色**（quirk） |
| 开态 | 边框 **#1677FF** + 阴影 `0 0 0 2px rgba(5,145,255,.1)`（focused 态；Esc 关闭后仍保持到失焦） |
| 悬停（未开） | 边框 `#4096FF`（colorPrimaryHover） |
| 箭头 | anticon-down **12×12**、右 11、垂直居中、色 `rgba(0,0,0,.25)`、开态无旋转 |
| 清除钮 | CloseCircleFilled 12×12、右 11 覆盖箭头层、色 .25、白底圆、`select:hover` 时出现、hover 转 .45 |
| 多选 selector | padding **1px 24px 1px 3px**、placeholder 左 8；行高 32 起、tag 换行增高 |
| tag | 高 **24**、底 `rgba(0,0,0,.06)`、圆角 **4**、padding **0 4 0 8**、margin **2 4 2 0**、字号 14/行高 22；× 图标 10、色 .45、hover .88 |
| maxTagCount 折叠 | 文本 **`+ N ...`**（空格分隔、尾部三点）、与 tag 同样式 |
| 下拉层 | 无边框、圆角 **8**、bg #FFF、阴影 `0 6px 16px rgba(0,0,0,.08), 0 3px 6px -4px rgba(0,0,0,.12), 0 9px 28px 8px rgba(0,0,0,.05)`、padding 0、**下距 4**、左对齐触发框 |
| 列 menu | min/实际宽 **111**（内容宽=文本+24+有子级 16）、高 **180**、padding **4**、overflow auto；非末列右分隔线 1px `rgba(5,5,5,.06)`（#F0F0F0） |
| 条目 | 高 **32**（5+22+5）、padding **5px 12px**、字 14/22、色 .88、圆角 **4**、cursor pointer、transition all .2s |
| 条目 hover | 底 `rgba(0,0,0,.04)` |
| 条目激活 | 底 **#E6F4FF**、**font-weight 600**、文字仍 .88（不是主色！）；激活停 hover 仍保持激活底 |
| 展开图标 | anticon-right **12**、色 .45、margin-left 4；叶子无；多选叶子/父级规则同 |
| 打开时活动路径 | 单选=**当前值路径**（开面板即展开到叶子列）；多选=空（仅第一列） |
| 多选复选框 | 16×16、边 `#D9D9D9`、圆角 4、右距 8；勾选实底 #1677FF 白勾；半选白底+8×8 主色方块 |
| 多选语义 | 行点击：父级=**只展开不勾选**；叶子=勾选+不关面板；复选框点击=勾选（父级=全子孙）；conduction + `showCheckedStrategy=SHOW_PARENT`（全选子级回落父路径）；tag=值路径末级 label；× = 取消整棵子树 |
| 搜索 | 默认只列**叶子**（multiple 时含父级，可按需）；过滤=路径任一 label 含子串（不区分大小写）；**limit 50**；行=完整 label 链 `" / "` 连接；命中段色 **#FF4D4F**；行高 32；面板宽=内容宽（≥111）、高 180 |
| 搜索选择 | 单选只可点叶子（父级搜索结果不可选）；选中后清搜索并关闭；multiple 不关面板 |
| 空态 | 下拉保持触发框宽 184、菜单高 auto（实测 99）；菜单项禁用色 .25；内容=Empty small（图+文案） |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 范围 = 现有 API**：`Options/Value/Placeholder/Width/OnChange`、
  `ShowSearch/OnSearch/Filter`、`Multiple/Values/MaxTagCount/OnValuesChange`、
  `Show/Close/IsOpen`。官方 `changeOnSelect`、`expandTrigger=hover`（默认 click）、
  键盘导航、禁用项/`disableCheckbox`、异步加载、`displayRender`/`optionRender`、
  `size/status/variant/suffixIcon/placement/allowClear{clearIcon}`、`searchValue`
  受控、`showCheckedStrategy=SHOW_CHILD` **不做**；`MaxTagCountResponsive`
  （antd maxTagCount=responsive 单行按宽折叠）已实现，台账记录。
- **D2 触发框**：默认宽 **184**（原 220）；高 32；padding 11；文字 14；
  占位色 `TextPlaceholder`；开态值文本转占位色（官方 quirk）；
  悬停边框 `PrimaryHover`，开态边框 `Primary` + `ShadowSpec{Spread:2,
  Color:rgba(5,145,255,.1)}`；关闭后不保留 focused 视觉（官方保持到失焦，
  属已知偏差，台账标注）；值文本按可用宽（W−42）截断加 `…`。
- **D3 清除**：值非空时渲染清除钮（12×12、右 11、白底圆+灰叉，视觉近似
  CloseCircleFilled）；触发框 hover 时显示（`SetVisible` 原地切换，不重建）；
  点击清空值并回调（单选 `OnChange([])`，多选 `OnValuesChange([][]string{})`），
  不开关面板；未选值时不渲染。
- **D4 多选 tag**：官方几何（24 高/.06 底/4 圆角/0 4 0 8/2 4 2 0/14 号）；
  `MaxTagCount>0` 折叠为 `+ N ...`（原 `+N`）；tag × = 取消该值路径整棵子树；
  tag 本体被动（点击落到触发框开合）；多行换行、触发框高自适应。
- **D5 面板**：覆盖层 AutoSize（W/H 内容驱动），下距 4；无边框、圆角 8、
  Surface 底、`Elevation[1]` 阴影（与 Select 同先例）；padding 0。
  列宽= max(111, 文本宽+24+(有子级?16:0))；列高固定 **180**、内距 4、
  滚动复用 `Scroll`（列滚动位置跨重建保留）；非末列 1px `Split` 分隔。
- **D6 条目**：32 高、5px 12px、圆角 4、14/22；hover `FillHover` 原地刷；
  激活 `InfoBg` + `Semibold`、文字 `Text`；激活判定=该列处于活动路径
  （单选开面板=值路径；点击父级=新路径；多选行点击父级=展开）；展开图标
  12、`Icon` 色、右 12、叶子不画。
- **D7 单选行为**：点父级→活动路径替换并刷新列（同帧内容刷新，不再
  close+reopen）；点叶子→设 Value、关面板、`OnChange`、触发框显示 label 链。
  开面板时活动路径=值路径（官方 useActive 语义）。
- **D8 多选语义**（conduction，rc-tree 语义复刻）：
  - 行点击：父级只展开；叶子 toggle；复选框 toggle（父级=勾/清全部子孙）；
  - 勾选：自身+全部子孙勾选，祖先按"全勾=勾/部分=半选"传导；
  - 取消：自身+全部子孙取消，祖先重算勾/半选；
  - 值回填 = 勾选键按 **SHOW_PARENT** 去重（父键已勾则弃子键），
    顺序按树 DFS（与官方 entity 序遍历一致）；`Values` 允许父路径；
  - 打开时把初始 Values 传导（父路径隐含全子孙）；tag 显示值路径末级 label；
  - tag × 对值路径做取消整棵子树；面板开着时原地刷新勾选态。
- **D9 搜索**：触发框用现有 Input 组件（IME/审计输入同通道），外层包装
  节点承接 hover/点击开合（Capture）；默认过滤=路径任一 label 含子串
  （大小写不敏感）、`Filter` 覆盖；**仅叶子**（multiple 含父级）；`limit 50`；
  结果行=完整 label 链、命中段 `Danger`（=colorHighlight #FF4D4F）；
  行宽=内容宽（≥111）、列高 180；点行=按 D7/D8 选择并清搜索；
  搜索面板宽度变化走覆盖层 `SetSize`（新增引擎 API）+ `Relayout`，不 reopen。
  搜索触发框变体不做清除钮/开态环（Input 自身焦点环先例），台账标注。
- **D10 空态**：无选项/无匹配时面板宽=触发框宽、高 99（官方实测外层），
  单列内 `暂无数据`（`TextDescription`，无官方 Empty 插图——如实标注）。
- **D11 引擎**：`overlay.Host` 增 `SetSize(id, geom.Size)`（更新 Entry.Size
  并重定位，与 SetOffset 同型）；面板内容/宽度/列数变化用
  「重算尺寸→换内容→SetSize→Relayout」，不 close+reopen；Scroll 实例池化
  保滚动位；触发框重建经 `controlBase.attach` 改锚浮层。
- **D12 示例**：照官方 demo 建 4 卡：**基本 / 默认值 / 搜索 / 多选**
  （官方英文数据 Zhejiang/Hangzhou/West Lake；多选 Light/Bamboo——
  另加组合扩展卡「多选搜索」「多选折叠」（MaxTagCountResponsive 复刻官方
  maxTagCount=responsive）；API 行保持 12。
- **D13 测试锚**：`cascader`（触发框）、`cascader-panel`、`cascader-col`
  （列滚动壳）、`cascader-item`、`cascader-expand`（图标，被动）、
  `cascader-check`（多选复选框）、`cascader-tag`、`cascader-tag-x`、
  `cascader-clear`；搜索行复用 `cascader-search-item`。
- **D14 验证**：单测覆盖 conduction/SHOW_PARENT/半选、搜索叶过滤+limit、
  活动路径初始化、tag 顺序；像素测试覆盖触发框开态环/清除钮/tag/激活条/
  hover/分隔线/搜索高亮；真窗 `--audit` 断言几何与颜色；§6A 探针覆盖
  100 实例挂载、开面板、展开列、勾选、搜索帧。

### 差异 → 任务映射

| # | 差异（改前） | 任务 |
|---|---|---|
| 1 | 触发框 220 宽、无悬停/开态边框环、无清除钮、开态值不转灰 | T1/D2/D3 |
| 2 | 多选 tag 22 高/11 号字/`+N` 折叠 | T1/D4 |
| 3 | 面板列宽 180/列高 240/行高 28/无列内距/无分隔线色 | T2/D5 |
| 4 | 激活=主色文字（官方=浅底+加粗、文字不变） | T2/D6 |
| 5 | 开面板活动路径恒空（官方=值路径） | T2/D7 |
| 6 | 多选精确路径集合、行点击父级也 toggle、无传导/半选/SHOW_PARENT | T3/D8 |
| 7 | 搜索含父级行、无 limit、无关键词高亮、面板定宽 180 | T4/D9 |
| 8 | 空态空白面板 | T2/D10 |
| 9 | 面板 close+reopen 换宽度（官方内容自适应） | T2/D11 |
| 10 | 示例/文档旧口径（主色高亮、180/240 令牌、+N） | T5/T9 |

### 工程约束

- 先冻结规格（本文件）再实现；每轮跑聚焦回归，最终全量门禁。
- 不引入第三方依赖；不改无关组件；`overlay.SetSize` 为引擎最小新增（带单测）。
- 验收优先数值/几何证据；审计断言用几何/像素/文本，不依赖截图。
- 每轮把结果追加到 `wg/tasks/cascader-antd-parity/progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | `progress.md`、本文件、task 注册 |
| T1 | P0 | 覆盖层 SetSize + 触发框（D2/D3/D4） | T0 | `wg/overlay/host.go`+测试、`cascader.go` |
| T2 | P0 | 面板/菜单/激活/活动路径/空态（D5/D6/D7/D10/D11） | T1 | `cascader.go` |
| T3 | P0 | 多选 conduction + SHOW_PARENT + 半选（D8） | T2 | `cascader.go`、单测 |
| T4 | P0 | 搜索（D9） | T2 | `cascader.go`、单测 |
| T5 | P1 | 示例 4 demo 官方内容（D12） | T1–T4 | `wg/examples/cascader/main.go` |
| T6 | P0 | spec 真窗断言重写（D14） | T5 | `spec.json`、单窗 `--audit` |
| T7 | P1 | 单测/像素回归 | T3/T4 | `cascader_test.go`、`cascader_visual_test.go` |
| T8 | P0 | §6A 探针注册 | T7 | `probes/cascader_test.go`、probe.json |
| T9 | P0 | 文档收口 + 全量门禁 + verify/close | T6/T8 | 台账/对齐卡、门禁报告、task 证据 |

## 2. 验收命令

```bash
cd E:/app/workspace/lcl
go test -count=1 ./wg/widgets/ ./wg/overlay/
go run ./wg/examples/cascader --audit
go test -tags gateprobe ./wg/internal/gate/probes -run '^TestProbeCascader' -count=1
go run ./wg/cmd/wg-gate task verify --id cascader-antd-parity
go run ./wg/cmd/wg-gate run
go run ./wg/cmd/wg-gate task close --id cascader-antd-parity
```
