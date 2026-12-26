package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/examples/internal/launcher"
)

func main() {
	launcher.Main(doc.Meta{
		ID: "form", Title: "Form 表单", Group: doc.GroupData,
		What: []string{
			"antd 6.7.5 Form 全量对齐：Form/Form.Item/Form.List/Form.ErrorList/Form.Provider/FormRule/FormInstance/hooks 等价",
			"示例卡对齐官方 44 个 demo：basic/inline-login/login/register/layout/dynamic-form-item(s)/validate-* 等逐卡复刻",
			"布局：horizontal/vertical/inline、labelCol/wrapperCol span+offset+响应式 xs..xxxl、labelAlign/labelWrap/colon/requiredMark（true/false/optional/函数）、窄屏 ≤575 自动纵向（xs 例外）",
			"校验：required/whitespace/len/min/max/pattern/type/enum/transform/validator/fields/defaultField/dynamic/warningOnly/validateFirst、validateTrigger/validateDebounce/dependencies、zh_CN 默认模板 + validateMessages/messageVariables",
			"状态与方法：initialValues/fields 受控/preserve/clearOnDestroy、Get/Set/Validate/ValidateFieldsConfig/Submit/ScrollToFirstError、Form.Provider onFormChange/onFormFinish、FormFromContext/FormWatch/FormItemStatusOf",
			"控件联动：disabled/size/variant(4 种含 underlined)/validateStatus/hasFeedback 图标、ValuePropName(checked)/Trigger(onBlur)/Normalize/GetValueFromEvent/GetValueProps、填充型控件按 control 列宽回填、自定义子控件经 FormFieldControl 协议接入",
			"Form.List：稳定 Key、Add/AddWith/Remove/RemoveMany/Move、InitialValue、列表级 rules/ErrorList、RenderRow/RenderFooter 自定义行（antd render-prop 等价）、行字段键 name[i].field 注册与行级错误展示",
			"错误布局：普通项按 antd margin-offset 恒定占位；inline 错误为覆盖层不改行宽/高；ReserveHelp 恒定提示槽位供动态行使用",
			"N/A：CSS 类/DOM 属性（className/rootClassName/style/classNames/styles/prefixCls/id/htmlFor/component DOM 类型）、富 ReactNode（label/help/extra/tooltip 富内容可用 LabelWidget/Widget 组合近似）",
		},
		Demos: buildFormDemos(),
		API:   formAPIRows(),
	})
}

func formAPIRows() []doc.APIRow {
	return []doc.APIRow{
		{Name: "NewForm / UseForm", Type: "func() *Form", Desc: "创建表单实例（antd Form.useForm）；Form 同时是 FormInstance"},
		{Name: "Form 配置", Type: "Layout/LabelCol/WrapperCol/LabelAlign/LabelWrap/Colon/RequiredMark/RequiredMarkFunc", Desc: "布局与标签：labelCol/wrapperCol span+offset+响应式 xs..xxxl；requiredMark true/false/optional/函数"},
		{Name: "Form 上下文", Type: "Disabled/Size/Variant/Tooltip/FeedbackIcons/Name", Desc: "disabled/size/variant(含 InputUnderlined)/tooltip/自定义反馈图标/Provider 名称"},
		{Name: "Form 值模型", Type: "InitialValues/Fields/Preserve/ClearOnDestroy", Desc: "initialValues 展开为规范路径；Fields 受控；preserve 移除保留；卸载清理"},
		{Name: "Form 校验", Type: "Rules(field,...FormRule)/ValidateMessages/ValidateTrigger", Desc: "声明式规则注册 + 扁平 validateMessages 覆盖（zh_CN 默认模板）"},
		{Name: "Form 回调", Type: "OnValuesChange/OnFieldsChange/OnFinish/OnFinishFailed", Desc: "值/元数据变化与提交结果回调（FormErrorInfo：Values/ErrorFields/OutOfDate）"},
		{Name: "Form 方法", Type: "Get/Set/Validate/ValidateFieldsConfig/Submit/ScrollToField/ResetFields", Desc: "GetFieldValue/GetFieldsValue(+All/Of/Filter)、GetFieldError(s)/Warning、IsField(s)Touched/Validating、SetFields(Value)、GetFieldInstance"},
		{Name: "Form.Item", Type: "Name/Label/LabelNull/LabelWidget/Child/Required/Rules", Desc: "name path（user.name / items[0].title）；label=null 列偏移；Child 内置控件自动绑定 + FormFieldControl 自定义协议"},
		{Name: "Form.Item 布局展示", Type: "Layout/LabelAlign/LabelCol/WrapperCol/Colon/Tooltip/Help/Extra/Hidden/NoStyle/ReserveHelp/AutoWidth", Desc: "单项覆盖布局列；ReserveHelp 恒定错误位；AutoWidth 行内收缩；hidden 仍注册校验；noStyle 去包装保留状态上下文"},
		{Name: "Form.Item 值/校验", Type: "InitialValue/Dependencies/ValuePropName/Trigger/ValidateTrigger/ValidateFirst/ValidateDebounce/ValidateStatus/HasFeedback/Normalize/GetValueFromEvent/GetValueProps/MessageVariables", Desc: "布尔控件 ValuePropName=checked；Trigger=onBlur；值双向变换；防抖/首错/依赖/反馈图标"},
		{Name: "FormRule", Type: "Required/Whitespace/Len/Min/Max/Pattern/Type/Enum/Transform/Validator/Message/WarningOnly/DefaultField/Fields/ValidateTrigger/Dynamic", Desc: "antd Rule 直译；validator 同步返回 string；warningOnly 排最后且进 Warnings；类型含 string/number/integer/float/boolean/array/object/url/email/tel/date/hex/enum"},
		{Name: "Form.List / ErrorList / Provider / Hooks", Type: "NewFormList/Add/AddWith/Remove/RemoveMany/Move/RenderRow/RenderFooter/Values/Rules + FormErrorList + FormProvider + FormFromContext/FormWatch/FormWatchOn/FormItemStatusOf", Desc: "稳定 Key、InitialValue、自定义行渲染、列表错误/警告；Provider onFormChange/onFormFinish；hooks 等价；CSS 类/DOM/富 Node N/A"},
	}
}
