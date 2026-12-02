package textinput_test

import (
	"testing"

	"github.com/energye/lcl/wg/textinput"
)

func TestPoolSharesPerThread(t *testing.T) {
	var p textinput.Pool
	m := textinput.NewFakeMethod()
	s1, err := p.Acquire(1, nil, m)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	s2, err := p.Acquire(1, nil, textinput.NewFakeMethod()) // method 被忽略
	if err != nil || s2 != s1 {
		t.Fatalf("同线程应复用服务: %v %p %p", err, s1, s2)
	}
	p.Release(1)
	if m.Stopped() {
		t.Fatal("仍有引用时不应 Stop")
	}
	p.Release(1)
	if !m.Stopped() {
		t.Fatal("最后一个引用归还后应 Stop")
	}
}

func TestPoolSeparatesThreads(t *testing.T) {
	var p textinput.Pool
	m1 := textinput.NewFakeMethod()
	m2 := textinput.NewFakeMethod()
	a, err := p.Acquire(1, nil, m1)
	if err != nil {
		t.Fatalf("acquire1: %v", err)
	}
	b, err := p.Acquire(2, nil, m2)
	if err != nil {
		t.Fatalf("acquire2: %v", err)
	}
	if a == b {
		t.Fatal("不同线程不应共享服务")
	}
	p.Release(1)
	p.Release(2)
	if !m1.Stopped() || !m2.Stopped() {
		t.Fatal("两个服务都应停止")
	}
}
