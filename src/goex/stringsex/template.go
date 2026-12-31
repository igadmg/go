package stringsex

import (
	"fmt"
	"regexp"
)

// ProcessStringAny replaces every template ${key} in input with the value of
// key in mapping. A template with an unknown key stays as it is, and ok is
// false.
func ProcessStringAny(input string, mapping map[string]any) (result string, ok bool) {
	re := regexp.MustCompile(`\${([^}]*)}`)

	var toString func(v any) string
	toString = func(v any) string {
		switch v := v.(type) {
		case []any:
			return "{" + JoinSeq(func(yield func(string) bool) {
				for _, i := range v {
					if !yield(toString(i)) {
						return
					}
				}
			}, ", ") + "}"
		case string:
			return v
		}

		return fmt.Sprintf("%v", v)
	}

	ok = true
	result = re.ReplaceAllStringFunc(input, func(match string) string {
		key := match[2 : len(match)-1] // without ${ and }

		if value, exists := mapping[key]; exists {
			return toString(value)
		}

		ok = false
		return match
	})

	return
}
