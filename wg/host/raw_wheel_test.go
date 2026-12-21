package host

// 滚轮归一化：纵向与横向各自映射到 WheelEvent.Delta；一格 120 = 48 DIP，
// 方向遵循"正值=内容上移/左移"（GTK/Qt delta 语义）。
import (
	"testing"

	"github.com/energye/lcl/wg/input"
)

func TestNormalizerWheelAxes(t *testing.T) {
	n := NewNormalizer(NewDPI(1))
	evs := n.Normalize(RawEvent{Kind: RawMove, X: 10, Y: 10})
	if len(evs) == 0 {
		t.Fatal("move 无事件")
	}
	evs = n.Normalize(RawEvent{Kind: RawWheel, X: 10, Y: 10, Wheel: 120})
	if len(evs) == 0 {
		t.Fatal("wheel 无事件")
	}
	we, ok := evs[len(evs)-1].(*input.WheelEvent)
	if !ok {
		t.Fatalf("事件类型=%T", evs[len(evs)-1])
	}
	if we.Delta.Y != -48 || we.Delta.X != 0 {
		t.Fatalf("纵向 delta=%v", we.Delta)
	}
	evs = n.Normalize(RawEvent{Kind: RawWheel, X: 10, Y: 10, WheelX: 120})
	we, ok = evs[len(evs)-1].(*input.WheelEvent)
	if !ok {
		t.Fatalf("横向事件类型=%T", evs[len(evs)-1])
	}
	if we.Delta.X != -48 || we.Delta.Y != 0 {
		t.Fatalf("横向 delta=%v", we.Delta)
	}
}
