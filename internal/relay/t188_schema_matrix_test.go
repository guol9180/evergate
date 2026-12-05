package relay

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// T188：官方字段矩阵。矩阵不是官方 schema 原件（原因见 testdata/schemas/README.md），而是从官方来源派生的
// 「字段 + 类型 + 网关处理方式」。三类断言：① 合成 Responses 对象满足 OpenAI 必填字段与类型；
// ② usage 矩阵里每个字段都登记了处理方式，ignored 必须写理由；
// ③ 官方样本的顶层字段都在矩阵内，且网关归一化结果等于预期——官方新增字段而矩阵未更新时③失败。

type t188Matrix struct {
	Schema          string          `json:"schema"`
	SourceURL       string          `json:"source_url"`
	SourceVersion   string          `json:"source_version"`
	Retrieved       string          `json:"retrieved"`
	License         string          `json:"license"`
	Fields          []t188Field     `json:"fields"`
	KnownDeviations []t188Deviation `json:"known_deviations"`
	Samples         []t188Sample    `json:"samples"`
	// SamplePathPrefix 非空时样本是嵌在对象里的子文档（如 usage），字段路径带该前缀。
	SamplePathPrefix string `json:"sample_path_prefix"`
}

type t188Field struct {
	Path     string  `json:"path"`
	Type     string  `json:"type"`
	Const    *string `json:"const"`
	Required bool    `json:"required"`
	Handled  string  `json:"handled"`
	Reason   string  `json:"reason"`
}

type t188Deviation struct {
	Path      string `json:"path"`
	Actual    string `json:"actual"`
	Official  string `json:"official"`
	TrackedBy string `json:"tracked_by"`
}

type t188Sample struct {
	Name     string          `json:"name"`
	Source   string          `json:"source"`
	Document json.RawMessage `json:"document"`
	Expect   normalizedUsage `json:"expect"`
}

func t188LoadMatrix(t *testing.T, name string) t188Matrix {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "schemas", name))
	if err != nil {
		t.Fatalf("read matrix %s: %v", name, err)
	}
	var m t188Matrix
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse matrix %s: %v", name, err)
	}
	for _, meta := range []struct{ key, value string }{
		{"schema", m.Schema}, {"source_url", m.SourceURL}, {"retrieved", m.Retrieved}, {"license", m.License},
	} {
		if meta.value == "" {
			t.Fatalf("%s: matrix metadata %q is required", name, meta.key)
		}
	}
	declared := map[string]bool{}
	for _, field := range m.Fields {
		declared[field.Path] = true
		switch field.Handled {
		case "emitted", "parsed":
		case "ignored":
			if strings.TrimSpace(field.Reason) == "" {
				t.Errorf("%s: ignored field %q must explain why it does not change semantics", name, field.Path)
			}
		default:
			t.Errorf("%s: field %q handled = %q, want emitted | parsed | ignored", name, field.Path, field.Handled)
		}
	}
	for _, deviation := range m.KnownDeviations {
		if !declared[deviation.Path] {
			t.Errorf("%s: known deviation %q is not a declared field", name, deviation.Path)
		}
		if deviation.TrackedBy == "" {
			t.Errorf("%s: known deviation %q must reference the tracking task card", name, deviation.Path)
		}
	}
	return m
}

// t188Resolve 按点分路径取值；`[]` 对数组每个元素应用后续路径。返回全部命中值（缺失返回空）。
func t188Resolve(doc any, path string) []any {
	current := []any{doc}
	for _, token := range strings.Split(path, ".") {
		var next []any
		for _, item := range current {
			switch value := item.(type) {
			case map[string]any:
				if token == "[]" {
					continue
				}
				if child, ok := value[token]; ok {
					next = append(next, child)
				}
			case []any:
				if token == "[]" {
					next = append(next, value...)
				}
			}
		}
		current = next
		if len(current) == 0 {
			return nil
		}
	}
	return current
}

// t188JSONType 把 UseNumber 解码后的值映射为矩阵类型名。
func t188JSONType(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			return "number"
		}
		return "integer"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", value)
}

func t188Contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// t188CheckFields 断言文档满足矩阵：必填字段存在、类型在联合内（integer 属于 number）、const 相等。
// 登记在 known_deviations 的字段同时接受官方类型与登记的实际类型；偏差可能只在请求省略该字段时出现，
// 修复后由修复卡删除登记条目。
func t188CheckFields(t *testing.T, m t188Matrix, doc map[string]any) {
	t.Helper()
	deviations := map[string]t188Deviation{}
	for _, deviation := range m.KnownDeviations {
		deviations[deviation.Path] = deviation
	}
	for _, field := range m.Fields {
		values := t188Resolve(doc, field.Path)
		if len(values) == 0 {
			if field.Required {
				t.Errorf("%s: required field %q is missing", m.Schema, field.Path)
			}
			continue
		}
		official := strings.Split(field.Type, "|")
		expected := official
		if deviation, ok := deviations[field.Path]; ok {
			expected = append(append([]string{}, official...), strings.Split(deviation.Actual, "|")...)
		}
		for _, value := range values {
			actual := t188JSONType(value)
			if !t188Contains(expected, actual) && !(actual == "integer" && t188Contains(expected, "number")) {
				if deviation, ok := deviations[field.Path]; ok {
					t.Errorf("%s: %s = %s, registered deviation says %s (official %s); update known_deviations or fix the envelope",
						m.Schema, field.Path, actual, deviation.Actual, field.Type)
				} else {
					t.Errorf("%s: %s type = %s, want %s", m.Schema, field.Path, actual, field.Type)
				}
			}
			if field.Const != nil {
				if s, ok := value.(string); !ok || s != *field.Const {
					t.Errorf("%s: %s = %v, want const %q", m.Schema, field.Path, value, *field.Const)
				}
			}
		}
	}
}

// t188CheckUsageSample：样本顶层字段必须都登记在矩阵里；网关归一化结果必须等于预期。
func t188CheckUsageSample(t *testing.T, m t188Matrix, sample t188Sample, normalize func(json.RawMessage) normalizedUsage) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(sample.Document, &doc); err != nil {
		t.Fatalf("%s: sample %s: %v", m.Schema, sample.Name, err)
	}
	declared := map[string]bool{}
	for _, field := range m.Fields {
		declared[strings.ReplaceAll(field.Path, "[]", "")] = true
	}
	for key := range doc {
		if !declared[m.SamplePathPrefix+key] {
			t.Errorf("%s: sample %s uses field %q that the matrix does not declare — re-fetch the official source and decide parsed/ignored",
				m.Schema, sample.Name, key)
		}
	}
	if got, want := normalize(sample.Document).withTotal(), sample.Expect; got != want {
		t.Errorf("%s: sample %s normalized = %+v, want %+v", m.Schema, sample.Name, got, want)
	}
}

func TestT188_SynthesizedResponsesEnvelopeMatchesOpenAIMatrix(t *testing.T) {
	matrix := t188LoadMatrix(t, "openai_responses_envelope.json")
	for _, tc := range []struct {
		name    string
		request string
	}{
		{name: "minimal", request: `{"model":"m","input":"hi"}`},
		{name: "populated", request: `{"model":"m","input":"hi","instructions":"be brief","metadata":{"team":"evergate"},` +
			`"tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}],"tool_choice":"auto","parallel_tool_calls":true,"temperature":0.2,"top_p":0.9}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, plain, gw := t164Env(t, t164Reply)
			status, body := t164Post(t, gw, "/v1/responses", plain, tc.request)
			if status != http.StatusOK {
				t.Fatalf("status = %d body = %s", status, body)
			}
			t188CheckFields(t, matrix, t188Decode(t, body))
		})
	}
	for _, sample := range matrix.Samples {
		t188CheckUsageSample(t, matrix, sample, func(raw json.RawMessage) normalizedUsage {
			var usage usageWire
			if err := json.Unmarshal(raw, &usage); err != nil {
				t.Fatal(err)
			}
			return usage.normalize()
		})
	}
}

func TestT188_AnthropicUsageMatrix(t *testing.T) {
	matrix := t188LoadMatrix(t, "anthropic_messages_usage.json")
	for _, sample := range matrix.Samples {
		t188CheckUsageSample(t, matrix, sample, func(raw json.RawMessage) normalizedUsage {
			var usage usageWire
			if err := json.Unmarshal(raw, &usage); err != nil {
				t.Fatal(err)
			}
			return usage.normalize()
		})
	}
}

func TestT188_GeminiUsageMatrix(t *testing.T) {
	matrix := t188LoadMatrix(t, "gemini_usage_metadata.json")
	for _, sample := range matrix.Samples {
		t188CheckUsageSample(t, matrix, sample, func(raw json.RawMessage) normalizedUsage {
			var usage geminiUsage
			if err := json.Unmarshal(raw, &usage); err != nil {
				t.Fatal(err)
			}
			return usage.normalize()
		})
	}
}
