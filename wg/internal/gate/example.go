package gate

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// ReportModeFull 是全量门禁（build/跨编译/vet/test/diag/全探针/全审计）。
	ReportModeFull = "full"
	// ReportModeExample 是受路径约束的单示例门禁（仅单个非共享 examples/<id>）。
	ReportModeExample = "example"
)

var sharedExampleDirs = map[string]bool{
	"doc":      true,
	"internal": true,
	"gates":    true,
}

func validateReportMode(mode string) error {
	switch mode {
	case "", ReportModeFull, ReportModeExample:
		return nil
	default:
		return fmt.Errorf("未知门禁模式 %q", mode)
	}
}

func validExampleID(id string) error {
	if id == "" {
		return fmt.Errorf("示例 ID 不能为空")
	}
	if id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("非法示例 ID %q", id)
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return fmt.Errorf("非法示例 ID %q（仅允许小写字母、数字、-、_）", id)
	}
	if sharedExampleDirs[id] {
		return fmt.Errorf("共享示例目录 wg/examples/%s/ 不允许单示例门禁；请跑全量门禁", id)
	}
	return nil
}

// InferExampleScope 从改动文件推断唯一叶子示例 ID（auto 模式）。
// 只看非任务文件；允许 examples/README.md 伴随修改；共享目录/跨示例/其它路径报错。
func InferExampleScope(root string, files []string) (string, error) {
	ids := map[string]bool{}
	for _, f := range WithoutTaskFiles(files) {
		if f == "wg/examples/README.md" {
			continue
		}
		if !strings.HasPrefix(f, "wg/examples/") {
			return "", fmt.Errorf("存在非示例改动 %s；必须跑全量门禁", f)
		}
		rest := strings.TrimPrefix(f, "wg/examples/")
		slash := strings.IndexByte(rest, '/')
		if slash <= 0 {
			return "", fmt.Errorf("示例目录外文件 %s；必须跑全量门禁", f)
		}
		id := rest[:slash]
		if err := validExampleID(id); err != nil {
			return "", err
		}
		ids[id] = true
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("没有可推断的示例改动")
	}
	if len(ids) > 1 {
		names := make([]string, 0, len(ids))
		for id := range ids {
			names = append(names, id)
		}
		sort.Strings(names)
		return "", fmt.Errorf("改动跨多个示例（%s）；必须跑全量门禁", strings.Join(names, ", "))
	}
	for id := range ids {
		return id, nil
	}
	return "", fmt.Errorf("没有可推断的示例改动")
}

// ValidateExampleScope 校验当前改动是否严格属于单个非共享示例。
func ValidateExampleScope(root, exampleID string, files []string) error {
	if err := validExampleID(exampleID); err != nil {
		return err
	}
	mainPath := filepath.Join(root, "wg", "examples", exampleID, "main.go")
	if _, err := os.Stat(mainPath); err != nil {
		return fmt.Errorf("示例 wg/examples/%s/main.go 不存在: %w", exampleID, err)
	}
	saw := false
	prefix := "wg/examples/" + exampleID + "/"
	for _, f := range WithoutTaskFiles(files) {
		if strings.HasPrefix(f, prefix) {
			saw = true
			continue
		}
		if f == "wg/examples/README.md" {
			continue
		}
		return fmt.Errorf("改动超出示例 %s 范围：%s；共享/组件/多示例改动必须跑全量门禁", exampleID, f)
	}
	if !saw {
		return fmt.Errorf("示例 %s 没有改动文件", exampleID)
	}
	return nil
}

func requiredExampleStepIDs(exampleID string) []string {
	return []string{
		"example:build",
		"example:vet",
		"example:test",
		"example:selfcheck",
		"audit:" + exampleID,
	}
}

// RunExample 执行受路径约束的单示例门禁：仅编译/测试/自检/审计该示例，
// 不跑全量 diag/全探针/其它窗口审计。失败或路径越界时拒绝写报告。
func RunExample(ctx context.Context, root, tree, exampleID string, opts Options) (*Report, error) {
	if opts.ReportDir == "" {
		opts.ReportDir = defaultOptions().ReportDir
	}
	if opts.ProbeFile == "" {
		opts.ProbeFile = defaultOptions().ProbeFile
	}
	if opts.DefaultTimeout <= 0 {
		opts.DefaultTimeout = defaultOptions().DefaultTimeout
	}
	if opts.AuditTimeout <= 0 {
		opts.AuditTimeout = defaultOptions().AuditTimeout
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}
	if err := EnsureStaged(root); err != nil {
		return nil, err
	}
	if tree == "" {
		var err error
		tree, err = StagedTree(root)
		if err != nil {
			return nil, err
		}
	}
	files, err := ChangedFiles(root, tree)
	if err != nil {
		return nil, err
	}
	if exampleID == "auto" {
		exampleID, err = InferExampleScope(root, files)
		if err != nil {
			return nil, err
		}
	}
	if err := ValidateExampleScope(root, exampleID, files); err != nil {
		return nil, err
	}

	head, _ := HeadTree(root)
	report := &Report{
		Version:      ReportVersion,
		TreeHash:     tree,
		Mode:         ReportModeExample,
		Example:      exampleID,
		BaseHEAD:     head,
		StartedAt:    time.Now(),
		ChangedFiles: files,
		Audits:       AuditSummary{Expected: 1},
	}
	logDir := filepath.Join(opts.ReportDir, "logs", tree)
	if !filepath.IsAbs(logDir) {
		logDir = filepath.Join(root, logDir)
	}
	tempDir, err := os.MkdirTemp("", "wg-example-gate-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	binDir := filepath.Join(tempDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return nil, err
	}
	bin := filepath.Join(binDir, exeName(exampleID))
	pkg := "./wg/examples/" + exampleID

	run := func(spec StepSpec) Step {
		fmt.Fprintf(opts.Stdout, "[wg-gate] RUN %s\n", spec.ID)
		step := runStep(ctx, root, logDir, opts.Stdout, opts.Stderr, spec, opts.DefaultTimeout)
		fmt.Fprintf(opts.Stdout, "[wg-gate] %s %s (%dms)\n", step.Status, spec.ID, step.DurationMS)
		report.Steps = append(report.Steps, step)
		return step
	}
	buildStep := run(StepSpec{
		ID:      "example:build",
		Args:    []string{"go", "build", "-buildvcs=false", "-o", bin, pkg},
		Timeout: 10 * time.Minute,
	})
	run(StepSpec{
		ID:      "example:vet",
		Args:    []string{"go", "vet", pkg},
		Timeout: 5 * time.Minute,
	})
	run(StepSpec{
		ID:      "example:test",
		Args:    []string{"go", "test", "-count=1", pkg},
		Timeout: 10 * time.Minute,
	})
	if buildStep.Status == StatusPass {
		run(StepSpec{
			ID:      "example:selfcheck",
			Args:    []string{bin, "--selfcheck"},
			Timeout: opts.AuditTimeout,
		})
		fmt.Fprintf(opts.Stdout, "[wg-gate] RUN audit:%s\n", exampleID)
		auditStep, _ := runAudit(ctx, root, bin, exampleID, logDir, opts.Stdout, opts.Stderr, opts.AuditTimeout, false)
		fmt.Fprintf(opts.Stdout, "[wg-gate] %s audit:%s (%dms)\n", auditStep.Status, exampleID, auditStep.DurationMS)
		report.Steps = append(report.Steps, auditStep)
		switch auditStep.Status {
		case StatusPass:
			report.Audits.Passed++
		case StatusTimeout:
			report.Audits.TimedOut++
		default:
			report.Audits.Failed++
		}
	} else {
		report.Steps = append(report.Steps,
			Step{ID: "example:selfcheck", Status: StatusFail, Detail: "build 失败，未执行"},
			Step{ID: "audit:" + exampleID, Status: StatusFail, Detail: "build 失败，未执行"},
		)
		report.Audits.Failed++
	}
	report.FinishedAt = time.Now()
	if allPass(report.Steps) && report.Audits.Expected == 1 && report.Audits.Passed == 1 &&
		report.Audits.Failed == 0 && report.Audits.TimedOut == 0 {
		report.Status = StatusPass
	} else {
		report.Status = StatusFail
	}
	if err := WriteReport(root, opts.ReportDir, report); err != nil {
		return report, err
	}
	return report, nil
}

func checkExampleReport(root string, files []string, report *Report, opts Options) error {
	if err := ValidateExampleScope(root, report.Example, files); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, step := range report.Steps {
		if seen[step.ID] {
			return fmt.Errorf("报告包含重复步骤 %s", step.ID)
		}
		seen[step.ID] = true
	}
	missing := make([]string, 0)
	for _, id := range requiredExampleStepIDs(report.Example) {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("示例门禁报告缺少必需步骤: %s", strings.Join(missing, ", "))
	}
	if report.Audits.Expected != 1 || report.Audits.Passed != 1 ||
		report.Audits.Failed != 0 || report.Audits.TimedOut != 0 {
		return fmt.Errorf("示例门禁审计汇总不完整: expected=%d passed=%d failed=%d timeout=%d",
			report.Audits.Expected, report.Audits.Passed, report.Audits.Failed, report.Audits.TimedOut)
	}
	if report.AuditsDark.Expected != 0 || report.AuditsDark.Passed != 0 ||
		report.AuditsDark.Failed != 0 || report.AuditsDark.TimedOut != 0 {
		return fmt.Errorf("示例门禁不应包含暗色抽样审计步骤")
	}
	cfg, err := LoadProbeConfig(root, opts.ProbeFile)
	if err != nil {
		return err
	}
	if len(MissingProbeCoverage(cfg, files)) > 0 {
		return fmt.Errorf("示例门禁范围内存在未注册 §6A 性能探针的改动")
	}
	return nil
}
