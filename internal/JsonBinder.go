// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache 2.0, which can be
// found in the LICENSE file.

package internal

// hasUnsupportedJSONBinding 判断字段绑定是否包含 JSON 路径不支持的来源。
func hasUnsupportedJSONBinding(bindings []fieldBinding) bool {
	for _, binding := range bindings {
		switch binding.source {
		case "", "body", "query", "route":
		default:
			return true
		}
	}
	return false
}

// scanJSONBindings 扫描顶层 JSON 对象，避免无 query 冲突时先解码到 map。
//
// 返回值依次为：body 字段状态、是否存在 query 字段冲突、扫描是否可安全走快速路径。
// 遇到转义 key、非 ASCII key、重复绑定 key 或复杂结构边界时返回 ok=false，
// 由调用方回退到原有 map / RawMessage 流程，保证错误和字段语义不变。
func scanJSONBindings(body []byte, bindings []fieldBinding) (state bindingState, queryConflict bool, ok bool) {
	index := skipJSONSpace(body, 0)
	if index >= len(body) || body[index] != '{' {
		return state, false, false
	}
	index++
	index = skipJSONSpace(body, index)
	if index >= len(body) {
		return state, false, false
	}
	if body[index] == '}' {
		index = skipJSONSpace(body, index+1)
		return state, false, index == len(body)
	}

	var seen bindingState
	for {
		index = skipJSONSpace(body, index)
		if index >= len(body) || body[index] != '"' {
			return state, false, false
		}
		keyStart := index + 1
		keyEnd, escaped, stringOK := scanJSONString(body, keyStart)
		if !stringOK || escaped {
			return state, false, false
		}
		key := body[keyStart : keyEnd-1]
		if !isASCIIJSONKey(key) {
			return state, false, false
		}

		index = skipJSONSpace(body, keyEnd)
		if index >= len(body) || body[index] != ':' {
			return state, false, false
		}
		index = skipJSONSpace(body, index+1)
		valueEnd, isNull, valueOK := scanJSONValue(body, index)
		if !valueOK {
			return state, false, false
		}

		conflict, fallback := markJSONBindings(bindings, key, !isNull, &seen, &state)
		if fallback {
			return state, false, false
		}
		if conflict {
			return state, true, true
		}

		index = skipJSONSpace(body, valueEnd)
		if index >= len(body) {
			return state, false, false
		}
		switch body[index] {
		case ',':
			index = skipJSONSpace(body, index+1)
			if index >= len(body) || body[index] == '}' {
				return state, false, false
			}
		case '}':
			index = skipJSONSpace(body, index+1)
			return state, false, index == len(body)
		default:
			return state, false, false
		}
	}
}

func markJSONBindings(bindings []fieldBinding, key []byte, nonNull bool, seen, state *bindingState) (conflict bool, fallback bool) {
	matched := false
	for _, binding := range bindings {
		switch binding.source {
		case "query", "route":
			if equalJSONName(key, binding.name) || equalJSONName(key, binding.fieldName) {
				return true, false
			}
		case "", "body":
			if !equalJSONName(key, binding.name) {
				continue
			}
			if matched {
				return false, true
			}
			matched = true
			if seen.has(binding) {
				return false, true
			}
			seen.mark(binding)
			if nonNull {
				state.mark(binding)
			}
		default:
			return false, true
		}
	}
	return false, false
}

func skipJSONSpace(body []byte, index int) int {
	for index < len(body) {
		switch body[index] {
		case ' ', '\t', '\n', '\r':
			index++
		default:
			return index
		}
	}
	return index
}

// scanJSONString 从 start（开引号之后）扫描字符串，返回闭引号之后的位置。
func scanJSONString(body []byte, start int) (end int, escaped bool, ok bool) {
	for index := start; index < len(body); index++ {
		switch body[index] {
		case '"':
			return index + 1, escaped, true
		case '\\':
			escaped = true
			index++
			if index >= len(body) {
				return 0, escaped, false
			}
			if body[index] == 'u' {
				if index+4 >= len(body) {
					return 0, escaped, false
				}
				for offset := 1; offset <= 4; offset++ {
					if !isJSONHexDigit(body[index+offset]) {
						return 0, escaped, false
					}
				}
				index += 4
			} else if body[index] < 0x20 {
				return 0, escaped, false
			}
		default:
			if body[index] < 0x20 {
				return 0, escaped, false
			}
		}
	}
	return 0, escaped, false
}

func scanJSONValue(body []byte, index int) (end int, isNull bool, ok bool) {
	if index >= len(body) {
		return 0, false, false
	}
	switch body[index] {
	case '"':
		end, _, ok = scanJSONString(body, index+1)
		return end, false, ok
	case '{', '[':
		end, ok = scanJSONComposite(body, index)
		return end, false, ok
	case 'n':
		if matchJSONLiteral(body, index, "null") {
			return index + 4, true, true
		}
	case 't':
		if matchJSONLiteral(body, index, "true") {
			return index + 4, false, true
		}
	case 'f':
		if matchJSONLiteral(body, index, "false") {
			return index + 5, false, true
		}
	default:
		if body[index] == '-' || isJSONDigit(body[index]) {
			end = index + 1
			for end < len(body) && isJSONNumberByte(body[end]) {
				end++
			}
			return end, false, true
		}
	}
	return 0, false, false
}

func scanJSONComposite(body []byte, start int) (end int, ok bool) {
	var stack [16]byte
	depth := 0
	for index := start; index < len(body); {
		switch body[index] {
		case '"':
			next, _, stringOK := scanJSONString(body, index+1)
			if !stringOK {
				return 0, false
			}
			index = next
		case '{':
			if depth >= len(stack) {
				return 0, false
			}
			stack[depth] = '}'
			depth++
			index++
		case '[':
			if depth >= len(stack) {
				return 0, false
			}
			stack[depth] = ']'
			depth++
			index++
		case '}', ']':
			if depth == 0 || stack[depth-1] != body[index] {
				return 0, false
			}
			depth--
			index++
			if depth == 0 {
				return index, true
			}
		default:
			if body[index] < 0x20 {
				return 0, false
			}
			index++
		}
	}
	return 0, false
}

func matchJSONLiteral(body []byte, start int, literal string) bool {
	if start+len(literal) > len(body) {
		return false
	}
	for index := 0; index < len(literal); index++ {
		if body[start+index] != literal[index] {
			return false
		}
	}
	if start+len(literal) == len(body) {
		return true
	}
	next := body[start+len(literal)]
	return next == ' ' || next == '\t' || next == '\n' || next == '\r' || next == ',' || next == '}' || next == ']'
}

func isASCIIJSONKey(key []byte) bool {
	for _, value := range key {
		if value >= 0x80 {
			return false
		}
	}
	return true
}

func equalJSONName(key []byte, name string) bool {
	if len(key) != len(name) {
		return false
	}
	for index, value := range key {
		other := name[index]
		if value == other {
			continue
		}
		if value >= 0x80 || other >= 0x80 {
			return false
		}
		if asciiLower(value) != asciiLower(other) {
			return false
		}
	}
	return true
}

func asciiLower(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}

func isJSONHexDigit(value byte) bool {
	return (value >= '0' && value <= '9') || (value >= 'a' && value <= 'f') || (value >= 'A' && value <= 'F')
}

func isJSONDigit(value byte) bool {
	return value >= '0' && value <= '9'
}

func isJSONNumberByte(value byte) bool {
	return isJSONDigit(value) || value == '.' || value == 'e' || value == 'E' || value == '+' || value == '-'
}
