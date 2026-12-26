package widgets

import (
	"testing"
)

// TestFormItemLayout 表单布局：vertical 纵向、horizontal 横向、inline 同行。
func TestFormItemLayout(t *testing.T) {
	ctx := dataCtx()

	v := FormItem{Label: "垂直", Child: NewInput(""), Layout: FormItemLayoutVertical}
	nv := v.Build(ctx)
	if nv == nil {
		t.Fatal("vertical 构建失败")
	}
	rowV := nv.Children()[0]
	if len(rowV.Children()) < 2 {
		t.Fatalf("vertical 应有标签+控件两段，got %d", len(rowV.Children()))
	}

	h := FormItem{Label: "水平", Child: NewInput("")}
	if n := h.Build(ctx); n == nil {
		t.Fatal("horizontal 构建失败")
	}

	in := FormItem{Label: "行内", Child: NewInput(""), Layout: FormItemLayoutHorizontal}
	if n := in.Build(ctx); n == nil {
		t.Fatal("inline 构建失败")
	}

	lc := FormItem{Label: "栅格", Child: NewInput(""), LabelCol: FormColSpan(6)}
	nlc := lc.Build(ctx)
	if nlc == nil {
		t.Fatal("labelCol 构建失败")
	}
}
