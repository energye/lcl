package widgets

import (
	"testing"

	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
)

// noStyleProbe 模拟带状态的动态容器（静态 Flex 指针不会在 Form 重建时自动
// 刷新子项；嵌入 ui.Base 后 formMarkDirty 可标脏槽位重跑 Build）。
type noStyleProbe struct{ ui.Base }

func (p *noStyleProbe) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(&Flex{Children: []ui.Widget{
		&FormItem{Name: "captcha", NoStyle: true,
			Rules: []FormRule{{Required: true, Message: "Please input the captcha"}},
			Child: &Input{}},
		&Button{Text: "Get captcha"},
	}})
}

func TestFormValidatorRunsOnEmptyValue(t *testing.T) {
	f := NewForm()
	called := 0
	cb := &Checkbox{}
	f.Items = []FormItem{{
		Name:          "agreement",
		ValuePropName: "checked",
		Rules: []FormRule{{
			Validator: func(rule FormRule, value any) string {
				called++
				if b, ok := value.(bool); ok && b {
					return ""
				}
				return "Should accept agreement"
			},
		}},
		Child: cb,
	}}
	c, _ := newFormContainer(t, f, 400, 160)
	_, errs := f.ValidateFields()
	if called != 1 {
		t.Fatalf("空值应执行自定义 validator：called=%d", called)
	}
	if len(errs) != 1 || len(errs[0].Errors) == 0 || errs[0].Errors[0] != "Should accept agreement" {
		t.Fatalf("空值 validator 应产出错误: errs=%v", errs)
	}
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if formFindText(c, "Should accept agreement") == nil {
		t.Fatal("校验后应渲染 Should accept agreement 错误文案")
	}

	// required + validator 空值仍短路为 required（async-validator 语义）。
	f2 := NewForm()
	vc := 0
	f2.Items = []FormItem{{
		Name: "name",
		Rules: []FormRule{{
			Required: true, Message: "请输入名字",
			Validator: func(rule FormRule, value any) string {
				vc++
				return "validator should not run"
			},
		}},
		Child: &Input{},
	}}
	f2.Build(formTestCtx())
	_, errs2 := f2.ValidateFields()
	if vc != 0 {
		t.Fatalf("required 空值不应再跑 validator: %d", vc)
	}
	if len(errs2) != 1 || errs2[0].Errors[0] != "请输入名字" {
		t.Fatalf("required 空值应先报 required: %v", errs2)
	}
}

func TestFormNoStyleSubItemErrorPropagatesToParent(t *testing.T) {
	f := NewForm()
	probe := &noStyleProbe{}
	f.Items = []FormItem{{Label: "Captcha", Child: probe}}
	c, _ := newFormContainer(t, f, 500, 200)
	_, errs := f.ValidateFields()
	if len(errs) != 1 || errs[0].Name != "captcha" {
		t.Fatalf("嵌套 noStyle 字段应校验注册: errs=%v", errs)
	}
	for i := 0; i < 2; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if formFindText(c, "Please input the captcha") == nil {
		t.Fatal("noStyle 子项错误应上交给父 Form.Item 显示")
	}
}
