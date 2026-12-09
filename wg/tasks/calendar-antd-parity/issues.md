# Calendar 问题清单（OPEN 阻塞收口）

> 编号 OPEN-*/CLOSED-*；发现于用户复验或实现轮，确认后归入对应 T。

- CLOSED-01（T1，Select 基座）：wg Select 触发行 34 高/▾ 字形/内距 10 → 已回填
  antd 单行 Select：32 高/内距 11/chevron-down 12 图标/悬停边框 PrimaryHover/
  展开 Primary；下拉浮层圆角 8/内距 4/选项行内距 12/选中 #E6F4FF+600/悬停圆角 4/
  listHeight 256/打开滚动到选中项。回归：select/auto-complete/treeselect/
  cascader/form 审计 failed=0。
- CLOSED-02（T1/T3，悬停语义）：antd 全屏日历 cell hover 选择器未排除 disabled
  （特异性 4>2，hover 灰底对禁用格同样生效）；实现按官方 quirk 照抄，
  spec「点禁用 1 日」断言 #F5F5F5 灰底、移出恢复白底。
- CLOSED-03（T5，文档）：antd-parity/coverage 的 Calendar 行已按事实重写
  （「对齐」+ 不支持清单）；新增 alignment-cards/calendar.md。
- CLOSED-04（T2，引擎）：仅含权重子项的 flex 行/列固有交叉尺寸恒 0
  （日期行高被压成 0）→ `desiredFlex` 按 CSS 固有尺寸语义测量权重子项自然
  交叉尺寸；scene 回归用例 TestFlexWeightChildrenIntrinsicCross。
- CLOSED-05（T2，Select）：年份下拉 20 项时选中项在视口外且点不到 →
  打开时按 rc-virtual-list 最小滚动语义滚到选中项。
- CLOSED-06（用户真窗反馈，2026-12-09）：日历布局「宽不对」——doc 演示
  舞台的横向行为 shrink-to-fit，日历根 FillWidth 无从展开，真窗实测
  日历仅 268px（卡片 1000）。修复：doc 舞台按 demo 节点的 IsFillWidth()
  同步铺满（stage/row 传播）；真窗复测 936px（卡片内容宽）、格 134px。
- CLOSED-07（同轮）：日期盒 `margin 0 4 + FillWidth` 右溢（fillWidth 为
  width:100% 语义不扣 margin）——实测盒宽=格宽+溢出、数字行右缘越出
  单元格 12px。修复：单元格水平 padding 4 + 盒内层 padding 4 8 0 的等价
  结构；单测断言盒宽=格宽-8、内外缩 4/8、数字右缘贴值行右缘、最右列
  盒右缘=日历右缘-4。
- CLOSED-08（用户真窗反馈，2026-12-09）：整体卡顿、点日期延迟激活、最大化慢。
  实测：点选一帧 440–460ms、最大化 618ms。根因=引擎 desired/place 两阶段
  在嵌套 fillWidth 链下指数级重排（单帧 680 万次布局计算/1512 节点）；
  doc 页 fill 链深约 12 层。修复：doc 增 StageWidth(ctx)，示例显式定宽；
  Calendar Width>0 全子树定宽（零 fillWidth 链）单遍布局。修复后点选
  19–24ms、最大化 33ms、挂载首帧 32ms。fillWidth 嵌套链的协议级缺陷
  （约束归一化/单遍布局）记入对齐卡“遗留”，另行立项。
