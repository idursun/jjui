package config

import "strings"

type ColorVariant string

const SelectedVariant ColorVariant = "selected"

type ColorSelector struct {
	fields  []string
	variant ColorVariant
}

// ParseColorSelector reads selectors such as "revisions text:selected".
func ParseColorSelector(value string) ColorSelector {
	fields := strings.Fields(value)
	selector := ColorSelector{fields: fields}
	if len(fields) == 0 {
		return selector
	}

	last := fields[len(fields)-1]
	if last == ":"+string(SelectedVariant) {
		selector.fields = fields[:len(fields)-1]
		selector.variant = SelectedVariant
		return selector
	}
	if base, ok := strings.CutSuffix(last, ":"+string(SelectedVariant)); ok && base != "" {
		selector.fields = append([]string(nil), fields...)
		selector.fields[len(selector.fields)-1] = base
		selector.variant = SelectedVariant
		return selector
	}

	return selector
}

func (s ColorSelector) Key() string {
	if s.variant == "" {
		return strings.Join(s.fields, " ")
	}
	if len(s.fields) == 0 {
		return ":" + string(s.variant)
	}
	fields := append([]string(nil), s.fields...)
	fields[len(fields)-1] += ":" + string(s.variant)
	return strings.Join(fields, " ")
}

// NormalizeColorSelectors returns a copy keyed by normalized selectors.
func NormalizeColorSelectors(colors map[string]Color) map[string]Color {
	if colors == nil {
		return nil
	}
	result := make(map[string]Color, len(colors))
	for key, color := range colors {
		result[ParseColorSelector(key).Key()] = color
	}
	return result
}
