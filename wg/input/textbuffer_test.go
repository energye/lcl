package input

import (
	"math/rand"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func refStarts(r []rune) []int32 {
	out := []int32{0}
	for i, ch := range r {
		if ch == '\n' {
			out = append(out, int32(i+1))
		}
	}
	return out
}

func eqStarts(a, b []int32) bool {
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

// TestTextBufferRandomized 用参考实现交叉校验插入/删除与行首索引。
func TestTextBufferRandomized(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []rune("ab\n c中文")
	gen := func(n int) []rune {
		out := make([]rune, n)
		for i := range out {
			out[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return out
	}
	ref := gen(40)
	b := NewTextBuffer(string(ref))
	for step := 0; step < 800; step++ {
		switch rng.Intn(2) {
		case 0:
			off := rng.Intn(len(ref) + 1)
			ins := gen(rng.Intn(5))
			b.Insert(int32(off), ins)
			ref = append(ref[:off], append(ins, ref[off:]...)...)
		case 1:
			if len(ref) == 0 {
				continue
			}
			r0 := rng.Intn(len(ref))
			r1 := r0 + rng.Intn(len(ref)-r0+1)
			b.Delete(int32(r0), int32(r1))
			ref = append(ref[:r0], ref[r1:]...)
		}
		if b.String() != string(ref) {
			t.Fatalf("step %d 文本不一致", step)
		}
		if !eqStarts(b.starts, refStarts(ref)) {
			t.Fatalf("step %d 行首索引不一致: %v vs %v", step, b.starts, refStarts(ref))
		}
		// 抽检 LineOf/LineEnd 与参考一致。
		if len(ref) > 0 {
			off := int32(rng.Intn(len(ref) + 1))
			want := int32(0)
			for i, st := range refStarts(ref) {
				if st <= off {
					want = int32(i)
				}
			}
			if got := b.LineOf(off); got != want {
				t.Fatalf("step %d LineOf(%d)=%d want %d", step, off, got, want)
			}
		}
	}
}

func TestTextBufferLineEdges(t *testing.T) {
	b := NewTextBuffer("")
	if b.LineCount() != 1 || b.LineStart(0) != 0 || b.LineEnd(0) != 0 {
		t.Fatalf("空缓冲 行=%d", b.LineCount())
	}
	b.Insert(0, []rune("a\nb"))
	if b.LineCount() != 2 || string(b.LineRunes(0)) != "a" || string(b.LineRunes(1)) != "b" {
		t.Fatalf("两行 行=%d", b.LineCount())
	}
	// 删跨行：a\nb 删 [1,2)（'\n'）→ "ab" 单行。
	b.Delete(1, 2)
	if b.LineCount() != 1 || b.String() != "ab" {
		t.Fatalf("并行后 行=%d text=%q", b.LineCount(), b.String())
	}
	// 行首插入换行：\nab。
	b.Insert(0, []rune{'\n'})
	if b.LineCount() != 2 || b.LineStart(0) != 0 || b.LineStart(1) != 1 {
		t.Fatalf("首行插入换行 %v", b.starts)
	}
	// 末尾换行产生空行。
	b.Insert(b.Len(), []rune{'\n'})
	if b.LineCount() != 3 || b.LineStart(2) != b.Len() {
		t.Fatalf("尾随换行 %v len=%d", b.starts, b.Len())
	}
	// 全删清空。
	b.Delete(0, b.Len())
	if b.LineCount() != 1 || b.Len() != 0 || b.String() != "" {
		t.Fatalf("全删后 行=%d len=%d", b.LineCount(), b.Len())
	}
}

// TestTextBufferLargeDocSanity 10k 行文档的常用操作量级守卫（非门禁探针）：
// 中段插入、连续追加、按行取文本都要在亚毫秒到毫秒级完成。
func TestTextBufferLargeDocSanity(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 10000; i++ {
		sb.WriteString("line-")
		sb.WriteString(strings.Repeat("x", 8))
		sb.WriteString("\n")
	}
	b := NewTextBuffer(sb.String())
	if b.LineCount() != 10001 { // 尾随 '\n' 产生最后一空行
		t.Fatalf("行数 %d", b.LineCount())
	}
	mid := b.Len() / 2
	line := b.LineOf(mid)

	begin := time.Now()
	for i := 0; i < 500; i++ { // 中段连续插字（gap 已在附近，应为 O(1) 均摊）
		b.Insert(mid+int32(i), []rune{'z'})
	}
	if d := time.Since(begin); d > 200*time.Millisecond {
		t.Fatalf("500 次中段插入耗时 %v", d)
	}
	// 行首索引仍然正确（行数不变）。
	if got := b.LineCount(); got != 10001 {
		t.Fatalf("插入后行数 %d", got)
	}
	begin = time.Now()
	for i := 0; i < 200; i++ {
		_ = b.LineRunes((line + int32(i)) % 10000)
	}
	if d := time.Since(begin); d > 50*time.Millisecond {
		t.Fatalf("200 次取行耗时 %v", d)
	}
}

// TestTextBufferACPIndex 随机编辑下 ACP 行索引与 UTF-16 参考实现交叉校验：
// ACPLen/SliceACP/ACPOfRune/RuneOfACP（含增补平面 2 码元 rune）。
func TestTextBufferACPIndex(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []rune{'a', 'b', '中', '\n', '𝄞'}
	b := NewTextBuffer("")
	ref := []rune{}
	check := func(step int) {
		want := utf16.Encode(ref)
		if got := b.ACPLen(); got != int32(len(want)) {
			t.Fatalf("step %d ACPLen=%d want %d", step, got, len(want))
		}
		for i := 0; i <= len(ref); i++ {
			exp := int32(len(utf16.Encode(ref[:i])))
			if got := b.ACPOfRune(int32(i)); got != exp {
				t.Fatalf("step %d ACPOfRune(%d)=%d want %d", step, i, got, exp)
			}
		}
		for a := 0; a <= len(want); a++ {
			exp := 0
			u := 0
			for exp < len(ref) {
				nx := u + len(utf16.Encode([]rune{ref[exp]}))
				if nx > a {
					break
				}
				u = nx
				exp++
			}
			if got := b.RuneOfACP(int32(a)); got != int32(exp) {
				t.Fatalf("step %d RuneOfACP(%d)=%d want %d", step, a, got, exp)
			}
			if got := b.SliceACP(0, int32(a)); got != string(ref[:exp]) {
				t.Fatalf("step %d SliceACP(0,%d)=%q want %q", step, a, got, string(ref[:exp]))
			}
		}
	}
	for step := 0; step < 300; step++ {
		if len(ref) == 0 || rng.Intn(2) == 0 {
			off := rng.Intn(len(ref) + 1)
			n := rng.Intn(6)
			ins := make([]rune, n)
			for i := range ins {
				ins[i] = alphabet[rng.Intn(len(alphabet))]
			}
			ref = append(ref[:off], append(ins, ref[off:]...)...)
			b.Insert(int32(off), ins)
		} else {
			r0 := rng.Intn(len(ref))
			r1 := r0 + rng.Intn(len(ref)-r0+1)
			ref = append(ref[:r0], ref[r1:]...)
			b.Delete(int32(r0), int32(r1))
		}
		if step%10 == 0 || step == 299 {
			check(step)
		}
	}
}
