package widgets

// Descriptions 网格模型：行分组与列宽求解（antd 5.29.3
// components/descriptions/hooks/useRow.ts 的 Go 直译 + CSS 2.1
// §17.5.2 表格 auto 布局的 min/max 求解）。
//
// 行分组语义（官方 getCalcRows）：
//   - span 累计达到 column 即换行；超出时截断到本行剩余列；
//   - Filled（span='filled'）把当前 item 压入后立即断行；
//   - 行尾未满时**最后一个 item 拉伸补满**（官方把剩余 span 加给末项）。
//
// 列宽求解仅在带边框形态使用（官方 table-layout:auto）；无边框是
// table-layout:fixed 等列。CSS 2.1 语义：非跨列单元取该列 max；跨列
// 单元的需求（min/max）在其覆盖列上均摊差额；整体在 min 与 max 之间
// 按目标宽线性插值（Σmax 不足则按 max 比例分配剩余）。

import "sort"

// descSpanItem 是行分组产物：原 item 下标与生效 span（1..column）。
type descSpanItem struct {
	Index int
	Span  int
}

// descGroupRows 把 items 分组为若干行（每行 span 总和 = cols）。
func descGroupRows(items []DescriptionItem, cols int) [][]descSpanItem {
	if cols < 1 {
		cols = 1
	}
	var rows [][]descSpanItem
	var row []descSpanItem
	count := 0
	flush := func() {
		if len(row) > 0 {
			rows = append(rows, row)
		}
		row = nil
		count = 0
	}
	for i := range items {
		it := &items[i]
		if it.Filled {
			row = append(row, descSpanItem{Index: i, Span: 1})
			flush()
			continue
		}
		span := it.Span
		if span < 1 {
			span = 1
		}
		rest := cols - count
		count += span
		if count >= cols {
			if count > cols {
				span = rest // 行尾截断（官方同语义，usage 告警在 wg 略去）
			}
			row = append(row, descSpanItem{Index: i, Span: span})
			flush()
			continue
		}
		row = append(row, descSpanItem{Index: i, Span: span})
	}
	flush()
	// 行尾拉伸：官方对每个未满行把剩余列加给末项。
	for _, r := range rows {
		total := 0
		for _, s := range r {
			total += s.Span
		}
		if total < cols {
			r[len(r)-1].Span += cols - total
		}
	}
	return rows
}

// descColCell 是一个参与列宽求解的单元格（网格列坐标）。
type descColCell struct {
	Start int
	Span  int
	Min   float32
	Max   float32
}

// descSolveColumns 求解 m 列宽度，Σ 结果 = target。
// m<=0 或 target<=0 时返回 m 个 0。
func descSolveColumns(m int, cells []descColCell, target float32) []float32 {
	out := make([]float32, m)
	if m <= 0 || target <= 0 {
		return out
	}
	colMin := make([]float32, m)
	colMax := make([]float32, m)
	var spans []descColCell
	for _, c := range cells {
		if c.Span < 1 {
			c.Span = 1
		}
		if c.Start < 0 {
			c.Start = 0
		}
		if c.Start+c.Span > m {
			c.Span = m - c.Start
		}
		if c.Span <= 0 || c.Min < 0 || c.Max < c.Min {
			continue
		}
		if c.Span == 1 {
			if c.Min > colMin[c.Start] {
				colMin[c.Start] = c.Min
			}
			if c.Max > colMax[c.Start] {
				colMax[c.Start] = c.Max
			}
			continue
		}
		spans = append(spans, c)
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].Span < spans[j].Span })
	distribute := func(cols []float32, c descColCell, need float32) {
		var sum float32
		for k := 0; k < c.Span; k++ {
			sum += cols[c.Start+k]
		}
		if need <= sum {
			return
		}
		add := (need - sum) / float32(c.Span)
		for k := 0; k < c.Span; k++ {
			cols[c.Start+k] += add
		}
	}
	for _, c := range spans {
		distribute(colMin, c, c.Min)
	}
	for _, c := range spans {
		distribute(colMax, c, c.Max)
	}
	var sumMin, sumMax float32
	for i := 0; i < m; i++ {
		if colMax[i] < colMin[i] {
			colMax[i] = colMin[i]
		}
		sumMin += colMin[i]
		sumMax += colMax[i]
	}
	switch {
	case sumMax <= 0:
		w := target / float32(m)
		for i := range out {
			out[i] = w
		}
	case sumMax <= target:
		// 需求不足：剩余按 max 比例分配（全 0 时等分）。
		extra := target - sumMax
		for i := 0; i < m; i++ {
			out[i] = colMax[i] + extra*colMax[i]/sumMax
		}
	case sumMin >= target:
		// 不可断内容已超宽：按 min 比例收（内容溢出裁剪，浏览器
		// 允许表格撑破容器；wg 以容器宽为准）。
		for i := 0; i < m; i++ {
			out[i] = colMin[i] * target / sumMin
		}
	default:
		f := (target - sumMin) / (sumMax - sumMin)
		for i := 0; i < m; i++ {
			out[i] = colMin[i] + (colMax[i]-colMin[i])*f
		}
	}
	// 消除浮点漂移：末列吃差。
	var sum float32
	for i := 0; i < m; i++ {
		sum += out[i]
	}
	out[m-1] += target - sum
	return out
}
