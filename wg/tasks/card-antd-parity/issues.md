# Card antd 对齐 · 问题清单

> 状态图例：OPEN=未修复；CLOSED=已修复（附证据）；WONTFIX=官方语义非缺陷或超范围（D9）。

（暂无 OPEN。）

## CLOSED

- CLOSED-01 默认带阴影偏离官方 outlined：`NewCard` 默认改为 outlined
  （描边无阴影），Elevated=true 映射 borderless。证据：card_test.go /
  像素用例 / audit 描边色 Δ0。
- CLOSED-02 正文内距 12（官方 24）、描边 #D9D9D9（官方 #F0F0F0）：拆分
  Split token + Space.XXL。证据：audit 实测 #F0F0F0、正文顶 80 Δ0。
- CLOSED-03 actions 40 高/SpaceEvenly/无竖线：47 线+行、FlexTight 等分、
  1×22 竖线、项居中。证据：audit 47/99/×2/Δ0。
- CLOSED-04 cover 在最顶（官方在头后）：顺序重排 + 出血语义。证据：
  cover y Δ0=56（有头）/ 0（无头）、宽 240。

## WONTFIX（超范围，D9 如实标注）

- extra / size / hoverable / bordered·variant / styles·classNames / RTL。
- Card.Meta / Card.Grid / tabList / loading / type=inner。
- 阴影三层精确（单层近似）/ 标题与 actions 文字的 CSS 继承样式（内容组件自管）/
  cover `> * width:100%` 与顶角裁剪。
