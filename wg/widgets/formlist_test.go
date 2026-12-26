package widgets

import "testing"

// TestFormListAddRemove 动态行：Add/Remove/RemoveMany/Move/稳定 Key/字段键命名。
func TestFormListAddRemove(t *testing.T) {
	l := NewFormList("contacts", "name", "phone")
	if l.Len() != 0 {
		t.Fatalf("初始行数=%d，want 0", l.Len())
	}

	l.Add()
	l.Add()
	l.Add()
	if l.Len() != 3 {
		t.Fatalf("Add 后行数=%d，want 3", l.Len())
	}

	l.Remove(1)
	if l.Len() != 2 {
		t.Fatalf("Remove(1) 后行数=%d，want 2", l.Len())
	}
	l.Remove(99)
	l.Remove(-1)
	if l.Len() != 2 {
		t.Fatalf("越界 Remove 后行数=%d，want 2", l.Len())
	}

	if got := l.fieldKey(0, "name"); got != "contacts[0].name" {
		t.Fatalf("fieldKey=%q，want contacts[0].name", got)
	}
	if got := l.fieldKey(1, "phone"); got != "contacts[1].phone" {
		t.Fatalf("fieldKey=%q，want contacts[1].phone", got)
	}

	l.Rows[0].Values["name"] = "张三"
	l.Rows[0].Values["phone"] = "123"
	l.Rows[1].Values["name"] = "李四"
	vals := l.Values()
	if vals["contacts[0].name"] != "张三" || vals["contacts[0].phone"] != "123" {
		t.Fatalf("行 0 值=%v", vals)
	}
	if vals["contacts[1].name"] != "李四" {
		t.Fatalf("行 1 值=%v", vals)
	}

	// 稳定 Key + Move。
	k0, k1 := l.Rows[0].Key, l.Rows[1].Key
	l.Move(0, 1)
	if l.Rows[0].Key != k1 || l.Rows[1].Key != k0 {
		t.Fatalf("Move 后 key=%d,%d want %d,%d", l.Rows[0].Key, l.Rows[1].Key, k1, k0)
	}
	if got := l.Values()["contacts[0].name"]; got != "李四" {
		t.Fatalf("Move 后值未重排键: %v", l.Values())
	}

	// RemoveMany。
	l.Add()
	l.RemoveMany(0, 2)
	if l.Len() != 1 {
		t.Fatalf("RemoveMany 后行数=%d，want 1", l.Len())
	}

	// InitialValue。
	l2 := NewFormList("users", "name")
	l2.InitialValue = []map[string]any{{"name": "a"}, {"name": "b"}}
	if n := l2.Build(dataCtx()); n == nil {
		t.Fatal("FormList 构建失败")
	}
	if l2.Len() != 2 {
		t.Fatalf("InitialValue 行数=%d，want 2", l2.Len())
	}
}
