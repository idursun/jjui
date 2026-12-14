package actionargs

// Strings converts a string list arg, such as a TOML array or a Lua list, to
// []string. It reports false if any element is not a string.
func Strings(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	default:
		return nil, false
	}
}

func StringsArg(args map[string]any, name string) []string {
	if args == nil {
		return nil
	}
	v, _ := Strings(args[name])
	return v
}
