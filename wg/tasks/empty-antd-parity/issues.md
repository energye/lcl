# Empty 已知问题登记

> 本任务按 antd 5.29.3 现有实现收口；实现/修复过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

（待实现后登记）

## 保留差异（非缺陷，入对齐卡）

- 富 ReactNode image / description / children：wg 以枚举+位图 / 字符串 / Widget 表达。
- 自定义图片地址（string URL）：wg 无网络/文件 IO，由宿主注入 `image.Image`。
- CSS className/rootClassName/prefixCls/style/classNames/styles：N/A（image 高度由
  `ImageHeight` 覆盖）。
- ConfigProvider renderEmpty：wg ConfigProvider 仅主题（已知差异）。
- `ant-empty-small`：其它组件的内部 className（Empty prop 无入口），N/A。
- 文本 `description` 非字符串真值（数字/布尔等）：wg 仅 nil / 空串 / 字符串三态。
