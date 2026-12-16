//go:build windows

package windows

import "testing"

// TestClientAreaAnimationEnabled 系统“显示动画”查询可调用且结果稳定
// （SPI_GETCLIENTAREAANIMATION；具体开关值随机器设置，不做值断言）。
func TestClientAreaAnimationEnabled(t *testing.T) {
	a := ClientAreaAnimationEnabled()
	b := ClientAreaAnimationEnabled()
	if a != b {
		t.Fatalf("两次查询不一致：%v vs %v", a, b)
	}
}
