package textinput

import "testing"

// TestSuppressQueue 提交结果抑制队列：按序消费、错位作废、清理。
func TestSuppressQueue(t *testing.T) {
	var q SuppressQueue
	q.Arm("你好a")
	if !q.Take('你') || !q.Take('好') || !q.Take('a') {
		t.Fatal("按序消费失败")
	}
	if q.Take('x') {
		t.Fatal("空队列不应消费")
	}
	q.Arm("abc")
	if q.Take('x') {
		t.Fatal("错位应返回 false")
	}
	if q.Len() != 0 {
		t.Fatal("错位后应作废")
	}
	q.Arm("abc")
	q.Clear()
	if q.Len() != 0 || q.Take('a') {
		t.Fatal("Clear 未生效")
	}
	// 增补平面：两个码元。
	q.Arm("𝄞")
	if !q.Take(0xD834) || !q.Take(0xDD1E) {
		t.Fatal("代理对消费失败")
	}
}
