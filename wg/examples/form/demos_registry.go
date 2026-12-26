package main

import (
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

type demoDef struct {
	title string
	note  string
	build func(w float32) ui.Widget
}

func demoList(defs []demoDef) []doc.Demo {
	out := make([]doc.Demo, 0, len(defs))
	for _, d := range defs {
		d := d
		out = append(out, doc.Demo{Title: d.title, Note: d.note, Build: func(ctx *ui.BuildContext) ui.Widget {
			return formStage(d.build)
		}})
	}
	return out
}

func buildFormDemos() []doc.Demo {
	var defs []demoDef
	defs = append(defs, basicDemos()...)
	defs = append(defs, dynamicDemos()...)
	defs = append(defs, layoutDemos()...)
	defs = append(defs, validateDemos()...)
	defs = append(defs, methodsDemos()...)
	defs = append(defs, officialMoreDemos()...)
	return demoList(defs)
}

func dynamicDemos() []demoDef {
	return []demoDef{
		{
			title: "dynamic-form-item · 动态增删表单项",
			note:  "Form.List：Add/AddWith(head,0)/Remove，行错误位于对应输入框下且不改变布局；虚线 Add field + 删除图标；列表规则 At least 2 passengers",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, dynItemForm, dynItemStat)
			},
		},
		{
			title: "dynamic-form-items · 动态增删行",
			note:  "Form.List users 行内 First Name / Last Name 必填（Missing first/last name）+ 删除图标 + 虚线 Add field",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, dynItemsForm, dynItemsStat)
			},
		},
		{
			title: "dynamic-form-items-no-style · 无样式动态表单",
			note:  "Form.Item label=Users 包裹 Form.List；行内 Last Name / First Name + 删除图标；默认必填文案",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, noStyleForm, noStyleStat)
			},
		},
		{
			title: "dynamic-form-items-complex · 嵌套 Form.List",
			note:  "Card 包裹外层 items：Name 输入 + 内嵌 Form.List list（first/second），卡片 Close 删除、Add Sub Item / Add Item，实时 JSON 预览",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, complexForm)
			},
		},
		{
			title: "dynamic-form-items-drag-sorting · 拖拽排序",
			note:  "行首 Holder 拖动手柄：按住上下移动按行距计算目标下标调用 Move，行数据随顺序重排",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, dragForm, dragStat)
			},
		},
		{
			title: "ref-item · 字段聚焦",
			note:  "Form.getFieldInstance 取控件实例：Focus Form.Item 聚焦 test、Focus Form.List 聚焦 list[0]；初始 list=['light']",
			build: func(w float32) ui.Widget {
				return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
					refCtx = ctx
					inner := formCol(w, 600, refForm, refStat)
					return ctx.Build(inner)
				})
			},
		},
	}
}

func basicDemos() []demoDef {
	return []demoDef{
		{
			title: "basic · 基本使用",
			note:  "labelCol 8 / wrapperCol 16 / maxWidth 600：用户名、密码、Remember me、Submit；空提交在控件下报错",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, basicForm, basicStat)
			},
		},
		{
			title: "inline-login · 内联登录",
			note:  "layout=inline：前缀图标 + 必填校验 + 两项都 touched 且无错时 Log in 才可用；错误为覆盖层不改变行高",
			build: func(w float32) ui.Widget {
				return vbox(12, inlineForm, inlineStat)
			},
		},
		{
			title: "login · 登录框",
			note:  "maxWidth 360：username/password 前缀图标、Remember me 默认勾选与 Forgot/Register 链接、block 登录按钮",
			build: func(w float32) ui.Widget {
				return vbox(8, formCol(w, 360, loginForm), loginStat, loginState)
			},
		},
		{
			title: "layout · 表单布局",
			note:  "Horizontal / Vertical / Inline 三布局切换；Field A/B 输入框 + Submit；默认 maxWidth 600，inline 布局不受 600 限制；horizontal 标签自然宽紧贴控件",
			build: func(w float32) ui.Widget {
				return layoutStage
			},
		},
	}
}

// 供后续文件使用，避免未使用导入告警。
var _ = widgets.FormHorizontal
