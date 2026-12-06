package theme

import (
	"fmt"
	"math"

	"github.com/idursun/jjui/internal/style"
)

func (p *Palette) SetBackgroundBlend(ratio float64) { p.blendRatio = ratio }

func (p *Palette) BackgroundBlend() float64 { return p.blendRatio }

func (p *Palette) SetTerminalBackground(hex string) {
	if p.terminal.background != hex {
		clear(p.blended)
	}
	p.terminal.background = hex
}

func (p *Palette) TerminalBackground() string { return p.terminal.background }

func (p *Palette) SetTerminalPaletteColor(slot int, hex string) {
	if p.terminal.palette == nil {
		p.terminal.palette = make(map[int]string)
	}
	if p.terminal.palette[slot] != hex {
		clear(p.blended)
	}
	p.terminal.palette[slot] = hex
}

// TerminalPalette returns the live map; callers must not mutate it.
func (p *Palette) TerminalPalette() map[int]string { return p.terminal.palette }

func (p *Palette) SetDark(dark bool) { p.terminal.dark = dark }

func (p *Palette) IsDark() bool { return p.terminal.dark }

func (p *Palette) GetBlended(scope, component, role string, isSelected bool) style.Style {
	return p.GetBlendedCustom(scope, component, role, isSelected, p.blendRatio)
}

func (p *Palette) GetBlendedCustom(
	scope, component, role string,
	isSelected bool,
	ratio float64,
) style.Style {
	key := blendedCacheKey{paletteCacheKey{scope, component, role, isSelected}, ratio}
	if cached, ok := p.blended[key]; ok {
		return cached
	}
	s := p.get(scope, component, role, isSelected)
	background, backgroundSet := p.resolveBackground(paletteKeys(scope, component, role, isSelected))
	s = p.applyBackgroundBlend(s, background, backgroundSet, scope, component, ratio)
	p.blended[key] = s
	return s
}

func (p *Palette) BlendBackgroundCustom(
	s style.Style,
	scope, component string,
	ratio float64,
) style.Style {
	background, ok := ResolveTerminalColor(s.GetBackground(), p.terminal.palette)
	if !ok {
		return s
	}
	return p.applyBackgroundBlend(
		s,
		background,
		true,
		scope,
		component,
		ratio,
	)
}

func (p *Palette) applyBackgroundBlend(
	s style.Style,
	background string,
	backgroundSet bool,
	scope string,
	component string,
	ratio float64,
) style.Style {
	if ratio == 0 || !backgroundSet {
		return s
	}

	target := p.terminal.background
	if bg, ok := p.resolveBackground(paletteKeys(scope, component, "", false)); ok {
		target = resolveBlendTarget(bg, p.terminal.background, p.terminal.palette)
	} else if bg, ok := p.resolveBackground(paletteKeys(scope, component, "border", false)); ok {
		target = resolveBlendTarget(bg, p.terminal.background, p.terminal.palette)
	}
	if target == "" {
		return s
	}
	base := resolvePaletteColor(background, p.terminal.palette)
	blended, ok, err := blendHexColor(base, target, ratio)
	if err != nil || !ok {
		return s
	}

	return s.Background(parseColor(blended))
}

func resolveBlendTarget(value, terminalBackground string, terminalPalette map[int]string) string {
	if value == "default" {
		return terminalBackground
	}
	return resolvePaletteColor(value, terminalPalette)
}

func blendHexColor(base, target string, ratio float64) (string, bool, error) {
	baseRGB, ok, err := parseHexRGB(base)
	if err != nil || !ok {
		return "", ok, err
	}
	targetRGB, ok, err := parseHexRGB(target)
	if err != nil || !ok {
		return "", ok, err
	}

	var out [3]uint8
	for i := range out {
		a := float64(baseRGB[i]) / 255.0
		b := float64(targetRGB[i]) / 255.0
		blended := math.Sqrt((1-ratio)*math.Pow(a, 2) + ratio*math.Pow(b, 2))
		out[i] = uint8(math.Round(blended * 255))
	}

	return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2]), true, nil
}
