package gate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeGateTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInferAndValidateExampleScope(t *testing.T) {
	root := t.TempDir()
	writeGateTestFile(t, root, "wg/examples/demo/main.go", "package main\n")

	files := []string{
		"wg/examples/demo/main.go",
		"wg/examples/README.md",
		"wg/tasks/x/task.json",
	}
	id, err := InferExampleScope(root, files)
	if err != nil || id != "demo" {
		t.Fatalf("infer=%q err=%v, want demo", id, err)
	}
	if err := ValidateExampleScope(root, "demo", files); err != nil {
		t.Fatalf("validate demo: %v", err)
	}

	for _, bad := range []struct {
		name  string
		files []string
		want  string
	}{
		{"sharedDoc", []string{"wg/examples/doc/page.go"}, "共享示例目录"},
		{"sharedInternal", []string{"wg/examples/internal/launcher/x.go"}, "共享示例目录"},
		{"widgets", []string{"wg/widgets/flex.go"}, "非示例改动"},
		{"multi", []string{"wg/examples/demo/main.go", "wg/examples/other/main.go"}, "跨多个示例"},
		{"noExample", []string{"wg/examples/README.md", "wg/tasks/x/task.json"}, "没有可推断"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			if _, err := InferExampleScope(root, bad.files); err == nil || !strings.Contains(err.Error(), bad.want) {
				t.Fatalf("err=%v, want %q", err, bad.want)
			}
		})
	}

	if err := ValidateExampleScope(root, "../demo", files); err == nil {
		t.Fatal("非法路径应拒绝")
	}
	if err := ValidateExampleScope(root, "missing", []string{"wg/examples/missing/main.go"}); err == nil {
		t.Fatal("缺少 main.go 应拒绝")
	}
	if err := ValidateExampleScope(root, "demo", []string{"wg/examples/README.md", "wg/tasks/x/task.json"}); err == nil {
		t.Fatal("没有本示例改动应拒绝")
	}
	if err := ValidateExampleScope(root, "demo", append(append([]string(nil), files...), "wg/widgets/flex.go")); err == nil || !strings.Contains(err.Error(), "超出示例") {
		t.Fatalf("范围外改动应拒绝: %v", err)
	}
}

func scopedExampleReport(tree, id string, audits AuditSummary) *Report {
	steps := []Step{
		{ID: "example:build", Status: StatusPass},
		{ID: "example:vet", Status: StatusPass},
		{ID: "example:test", Status: StatusPass},
		{ID: "example:selfcheck", Status: StatusPass},
		{ID: "audit:" + id, Status: StatusPass},
	}
	return &Report{
		Version:      ReportVersion,
		TreeHash:     tree,
		Mode:         ReportModeExample,
		Example:      id,
		Status:       StatusPass,
		ChangedFiles: []string{"wg/examples/" + id + "/main.go"},
		Audits:       audits,
		Steps:        steps,
	}
}

func TestCheckScopedExampleReport(t *testing.T) {
	root := newGitRepo(t)
	writeGateTestFile(t, root, "wg/examples/demo/main.go", "package main\n\nfunc main() {}\n")
	writeGateTestFile(t, root, "probes.json", `{"version":1,"requireProbeFor":["wg/widgets/"],"probes":[]}`)
	gitOutputForTest(t, root, "add", "wg/examples/demo/main.go", "probes.json")
	gitOutputForTest(t, root, "-c", "user.name=wg-gate", "-c", "user.email=wg-gate@example.invalid", "commit", "-m", "base")

	writeGateTestFile(t, root, "wg/examples/demo/main.go", "package main\n\nfunc main() { println(\"v2\") }\n")
	gitOutputForTest(t, root, "add", "wg/examples/demo/main.go")
	tree := gitOutputForTest(t, root, "write-tree")
	opts := Options{ReportDir: "reports", ProbeFile: "probes.json"}

	good := scopedExampleReport(tree, "demo", AuditSummary{Expected: 1, Passed: 1})
	if err := WriteReport(root, opts.ReportDir, good); err != nil {
		t.Fatal(err)
	}
	if err := Check(root, tree, opts); err != nil {
		t.Fatalf("合法示例报告应通过: %v", err)
	}

	missing := scopedExampleReport(tree, "demo", AuditSummary{Expected: 1, Passed: 1})
	missing.Steps = missing.Steps[:4] // 去掉 audit:demo
	if err := WriteReport(root, opts.ReportDir, missing); err != nil {
		t.Fatal(err)
	}
	if err := Check(root, tree, opts); err == nil || !strings.Contains(err.Error(), "缺少必需步骤") {
		t.Fatalf("缺审计步骤应拒绝: %v", err)
	}

	badAudit := scopedExampleReport(tree, "demo", AuditSummary{Expected: 1, Passed: 0})
	if err := WriteReport(root, opts.ReportDir, badAudit); err != nil {
		t.Fatal(err)
	}
	if err := Check(root, tree, opts); err == nil || !strings.Contains(err.Error(), "审计汇总不完整") {
		t.Fatalf("审计数不符应拒绝: %v", err)
	}

	// 把报告 scope 伪装成 demo，但实际改动包含共享目录：必须拒绝。
	writeGateTestFile(t, root, "wg/examples/doc/page.go", "package doc\n")
	gitOutputForTest(t, root, "add", "wg/examples/doc/page.go")
	tree2 := gitOutputForTest(t, root, "write-tree")
	fake := scopedExampleReport(tree2, "demo", AuditSummary{Expected: 1, Passed: 1})
	fake.ChangedFiles = []string{"wg/examples/demo/main.go", "wg/examples/doc/page.go"}
	if err := WriteReport(root, opts.ReportDir, fake); err != nil {
		t.Fatal(err)
	}
	if err := Check(root, tree2, opts); err == nil || !strings.Contains(err.Error(), "超出示例") {
		t.Fatalf("共享目录改动应拒绝: %v", err)
	}
}

func TestRunExampleEndToEndAuto(t *testing.T) {
	root := newGitRepo(t)
	writeGateTestFile(t, root, "go.mod", "module exampletest\n\ngo 1.20\n")
	writeGateTestFile(t, root, "wg/examples/demo/main.go", "package main\n\nfunc main() {}\n")
	writeGateTestFile(t, root, "probes.json", `{"version":1,"requireProbeFor":["wg/widgets/"],"probes":[]}`)
	gitOutputForTest(t, root, "add", "go.mod", "wg/examples/demo/main.go", "probes.json")
	gitOutputForTest(t, root, "-c", "user.name=wg-gate", "-c", "user.email=wg-gate@example.invalid", "commit", "-m", "base")

	fake := `package main

import (
	"os"
)

func main() {
	for _, a := range os.Args[1:] {
		if a == "--audit" {
			_ = os.MkdirAll(".shots/audit/demo", 0o755)
			_ = os.WriteFile(".shots/audit/demo/report.json", []byte("{\"pages\":1,\"elements\":0,\"failed\":0,\"specFailed\":0}"), 0o644)
		}
	}
}
`
	writeGateTestFile(t, root, "wg/examples/demo/main.go", fake)
	gitOutputForTest(t, root, "add", "wg/examples/demo/main.go")
	tree := gitOutputForTest(t, root, "write-tree")
	opts := Options{ReportDir: "reports", ProbeFile: "probes.json"}
	report, err := RunExample(context.Background(), root, tree, "auto", opts)
	if err != nil {
		t.Fatalf("RunExample: %v", err)
	}
	if report.Status != StatusPass || report.Mode != ReportModeExample || report.Example != "demo" ||
		report.Audits.Expected != 1 || report.Audits.Passed != 1 {
		t.Fatalf("report=%+v", report)
	}
	if err := Check(root, tree, opts); err != nil {
		t.Fatalf("RunExample 报告应通过 Check: %v", err)
	}

	writeGateTestFile(t, root, "wg/widgets/x.go", "package widgets\n")
	gitOutputForTest(t, root, "add", "wg/widgets/x.go")
	tree2 := gitOutputForTest(t, root, "write-tree")
	if _, err := RunExample(context.Background(), root, tree2, "demo", opts); err == nil || !strings.Contains(err.Error(), "超出示例") {
		t.Fatalf("示例范围外改动应被 RunExample 拒绝: %v", err)
	}
}
