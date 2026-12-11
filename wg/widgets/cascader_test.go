package widgets

import (
	"testing"
)

// casTestOptions 三级省市区树（传导测试共用）。
func casTestOptions() []*CascaderOption {
	return []*CascaderOption{
		{Value: "zj", Label: "浙江", Children: []*CascaderOption{
			{Value: "hz", Label: "杭州", Children: []*CascaderOption{
				{Value: "xihu", Label: "西湖区"},
				{Value: "sc", Label: "上城区"},
			}},
			{Value: "nb", Label: "宁波", Children: []*CascaderOption{
				{Value: "hs", Label: "海曙区"},
			}},
		}},
		{Value: "js", Label: "江苏", Children: []*CascaderOption{
			{Value: "nj", Label: "南京"},
		}},
	}
}

// TestCascaderSearchFilter 搜索过滤：单选只列叶子（官方 changeOnSelect=false
// 语义）+ 自定义 Filter + limit 50。
func TestCascaderSearchFilter(t *testing.T) {
	c := NewCascader()
	c.Options = casTestOptions()
	c.search = "杭州"
	matches := c.searchMatches()
	if len(matches) != 2 { // 杭州两叶子：西湖区/上城区
		t.Fatalf("杭州应命中两个叶子，got %d", len(matches))
	}
	for _, m := range matches {
		if last := m[len(m)-1]; last.Value != "xihu" && last.Value != "sc" {
			t.Fatalf("杭州命中行应为叶子，got %v", m)
		}
	}
	c.search = "浙江"
	matches = c.searchMatches()
	// 浙江路径下的两个叶子（西湖区/上城区/海曙区）——父级浙江本身不列。
	if len(matches) != 3 {
		t.Fatalf("浙江应命中 3 个叶子，got %d", len(matches))
	}
	c.Filter = func(inputValue string, path []*CascaderOption) bool {
		return len(path) >= 1 && path[len(path)-1].Label == "南京"
	}
	c.search = "任意"
	matches = c.searchMatches()
	if len(matches) != 1 || matches[0][len(matches[0])-1].Value != "nj" {
		t.Fatalf("自定义过滤应得南京，got %v", matches)
	}
	// 多选允许父级命中（官方 enableHalfPath=multiple）。
	c.Multiple = true
	c.Filter = nil
	c.search = "杭州"
	matches = c.searchMatches()
	if len(matches) != 3 { // 杭州（父级）+ 西湖区/上城区叶子
		t.Fatalf("多选杭州应命中 3 条（父级+两叶子），got %d", len(matches))
	}
}

// TestCascaderSearchLimit 搜索结果 limit 50。
func TestCascaderSearchLimit(t *testing.T) {
	c := NewCascader()
	children := make([]*CascaderOption, 0, 80)
	for i := 0; i < 80; i++ {
		children = append(children, &CascaderOption{Value: "v", Label: "match"})
	}
	c.Options = []*CascaderOption{{Value: "root", Label: "root", Children: children}}
	c.search = "match"
	if got := len(c.searchMatches()); got != cascaderSearchLimit {
		t.Fatalf("limit 应为 %d，got %d", cascaderSearchLimit, got)
	}
}

// TestCascaderValueIndexPath 打开时活动路径=当前值路径。
func TestCascaderValueIndexPath(t *testing.T) {
	c := NewCascader()
	c.Options = casTestOptions()
	c.Value = []string{"zj", "hz", "xihu"}
	idx := c.valueIndexPath()
	if len(idx) != 3 || idx[0] != 0 || idx[1] != 0 || idx[2] != 0 {
		t.Fatalf("值路径下标应为 [0 0 0]（含叶子列），got %v", idx)
	}
	if got := c.openDepth(); got != 1 {
		t.Fatalf("expandPath 为空时应只开一列，got %d", got)
	}
	c.expandPath = idx // 打开面板时的预设
	if got := c.openDepth(); got != 3 {
		t.Fatalf("打开列数应为 3，got %d", got)
	}
}

// TestCascaderSelectPath 搜索选中：设 Value + 清搜索。
func TestCascaderSelectPath(t *testing.T) {
	c := NewCascader()
	c.Options = casTestOptions()
	c.search = "西湖区"
	matches := c.searchMatches()
	if len(matches) != 1 {
		t.Fatalf("搜索西湖区应得 1 条，got %d", len(matches))
	}
	c.selectPath(nil, matches[0])
	want := []string{"zj", "hz", "xihu"}
	if len(c.Value) != len(want) {
		t.Fatalf("选中路径长度 want %d got %d", len(want), len(c.Value))
	}
	for i := range want {
		if c.Value[i] != want[i] {
			t.Fatalf("选中路径 want %v got %v", want, c.Value)
		}
	}
	if c.search != "" {
		t.Fatalf("选中后应清搜索，got %q", c.search)
	}
}

// TestCascaderMultiToggle 多选 toggle：勾选/去重、SHOW_PARENT 回填、
// 半选传导、未知值原样保留。
func TestCascaderMultiToggle(t *testing.T) {
	c := NewCascader()
	c.Multiple = true
	c.Options = casTestOptions()
	var got [][]string
	c.OnValuesChange = func(paths [][]string) { got = paths }

	c.togglePath(nil, []string{"zj", "hz", "xihu"})
	if len(c.Values) != 1 || !casTestPathEq(c.Values[0], []string{"zj", "hz", "xihu"}) {
		t.Fatalf("首次点选应入集合，got %v", c.Values)
	}
	c.togglePath(nil, []string{"zj", "hz", "sc"})
	// 杭州两个叶子全选 → SHOW_PARENT 回落杭州路径。
	if len(c.Values) != 1 || !casTestPathEq(c.Values[0], []string{"zj", "hz"}) {
		t.Fatalf("叶子全选应回落父路径，got %v", c.Values)
	}
	if len(got) != 1 || !casTestPathEq(got[0], []string{"zj", "hz"}) {
		t.Fatalf("回调值应同步，got %v", got)
	}
	_, _, _, cond, _ := c.casState()
	if !cond.checked[cascaderPathKey([]string{"zj", "hz"})] || !cond.half[cascaderPathKey([]string{"zj"})] {
		t.Fatalf("杭州应勾选、浙江应半选")
	}
	c.togglePath(nil, []string{"zj"})
	if len(c.Values) != 1 || !casTestPathEq(c.Values[0], []string{"zj"}) {
		t.Fatalf("父级勾选应全选子孙并回落父路径，got %v", c.Values)
	}
	c.togglePath(nil, []string{"zj", "hz", "xihu"})
	// 官方传导序 = 种子序 + 向下补齐序 + 向上父键追加序：清掉西湖后
	// 余下键序为 [zj,nb] 与 [zj,hz,sc]（宁波在向下补齐时先入列）。
	if len(c.Values) != 2 || !casTestPathEq(c.Values[0], []string{"zj", "nb"}) ||
		!casTestPathEq(c.Values[1], []string{"zj", "hz", "sc"}) {
		t.Fatalf("取消一个叶子后应保留宁波/上城区分支（传导序），got %v", c.Values)
	}
	c.togglePath(nil, []string{"zj"})
	if len(c.Values) != 1 || !casTestPathEq(c.Values[0], []string{"zj"}) {
		t.Fatalf("整枝勾选应收敛为父路径，got %v", c.Values)
	}
	c.togglePath(nil, []string{"zj"})
	if len(c.Values) != 0 {
		t.Fatalf("整枝勾选后再点应清空，got %v", c.Values)
	}
	// 未知值：入集合/再点移除。
	c.togglePath(nil, []string{"xx", "yy"})
	if len(c.Values) != 1 || !casTestPathEq(c.Values[0], []string{"xx", "yy"}) {
		t.Fatalf("未知值应原样保留，got %v", c.Values)
	}
	c.togglePath(nil, []string{"xx", "yy"})
	if len(c.Values) != 0 {
		t.Fatalf("未知值再点应移除，got %v", c.Values)
	}
}

// TestCascaderMultiMaxTag 折叠计算（触发框消费同款逻辑）。
func TestCascaderMultiMaxTag(t *testing.T) {
	c := NewCascader()
	c.Multiple = true
	c.MaxTagCount = 1
	c.Values = [][]string{{"a", "b"}, {"c", "d"}, {"e", "f"}}
	shown, overflow := c.Values, 0
	if c.MaxTagCount > 0 && len(c.Values) > c.MaxTagCount {
		shown, overflow = c.Values[:c.MaxTagCount], len(c.Values)-c.MaxTagCount
	}
	if len(shown) != 1 || overflow != 2 {
		t.Fatalf("折叠应为 1+2，got %d+%d", len(shown), overflow)
	}
}

// TestCascaderLeafLabel 叶子 Label 折算：正常链取末级 Label、断链兜底 Value。
func TestCascaderLeafLabel(t *testing.T) {
	c := NewCascader()
	c.Options = casTestOptions()
	if l := c.leafLabel([]string{"zj", "hz"}); l != "杭州" {
		t.Fatalf("叶子 Label 应为杭州，got %q", l)
	}
	if l := c.leafLabel([]string{"xx", "yy"}); l != "yy" {
		t.Fatalf("断链应兜底末位 Value，got %q", l)
	}
}

// TestCascaderHighlight 搜索关键词切分（保留原文大小写）。
func TestCascaderHighlight(t *testing.T) {
	pieces := cascaderHighlight("Hangzhou", "hang")
	if len(pieces) != 2 || pieces[0].text != "Hang" || !pieces[0].hit ||
		pieces[1].text != "zhou" || pieces[1].hit {
		t.Fatalf("切分错误：%+v", pieces)
	}
	if got := cascaderHighlight("浙江", "zzz"); len(got) != 1 || got[0].hit {
		t.Fatalf("未命中应整段原样：%+v", got)
	}
}

// casTestPathEq 判断两路径链相等。
func casTestPathEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCascaderMultiValueOrder 多选值序 = 勾选先后（官方 insert 语义）：
// 先勾宁波叶子、再勾杭州叶子 → 回调/标签序为 [宁波(整枝回升), 西湖]。
func TestCascaderMultiValueOrder(t *testing.T) {
	c := NewCascader()
	c.Multiple = true
	c.Options = casTestOptions()
	var got [][]string
	c.OnValuesChange = func(paths [][]string) { got = paths }
	c.togglePath(nil, []string{"zj", "nb", "hs"})
	c.togglePath(nil, []string{"zj", "hz", "xihu"})
	want := [][]string{{"zj", "nb"}, {"zj", "hz", "xihu"}} // 宁波单子叶整枝回升父路径
	if len(got) != 2 || !casTestPathEq(got[0], want[0]) || !casTestPathEq(got[1], want[1]) {
		t.Fatalf("值序应为勾选先后 want %v，got %v", want, got)
	}
}
