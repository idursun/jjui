package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/style"
)

var DefaultPalette = NewPalette()

type Palette struct {
	styles     map[string]paletteStyle
	cache      map[paletteCacheKey]style.Style
	blended    map[blendedCacheKey]style.Style
	terminal   terminalAppearance
	blendRatio float64
}

type terminalAppearance struct {
	dark       bool
	background string
	palette    map[int]string
}

type paletteCacheKey struct {
	scope      string
	component  string
	role       string
	isSelected bool
}

type blendedCacheKey struct {
	paletteCacheKey
	ratio float64
}

type paletteStyle struct {
	style         style.Style
	backgroundRaw string
	backgroundSet bool
}

func NewPalette() *Palette {
	return &Palette{
		styles:  make(map[string]paletteStyle),
		cache:   make(map[paletteCacheKey]style.Style),
		blended: make(map[blendedCacheKey]style.Style),
	}
}

func (p *Palette) addColor(key string, color config.Color) {
	entry := paletteStyle{style: createStyleFrom(color)}
	if color.Bg != "" {
		entry.backgroundRaw = color.Bg
		entry.backgroundSet = true
	}
	p.styles[config.ParseColorSelector(key).Key()] = entry
}

func (p *Palette) Update(styleMap map[string]config.Color) {
	clear(p.cache)
	clear(p.blended)
	clear(p.styles)
	normalizedStyles := config.NormalizeColorSelectors(styleMap)
	for key, color := range normalizedStyles {
		p.addColor(key, color)
	}

	if color, ok := normalizedStyles["diff added"]; ok {
		p.addColor("added", color)
	}
	if color, ok := normalizedStyles["diff renamed"]; ok {
		p.addColor("renamed", color)
	}
	if color, ok := normalizedStyles["diff copied"]; ok {
		p.addColor("copied", color)
	}
	if color, ok := normalizedStyles["diff modified"]; ok {
		p.addColor("modified", color)
	}
	if color, ok := normalizedStyles["diff removed"]; ok {
		p.addColor("deleted", color)
	}
}

func (p *Palette) Get(scope, component, role string, isSelected bool) style.Style {
	return p.get(scope, component, role, isSelected)
}

func (p *Palette) get(scope, component, role string, isSelected bool) style.Style {
	cacheKey := paletteCacheKey{
		scope:      scope,
		component:  component,
		role:       role,
		isSelected: isSelected,
	}
	if cached, ok := p.cache[cacheKey]; ok {
		return cached
	}

	keys := paletteKeys(scope, component, role, isSelected)
	var finalStyle style.Style
	for _, key := range keys {
		entry, ok := p.styles[key]
		if !ok {
			continue
		}
		finalStyle = finalStyle.Inherit(entry.style)
	}
	if background, ok := p.resolveBackground(keys); ok {
		finalStyle = finalStyle.Background(parseColor(background))
	}
	p.cache[cacheKey] = finalStyle
	return finalStyle
}

func paletteKeys(scope, component, role string, isSelected bool) []string {
	baseCandidates := paletteCandidates(scope, component, role)
	keys := make([]string, 0, len(baseCandidates)*2+1)
	if isSelected {
		// Role selectors remain authoritative for selected elements. Their explicit
		// selected variants win first; broader selected selectors only fill properties
		// that the role's selected and base styles leave unset.
		contextCandidates := paletteCandidates(scope, component, "")
		contextSet := make(map[string]struct{}, len(contextCandidates))
		for _, candidate := range contextCandidates {
			contextSet[candidate] = struct{}{}
		}

		roleCandidates := make([]string, 0, len(baseCandidates)-len(contextCandidates))
		for _, candidate := range baseCandidates {
			if _, ok := contextSet[candidate]; !ok {
				roleCandidates = append(roleCandidates, candidate)
			}
		}

		for _, candidate := range roleCandidates {
			keys = append(keys, candidate+":"+string(config.SelectedVariant))
		}
		keys = append(keys, roleCandidates...)
		for _, candidate := range contextCandidates {
			keys = append(keys, candidate+":"+string(config.SelectedVariant))
		}
		keys = append(keys, ":"+string(config.SelectedVariant))
		keys = append(keys, contextCandidates...)
	} else {
		keys = append(keys, baseCandidates...)
	}
	return keys
}

func (p *Palette) resolveBackground(keys []string) (string, bool) {
	for _, key := range keys {
		entry, ok := p.styles[key]
		if ok && entry.backgroundSet {
			return entry.backgroundRaw, true
		}
	}
	return "", false
}

func paletteCandidates(scope, component, role string) []string {
	candidates := make([]string, 0, 7)
	seen := make(map[string]struct{}, 7)
	add := func(parts ...string) {
		nonEmpty := parts[:0]
		for _, part := range parts {
			if part != "" {
				nonEmpty = append(nonEmpty, part)
			}
		}
		if len(nonEmpty) == 0 {
			return
		}
		key := strings.Join(nonEmpty, " ")
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, key)
	}

	add(scope, component, role)
	add(scope, component)
	add(scope, role)
	add(scope)
	add(component, role)
	add(component)
	add(role)
	return candidates
}

// GetBorderStyle is the style of a border: only the colours of its role.
func (p *Palette) GetBorderStyle(scope, component, role string, isSelected bool) style.Style {
	s := p.Get(scope, component, role, isSelected)
	return style.Style{}.Foreground(s.GetForeground()).Background(s.GetBackground())
}

func (p *Palette) GetBorder(scope, component, role string, isSelected bool, border lipgloss.Border) lipgloss.Style {
	s := p.GetBorderStyle(scope, component, role, isSelected)
	return lipgloss.NewStyle().
		Border(border).
		Foreground(s.GetForeground()).
		Background(s.GetBackground()).
		BorderForeground(s.GetForeground()).
		BorderBackground(s.GetBackground())
}

func createStyleFrom(color config.Color) style.Style {
	var s style.Style
	if color.Fg != "" {
		s = s.Foreground(parseColor(color.Fg))
	}
	if color.Bg != "" {
		s = s.Background(parseColor(color.Bg))
	}

	if color.Bold != nil {
		s = s.Bold(*color.Bold)
	}
	if color.Italic != nil {
		s = s.Italic(*color.Italic)
	}
	if color.Underline != nil {
		s = s.Underline(*color.Underline)
	}
	if color.Strikethrough != nil {
		s = s.Strikethrough(*color.Strikethrough)
	}
	if color.Reverse != nil {
		s = s.Reverse(*color.Reverse)
	}

	return s
}
