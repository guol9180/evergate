package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"

	"github.com/gin-gonic/gin"
)

// ctxBodyRewriter 保存本次请求的请求体重写器；一次解析、按上游模型缓存结果。
const ctxBodyRewriter = "evergate.body_rewriter"

// bodyRewriter caches exact rewritten bytes for each model/usage combination.
// The first attempt edits only top-level fields so large messages are not re-encoded.
type bodyRewriter struct {
	original []byte
	cache    map[bodyRewriteKey][]byte
}

type bodyRewriteKey struct {
	model       string
	injectUsage bool
}

func newBodyRewriter(original []byte) *bodyRewriter {
	return &bodyRewriter{original: original}
}

func bodyRewriterFromContext(c *gin.Context) *bodyRewriter {
	value, _ := c.Get(ctxBodyRewriter)
	rw, _ := value.(*bodyRewriter)
	return rw
}

func (rw *bodyRewriter) rewrite(body []byte, upstreamModel string, injectUsage bool) ([]byte, error) {
	if rw == nil || !sameBody(body, rw.original) {
		return rewriteUpstreamBody(body, upstreamModel, injectUsage)
	}
	key := bodyRewriteKey{model: upstreamModel, injectUsage: injectUsage}
	if cached, ok := rw.cache[key]; ok {
		return cached, nil
	}
	out, err := rewriteUpstreamBody(body, upstreamModel, injectUsage)
	if err != nil {
		return nil, err
	}
	if rw.cache == nil {
		rw.cache = make(map[bodyRewriteKey][]byte, 2)
	}
	rw.cache[key] = out
	return out, nil
}

// rewriteUpstreamBody edits only top-level fields. Chat payloads can contain
// multi-megabyte messages that do not need to be decoded and re-encoded.
func rewriteUpstreamBody(body []byte, upstreamModel string, injectUsage bool) ([]byte, error) {
	members, closeOffset, err := topLevelObjectMembers(body)
	if err != nil {
		return nil, err
	}
	encodedModel, err := json.Marshal(upstreamModel)
	if err != nil {
		return nil, err
	}
	patches := make([]jsonPatch, 0, 2)
	if span, ok := members["model"]; ok {
		patches = append(patches, jsonPatch{start: span.start, end: span.end, data: encodedModel})
	} else {
		patches = append(patches, jsonPatch{start: closeOffset, end: closeOffset, data: appendFieldPrefix(members, "model", encodedModel)})
	}
	if injectUsage {
		if span, ok := members["stream_options"]; ok {
			options, err := mergeIncludeUsage(body[span.start:span.end])
			if err != nil {
				return nil, err
			}
			patches = append(patches, jsonPatch{start: span.start, end: span.end, data: options})
		} else {
			patches = append(patches, jsonPatch{
				start: closeOffset,
				end:   closeOffset,
				data:  appendFieldPrefix(members, "stream_options", []byte(`{"include_usage":true}`)),
			})
		}
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].start < patches[j].start })
	return applyJSONPatches(body, patches), nil
}

func patchJSONFields(body []byte, replacements map[string][]byte) ([]byte, error) {
	members, closeOffset, err := topLevelObjectMembers(body)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(replacements))
	for key := range replacements {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	patches := make([]jsonPatch, 0, len(replacements))
	inserted := make([]byte, 0, 64)
	for _, key := range keys {
		value := replacements[key]
		if span, ok := members[key]; ok {
			patches = append(patches, jsonPatch{start: span.start, end: span.end, data: value})
		} else {
			if len(inserted) == 0 && len(members) > 0 {
				inserted = append(inserted, ',')
			} else if len(inserted) > 0 {
				inserted = append(inserted, ',')
			}
			inserted = append(inserted, `"`...)
			inserted = append(inserted, key...)
			inserted = append(inserted, `":`...)
			inserted = append(inserted, value...)
		}
	}
	if len(inserted) > 0 {
		patches = append(patches, jsonPatch{start: closeOffset, end: closeOffset, data: inserted})
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].start < patches[j].start })
	return applyJSONPatches(body, patches), nil
}

func mergeIncludeUsage(raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []byte(`{"include_usage":true}`), nil
	}
	if trimmed[0] != '{' {
		return nil, errors.New("stream_options 必须是 JSON 对象")
	}
	members, closeOffset, err := topLevelObjectMembers(trimmed)
	if err != nil {
		return nil, errors.New("stream_options 必须是 JSON 对象")
	}
	if span, ok := members["include_usage"]; ok {
		return applyJSONPatches(trimmed, []jsonPatch{{start: span.start, end: span.end, data: []byte("true")}}), nil
	}
	prefix := ""
	if len(members) > 0 {
		prefix = ","
	}
	return applyJSONPatches(trimmed, []jsonPatch{{start: closeOffset, end: closeOffset, data: []byte(prefix + `"include_usage":true`)}}), nil
}

func appendFieldPrefix(members map[string]jsonSpan, key string, value []byte) []byte {
	prefix := ","
	if len(members) == 0 {
		prefix = ""
	}
	return []byte(prefix + `"` + key + `":` + string(value))
}

type jsonSpan struct {
	start int
	end   int
}

type jsonPatch struct {
	start int
	end   int
	data  []byte
}

func applyJSONPatches(body []byte, patches []jsonPatch) []byte {
	size := len(body)
	for _, patch := range patches {
		size += len(patch.data) - (patch.end - patch.start)
	}
	out := make([]byte, 0, size)
	at := 0
	for _, patch := range patches {
		out = append(out, body[at:patch.start]...)
		out = append(out, patch.data...)
		at = patch.end
	}
	return append(out, body[at:]...)
}

func topLevelObjectMembers(body []byte) (map[string]jsonSpan, int, error) {
	members, _, closeOffset, err := scanTopLevelObject(body, nil)
	if err == nil && skipJSONSpace(body, closeOffset+1) != len(body) {
		return nil, 0, errors.New("请求体 JSON 后存在额外内容")
	}
	return members, closeOffset, err
}

func scanTopLevelFields(body []byte, names ...string) (map[string]jsonSpan, string, error) {
	members, stream, closeOffset, err := scanTopLevelObject(body, names)
	if err == nil && skipJSONSpace(body, closeOffset+1) != len(body) {
		return nil, "", errors.New("请求体 JSON 后存在额外内容")
	}
	return members, stream, err
}

func scanTopLevelObject(body []byte, names []string) (map[string]jsonSpan, string, int, error) {
	wanted := make(map[string]struct{}, len(names))
	for _, name := range names {
		wanted[name] = struct{}{}
	}
	members := make(map[string]jsonSpan, len(names))
	stream := ""
	i := skipJSONSpace(body, 0)
	if i >= len(body) || body[i] != '{' {
		return nil, "", 0, errors.New("请求体必须是 JSON 对象")
	}
	i++
	for i < len(body) {
		i = skipJSONSpace(body, i)
		if i < len(body) && body[i] == '}' {
			return members, stream, i, nil
		}
		keyStart := i
		keyEnd, ok := scanStrictString(body, i)
		if !ok {
			return nil, "", 0, errors.New("请求体键必须是 JSON 字符串")
		}
		key, err := decodeJSONKey(body[keyStart:keyEnd])
		if err != nil {
			return nil, "", 0, err
		}
		i = skipJSONSpace(body, keyEnd)
		if i >= len(body) || body[i] != ':' {
			return nil, "", 0, errors.New("请求体键后缺少冒号")
		}
		i = skipJSONSpace(body, i+1)
		valueStart := i
		valueEnd, ok := scanStrictValue(body, i)
		if !ok {
			return nil, "", 0, errors.New("请求体值无效")
		}
		if names == nil {
			members[key] = jsonSpan{start: valueStart, end: valueEnd}
		} else if _, ok := wanted[key]; ok {
			members[key] = jsonSpan{start: valueStart, end: valueEnd}
		}
		if key == "stream" {
			stream = string(bytes.TrimSpace(body[valueStart:valueEnd]))
		}
		i = skipJSONSpace(body, valueEnd)
		if i < len(body) && body[i] == ',' {
			i++
			i = skipJSONSpace(body, i)
			if i < len(body) && body[i] == '}' {
				return nil, "", 0, errors.New("请求体 JSON 对象含尾逗号")
			}
		}
	}
	return nil, "", 0, errors.New("请求体 JSON 对象未闭合")
}

func decodeJSONKey(raw []byte) (string, error) {
	if bytes.IndexByte(raw, '\\') < 0 {
		return string(raw[1 : len(raw)-1]), nil
	}
	var key string
	if err := json.Unmarshal(raw, &key); err != nil {
		return "", err
	}
	return key, nil
}

func skipJSONSpace(body []byte, i int) int {
	for i < len(body) && (body[i] == ' ' || body[i] == '\n' || body[i] == '\r' || body[i] == '\t') {
		i++
	}
	return i
}

func scanStrictString(body []byte, i int) (int, bool) {
	if i >= len(body) || body[i] != '"' {
		return 0, false
	}
	// Most request bodies contain large plain message strings. Let the
	// standard library validate that token after locating its closing quote.
	if rel := bytes.IndexByte(body[i+1:], '"'); rel >= 0 {
		end := i + 1 + rel + 1
		if bytes.IndexByte(body[i:end], '\\') < 0 {
			return end, json.Valid(body[i:end])
		}
	}
	for i++; i < len(body); i++ {
		switch body[i] {
		case '"':
			return i + 1, true
		case '\\':
			i++
			if i >= len(body) {
				return 0, false
			}
			switch body[i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			case 'u':
				if i+4 >= len(body) {
					return 0, false
				}
				for j := 1; j <= 4; j++ {
					if !isHex(body[i+j]) {
						return 0, false
					}
				}
				i += 4
			default:
				return 0, false
			}
		default:
			if body[i] < 0x20 {
				return 0, false
			}
		}
	}
	return 0, false
}

func isHex(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func scanStrictValue(body []byte, i int) (int, bool) {
	if i >= len(body) {
		return 0, false
	}
	switch body[i] {
	case '"':
		return scanStrictString(body, i)
	case '{':
		return scanStrictObject(body, i)
	case '[':
		return scanStrictArray(body, i)
	case 't':
		return scanLiteral(body, i, "true")
	case 'f':
		return scanLiteral(body, i, "false")
	case 'n':
		return scanLiteral(body, i, "null")
	default:
		return scanNumber(body, i)
	}
}

func scanLiteral(body []byte, i int, literal string) (int, bool) {
	if i+len(literal) > len(body) || string(body[i:i+len(literal)]) != literal {
		return 0, false
	}
	return i + len(literal), true
}

func scanNumber(body []byte, i int) (int, bool) {
	start := i
	if i < len(body) && body[i] == '-' {
		i++
	}
	if i >= len(body) {
		return 0, false
	}
	if body[i] == '0' {
		i++
	} else if body[i] >= '1' && body[i] <= '9' {
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
		}
	} else {
		return 0, false
	}
	if i < len(body) && body[i] == '.' {
		i++
		fraction := i
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
		}
		if i == fraction {
			return 0, false
		}
	}
	if i < len(body) && (body[i] == 'e' || body[i] == 'E') {
		i++
		if i < len(body) && (body[i] == '+' || body[i] == '-') {
			i++
		}
		exponent := i
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
		}
		if i == exponent {
			return 0, false
		}
	}
	return i, i > start
}

func scanStrictObject(body []byte, i int) (int, bool) {
	if i >= len(body) || body[i] != '{' {
		return 0, false
	}
	i = skipJSONSpace(body, i+1)
	if i < len(body) && body[i] == '}' {
		return i + 1, true
	}
	for i < len(body) {
		keyEnd, ok := scanStrictString(body, i)
		if !ok {
			return 0, false
		}
		i = skipJSONSpace(body, keyEnd)
		if i >= len(body) || body[i] != ':' {
			return 0, false
		}
		i = skipJSONSpace(body, i+1)
		valueEnd, ok := scanStrictValue(body, i)
		if !ok {
			return 0, false
		}
		i = skipJSONSpace(body, valueEnd)
		if i >= len(body) {
			return 0, false
		}
		if body[i] == '}' {
			return i + 1, true
		}
		if body[i] != ',' {
			return 0, false
		}
		i = skipJSONSpace(body, i+1)
		if i < len(body) && body[i] == '}' {
			return 0, false
		}
	}
	return 0, false
}

func scanStrictArray(body []byte, i int) (int, bool) {
	if i >= len(body) || body[i] != '[' {
		return 0, false
	}
	i = skipJSONSpace(body, i+1)
	if i < len(body) && body[i] == ']' {
		return i + 1, true
	}
	for i < len(body) {
		valueEnd, ok := scanStrictValue(body, i)
		if !ok {
			return 0, false
		}
		i = skipJSONSpace(body, valueEnd)
		if i >= len(body) {
			return 0, false
		}
		if body[i] == ']' {
			return i + 1, true
		}
		if body[i] != ',' {
			return 0, false
		}
		i = skipJSONSpace(body, i+1)
		if i < len(body) && body[i] == ']' {
			return 0, false
		}
	}
	return 0, false
}

func sameBody(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}
