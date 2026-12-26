package widgets

import (
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ── Form 校验内核（antd 6.7.5 Rule / validateMessages 直译）──────────

// FormRule 是声明式校验规则（antd Rule 直译）。
//
// 校验顺序：required → type/fields → whitespace → len/min/max → pattern →
// enum → fields/defaultField → validator（首个失败即停；validateFirst=false
// 时多条规则的结果全部收集）。
type FormRule struct {
	// Required 必填（非空）。
	Required bool
	// Whitespace 仅空白算空（配合 Required；type=string 生效）。
	Whitespace bool
	// Len 精确长度/数值（type=string 时为 rune 长度；number 时为数值；
	// array 时为元素数）。
	Len float64
	// Min/Max 最小/最大长度或数值。
	// MinSet/MaxSet 显式标记 0 值边界（Go 零值无法区分 antd 的 min:0/max:0）。
	Min, Max       float64
	MinSet, MaxSet bool
	// Pattern 正则（Go regexp 语法；antd pattern）。
	Pattern string
	// Type 类型校验：string/number/integer/float/boolean/url/email/tel/
	// array/object/enum/date/hex/method/any。
	Type string
	// Enum 枚举值（配合 Type:"enum" 或独立枚举校验）。
	Enum []any
	// Transform 校验前值变换（antd transform）。
	Transform func(value any) any
	// Validator 自定义校验（antd validator 的同步等价；返回空串=通过）。
	// 返回文本会做 ${} 变量替换（与 rc validateRule fillVariableResult 一致）。
	Validator func(rule FormRule, value any) string
	// Message 自定义报错（覆盖模板；支持 ${} 变量）。
	Message string
	// WarningOnly 仅警告不阻塞提交（antd warningOnly）。
	WarningOnly bool
	// DefaultField 数组元素规则（type=array 时逐元素校验）。
	DefaultField *FormRule
	// Fields 对象字段子规则（type=object 时逐字段校验）。
	Fields map[string]FormRule
	// ValidateTrigger 规则级校验时机（必须是字段 validateTrigger 子集）。
	ValidateTrigger []string
	// Dynamic 规则函数形态（antd Rule = RuleObject | (form) => RuleObject）。
	Dynamic func(form *Form) FormRule
}

// isEmptyRule 判断规则是否未配置任何约束。
func (r FormRule) isEmptyRule() bool {
	return !r.Required && !r.Whitespace && r.Len == 0 && r.Min == 0 && r.Max == 0 &&
		r.Pattern == "" && r.Type == "" && len(r.Enum) == 0 && r.Transform == nil &&
		r.Validator == nil && r.Message == "" && r.DefaultField == nil &&
		len(r.Fields) == 0 && r.Dynamic == nil
}

// formDefaultValidateMessages 是 antd 6.7.5 zh_CN locale
// （locale/zh_CN.js Form.defaultValidateMessages）的默认模板。
var formDefaultValidateMessages = map[string]string{
	"default":             "字段验证错误${label}",
	"required":            "请输入${label}",
	"enum":                "${label}必须是其中一个[${enum}]",
	"whitespace":          "${label}不能为空字符",
	"types.string":        "${label}不是一个有效的${type}",
	"types.method":        "${label}不是一个有效的${type}",
	"types.array":         "${label}不是一个有效的${type}",
	"types.object":        "${label}不是一个有效的${type}",
	"types.number":        "${label}不是一个有效的${type}",
	"types.date":          "${label}不是一个有效的${type}",
	"types.boolean":       "${label}不是一个有效的${type}",
	"types.integer":       "${label}不是一个有效的${type}",
	"types.float":         "${label}不是一个有效的${type}",
	"types.regexp":        "${label}不是一个有效的${type}",
	"types.email":         "${label}不是一个有效的${type}",
	"types.tel":           "${label}不是一个有效的${type}",
	"types.url":           "${label}不是一个有效的${type}",
	"types.hex":           "${label}不是一个有效的${type}",
	"string.len":          "${label}须为${len}个字符",
	"string.min":          "${label}最少${min}个字符",
	"string.max":          "${label}最多${max}个字符",
	"string.range":        "${label}须在${min}-${max}字符之间",
	"number.len":          "${label}必须等于${len}",
	"number.min":          "${label}最小值为${min}",
	"number.max":          "${label}最大值为${max}",
	"number.range":        "${label}须在${min}-${max}之间",
	"array.len":           "须为${len}个${label}",
	"array.min":           "最少${min}个${label}",
	"array.max":           "最多${max}个${label}",
	"array.range":         "${label}数量须在${min}-${max}之间",
	"pattern.mismatch":    "${label}与模式不匹配${pattern}",
	"date.format":         "${label}日期格式无效",
	"date.parse":          "${label}不能转换为日期",
	"date.invalid":        "${label}是一个无效日期",
}

// ── Name path（antd NamePath 的 Go 字符串路径形态）────────────────────

// formNamePath 解析字段名路径：`users[0].name` / `users.0.name` /
// `user.name`。数字段转为 int，其余保留 string。
func formNamePath(name string) []any {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	var out []any
	var cur strings.Builder
	flush := func() {
		s := cur.String()
		cur.Reset()
		if s == "" {
			return
		}
		if n, err := strconv.Atoi(s); err == nil && (len(out) > 0) {
			out = append(out, n)
			return
		}
		out = append(out, s)
	}
	for i := 0; i < len(name); i++ {
		switch name[i] {
		case '.':
			flush()
		case '[':
			flush()
			j := strings.IndexByte(name[i:], ']')
			if j < 0 {
				cur.WriteByte(name[i])
				continue
			}
			idx := strings.TrimSpace(name[i+1 : i+j])
			if n, err := strconv.Atoi(idx); err == nil {
				out = append(out, n)
			} else if idx != "" {
				out = append(out, idx)
			}
			i += j
		default:
			cur.WriteByte(name[i])
		}
	}
	flush()
	return out
}

// canonFormName 归一化字段名为方括号规范键（`users[0].name`）。
func canonFormName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	path := formNamePath(name)
	if len(path) == 0 {
		return name
	}
	var b strings.Builder
	for i, seg := range path {
		switch v := seg.(type) {
		case int:
			fmt.Fprintf(&b, "[%d]", v)
		default:
			s := fmt.Sprint(v)
			if i > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s)
		}
	}
	return b.String()
}

// formNameDot 返回点分路径（错误模板 ${name} 用，antd path.join('.')）。
func formNameDot(name string) string {
	path := formNamePath(name)
	if len(path) == 0 {
		return name
	}
	parts := make([]string, len(path))
	for i, seg := range path {
		parts[i] = fmt.Sprint(seg)
	}
	return strings.Join(parts, ".")
}

// formNameContains 判断 parent 是否包含 child（路径前缀关系或相等）。
func formNameContains(parent, child string) bool {
	p := formNamePath(parent)
	c := formNamePath(child)
	if len(p) == 0 || len(p) > len(c) {
		return false
	}
	for i := range p {
		if fmt.Sprint(p[i]) != fmt.Sprint(c[i]) {
			return false
		}
	}
	return true
}

// formNameIntersect 判断两个字段路径是否存在包含关系。
func formNameIntersect(a, b string) bool {
	return formNameContains(a, b) || formNameContains(b, a)
}

// triggerHas 判断 trigger 列表是否包含名称（空列表默认 onChange）。
func triggerHas(list []string, name string) bool {
	if len(list) == 0 {
		return name == "onChange"
	}
	for _, t := range list {
		if t == name {
			return true
		}
	}
	return false
}

// ── 模板消息 ────────────────────────────────────────────────────────

// replaceFormMessage 替换 ${var}，`\${var}` 保留字面量（rc replaceMessage）。
func replaceFormMessage(tpl string, kv map[string]string) string {
	if !strings.Contains(tpl, "${") {
		return tpl
	}
	var b strings.Builder
	for i := 0; i < len(tpl); {
		if tpl[i] == '\\' && i+1 < len(tpl) && tpl[i+1] == '$' && i+2 < len(tpl) && tpl[i+2] == '{' {
			// 转义：去掉反斜杠，原样输出 ${...}
			j := strings.IndexByte(tpl[i+2:], '}')
			if j >= 0 {
				b.WriteString(tpl[i+1 : i+2+j+1])
				i += 2 + j + 1
				continue
			}
		}
		if tpl[i] == '$' && i+1 < len(tpl) && tpl[i+1] == '{' {
			j := strings.IndexByte(tpl[i+2:], '}')
			if j >= 0 {
				key := tpl[i+2 : i+2+j]
				if key != "" && isWordKey(key) {
					if v, ok := kv[key]; ok {
						b.WriteString(v)
					}
					i += 2 + j + 1
					continue
				}
			}
		}
		b.WriteByte(tpl[i])
		i++
	}
	return b.String()
}

func isWordKey(s string) bool {
	for _, r := range s {
		if !(r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// msgTemplate 返回生效模板（Form.ValidateMessages 覆盖内置 zh_CN）。
func (f *Form) msgTemplate(key string) string {
	if f != nil && f.ValidateMessages != nil {
		if v, ok := f.ValidateMessages[key]; ok && v != "" {
			return v
		}
	}
	if v, ok := formDefaultValidateMessages[key]; ok {
		return v
	}
	if v, ok := formDefaultValidateMessages["default"]; ok {
		return v
	}
	return "${label}"
}

func fmtRuleNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (f *Form) ruleVars(name, label string, rule FormRule, mv map[string]string) map[string]string {
	kv := map[string]string{
		"name":    formNameDot(name),
		"label":   label,
		"type":    rule.Type,
		"pattern": rule.Pattern,
		"min":     fmtRuleNum(rule.Min),
		"max":     fmtRuleNum(rule.Max),
		"len":     fmtRuleNum(rule.Len),
	}
	if kv["label"] == "" {
		kv["label"] = kv["name"]
	}
	if len(rule.Enum) > 0 {
		parts := make([]string, len(rule.Enum))
		for i, e := range rule.Enum {
			parts[i] = fmt.Sprint(e)
		}
		kv["enum"] = strings.Join(parts, ", ")
	} else {
		kv["enum"] = ""
	}
	for k, v := range mv {
		kv[k] = v
	}
	return kv
}

// validateRuleSet 校验字段规则集，返回 (errors, warnings)。
// trigger 非空时仅执行 ValidateTrigger 匹配的规则（"onSubmit"/"" 全部执行）。
func (f *Form) validateRuleSet(field, label string, value any, rules []FormRule, trigger string, validateFirst bool, mv map[string]string) (errors, warnings []string) {
	// 展开 Dynamic + 过滤；warningOnly 规则排到最后（rc 源码排序）。
	expanded := make([]FormRule, 0, len(rules))
	for _, r := range rules {
		if r.Dynamic != nil {
			r = r.Dynamic(f)
		}
		if r.isEmptyRule() {
			continue
		}
		expanded = append(expanded, r)
	}
	if len(expanded) == 0 {
		return nil, nil
	}
	// antd Form.Item 在 label 非字符串时以字段路径作 ${label}；嵌套字段/数组
	// 元素规则沿用同一 label（rc validateRule 的 messageVariables 语义）。
	if label == "" {
		label = formNameDot(field)
	}
	sorted := make([]FormRule, 0, len(expanded))
	for _, r := range expanded {
		if !r.WarningOnly {
			sorted = append(sorted, r)
		}
	}
	for _, r := range expanded {
		if r.WarningOnly {
			sorted = append(sorted, r)
		}
	}
	for _, rule := range sorted {
		if trigger != "" && trigger != "onSubmit" && len(rule.ValidateTrigger) > 0 && !triggerHas(rule.ValidateTrigger, trigger) {
			continue
		}
		msgs := f.checkSingleRule(field, label, value, rule, mv)
		if len(msgs) == 0 {
			continue
		}
		if rule.WarningOnly {
			warnings = append(warnings, msgs...)
		} else {
			errors = append(errors, msgs...)
		}
		if validateFirst {
			break
		}
	}
	return errors, warnings
}

// checkSingleRule 校验单条规则，返回错误消息列表（空=通过）。
func (f *Form) checkSingleRule(field, label string, value any, rule FormRule, mv map[string]string) []string {
	v := value
	if rule.Transform != nil {
		v = rule.Transform(v)
	}
	kv := f.ruleVars(field, label, rule, mv)
	fail := func(tplKey string) []string {
		tpl := f.msgTemplate(tplKey)
		if rule.Message != "" {
			tpl = rule.Message
		}
		return []string{replaceFormMessage(tpl, kv)}
	}
	empty := formValueEmpty(v)
	if rule.Required && empty {
		return fail("required")
	}
	if empty {
		// 空值非必填：跳过其它约束（async-validator 语义）；自定义 validator
		// 仍执行（antd agreement 类规则依赖 undefined 值进入 validator）。
		if rule.Validator != nil {
			if msg := rule.Validator(rule, v); msg != "" {
				return []string{replaceFormMessage(msg, kv)}
			}
		}
		return nil
	}
	// type 校验
	if rule.Type != "" && rule.Type != "enum" {
		if !formTypeOK(rule.Type, v) {
			key := "types." + rule.Type
			if _, ok := formDefaultValidateMessages[key]; !ok {
				key = "default"
			}
			return fail(key)
		}
	}
	// whitespace 仅 string
	if rule.Whitespace {
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			return fail("whitespace")
		}
	}
	// enum
	if len(rule.Enum) > 0 {
		found := false
		for _, e := range rule.Enum {
			if formValueEqual(v, e) {
				found = true
				break
			}
		}
		if !found {
			return fail("enum")
		}
	}
	// len / min / max
	kind, size, num, ok := formValueMeasure(rule.Type, v)
	if ok {
		if rule.Len > 0 {
			if kind == "number" {
				if num != rule.Len {
					return fail("number.len")
				}
			} else if float64(size) != rule.Len {
				return fail(kind + ".len")
			}
		}
		hasMin := rule.Min != 0 || rule.MinSet
		hasMax := rule.Max != 0 || rule.MaxSet
		if hasMin && hasMax {
			out := false
			if kind == "number" {
				out = num < rule.Min || num > rule.Max
			} else {
				out = float64(size) < rule.Min || float64(size) > rule.Max
			}
			if out {
				return fail(kind + ".range")
			}
		} else if hasMin {
			if kind == "number" {
				if num < rule.Min {
					return fail("number.min")
				}
			} else if float64(size) < rule.Min {
				return fail(kind + ".min")
			}
		} else if hasMax {
			if kind == "number" {
				if num > rule.Max {
					return fail("number.max")
				}
			} else if float64(size) > rule.Max {
				return fail(kind + ".max")
			}
		}
	}
	// pattern
	if rule.Pattern != "" {
		s, isStr := v.(string)
		if !isStr {
			return fail("pattern.mismatch")
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			if rule.Message != "" {
				return []string{replaceFormMessage(rule.Message, kv)}
			}
			return []string{"规则正则无效: " + rule.Pattern}
		}
		if !re.MatchString(s) {
			return fail("pattern.mismatch")
		}
	}
	// Fields（object 子规则）
	if len(rule.Fields) > 0 {
		var all []string
		fields, isFields := rule.Fields, true
		_ = isFields
		for key, sub := range fields {
			subName := field + "." + key
			var subVal any
			if m, ok := formStringMap(v); ok {
				subVal = m[key]
			}
			all = append(all, f.checkSingleRule(subName, label, subVal, sub, mv)...)
		}
		if len(all) > 0 {
			return all
		}
	}
	// DefaultField（array 元素规则）
	if rule.DefaultField != nil {
		items := formSliceValues(v)
		if len(items) > 0 {
			var all []string
			for i, it := range items {
				subName := fmt.Sprintf("%s.%d", field, i)
				all = append(all, f.checkSingleRule(subName, label, it, *rule.DefaultField, mv)...)
			}
			if len(all) > 0 {
				return all
			}
		}
	}
	// validator
	if rule.Validator != nil {
		if msg := rule.Validator(rule, v); msg != "" {
			return []string{replaceFormMessage(msg, kv)}
		}
	}
	return nil
}

// formValueEmpty 判断校验意义上的空值（nil/空串/空集合/零时间）。
func formValueEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return x == ""
	case []byte:
		return len(x) == 0
	case time.Time:
		return x.IsZero()
	case *time.Time:
		return x == nil || x.IsZero()
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len() == 0
	case reflect.Ptr, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

// formNumber 提取数值。
func formNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case jsonNumber:
		f, err := strconv.ParseFloat(string(x), 64)
		return f, err == nil
	}
	return 0, false
}

type jsonNumber string

// formStringMap 把 map[string]any / map[string]string 统一成 map[string]any。
func formStringMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[string]string:
		out := make(map[string]any, len(m))
		for k, s := range m {
			out[k] = s
		}
		return out, true
	}
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		out := make(map[string]any, rv.Len())
		for _, k := range rv.MapKeys() {
			out[k.String()] = rv.MapIndex(k).Interface()
		}
		return out, true
	}
	return nil, false
}

// formSliceValues 提取切片元素。
func formSliceValues(v any) []any {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
		return nil
	}
	out := make([]any, rv.Len())
	for i := range out {
		out[i] = rv.Index(i).Interface()
	}
	return out
}

// formValueEqual 值相等（数值跨类型按数值比较，其余 DeepEqual）。
func formValueEqual(a, b any) bool {
	if na, oka := formNumber(a); oka {
		if nb, okb := formNumber(b); okb {
			return na == nb
		}
	}
	return reflect.DeepEqual(a, b)
}

// formTypeOK 类型校验。
func formTypeOK(t string, v any) bool {
	switch t {
	case "", "any":
		return true
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		n, ok := formNumber(v)
		return ok && !math.IsNaN(n) && !math.IsInf(n, 0)
	case "integer":
		n, ok := formNumber(v)
		return ok && n == math.Trunc(n)
	case "float":
		_, ok := formNumber(v)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "method":
		return reflect.TypeOf(v) != nil && reflect.TypeOf(v).Kind() == reflect.Func
	case "regexp":
		_, ok := v.(*regexp.Regexp)
		return ok
	case "array":
		rv := reflect.ValueOf(v)
		return rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array)
	case "object":
		if _, ok := v.(map[string]any); ok {
			return true
		}
		if _, ok := v.(map[string]string); ok {
			return true
		}
		rv := reflect.ValueOf(v)
		return rv.IsValid() && (rv.Kind() == reflect.Map || rv.Kind() == reflect.Struct)
	case "url":
		s, ok := v.(string)
		return ok && isFormURL(s)
	case "email":
		s, ok := v.(string)
		return ok && isFormEmail(s)
	case "tel":
		s, ok := v.(string)
		return ok && isFormTel(s)
	case "date":
		switch x := v.(type) {
		case time.Time:
			return !x.IsZero()
		case string:
			for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
				if _, err := time.Parse(layout, x); err == nil {
					return true
				}
			}
			return false
		default:
			_, ok := formNumber(v)
			return ok
		}
	case "hex":
		s, ok := v.(string)
		if !ok {
			return false
		}
		if strings.HasPrefix(s, "#") {
			s = s[1:]
		}
		if len(s) != 3 && len(s) != 6 {
			return false
		}
		for _, r := range s {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
				return false
			}
		}
		return true
	}
	return true
}

// formValueMeasure 返回度量类别（string/array/number）、长度或数值。
func formValueMeasure(ruleType string, v any) (kind string, size int, num float64, ok bool) {
	switch x := v.(type) {
	case string:
		return "string", len([]rune(x)), 0, true
	}
	if n, isNum := formNumber(v); isNum {
		if ruleType == "string" || ruleType == "array" {
			// 显式声明类型不匹配时交给 type 校验，这里仍按实际值度量。
		}
		return "number", 0, n, true
	}
	rv := reflect.ValueOf(v)
	if rv.IsValid() {
		switch rv.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map:
			return "array", rv.Len(), 0, true
		}
	}
	return "", 0, 0, false
}

// isFormEmail 邮箱格式（antd type=email 近似）。
func isFormEmail(s string) bool {
	// 常见邮箱格式：local@domain.tld（长度/字符宽松，拒绝空白与多 @）。
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at != strings.LastIndexByte(s, '@') || at == len(s)-1 {
		return false
	}
	host := s[at+1:]
	dot := strings.LastIndexByte(host, '.')
	if dot <= 0 || dot == len(host)-1 {
		return false
	}
	return true
}

// isFormURL URL 格式（antd type=url 近似：带 scheme + host）。
func isFormURL(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme != "" && u.Host != ""
}

// isFormTel 电话格式（antd type=tel 近似：数字/+-/空格/括号，7–20 位数字）。
func isFormTel(s string) bool {
	if s == "" || strings.ContainsAny(s, "\t\r\n") {
		return false
	}
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' || r == '-' || r == ' ' || r == '(' || r == ')' || r == '.':
		default:
			return false
		}
	}
	return digits >= 7 && digits <= 20
}

// ── 旧 isBlankString/isEmail/isURL 兼容别名（内部仍被其它组件引用时保留）──

func isBlankString(s string) bool {
	return strings.TrimSpace(s) == ""
}
