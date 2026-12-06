package fuzzy_search

import (
	"strings"
	"unicode/utf8"

	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/sahilm/fuzzy"
)

type RefinedSource struct {
	Source  fuzzy.Source
	matches fuzzy.Matches
}

// each space on input creates a refined search: filtering on previous matches
func (fzf *RefinedSource) Search(input string, max int) fuzzy.Matches {
	input = strings.TrimSpace(input)
	if len(input) == 0 {
		fzf.matches = fuzzy.Matches{}
		flen := fzf.Source.Len()
		for i := range max {
			if i == flen {
				return fzf.matches
			}
			fzf.matches = append(fzf.matches, fuzzy.Match{
				Index: i,
				Str:   fzf.Source.String(i),
			})
		}
		return fzf.matches
	}
	for i, input := range strings.Fields(input) {
		if i == 0 {
			fzf.matches = fuzzy.FindFrom(input, fzf.Source)
		} else {
			matches := fuzzy.Matches{}
			for _, m := range fuzzy.FindFrom(input, fzf) {
				prev := fzf.matches[m.Index]
				matches = append(matches, fuzzy.Match{
					Str:            m.Str,
					MatchedIndexes: m.MatchedIndexes,
					Score:          m.Score,
					Index:          prev.Index,
				})
			}
			fzf.matches = matches
		}
	}
	return fzf.matches
}

func (fzf *RefinedSource) Len() int {
	return len(fzf.matches)
}

func (fzf *RefinedSource) String(i int) string {
	match := fzf.matches[i]
	return fzf.Source.String(match.Index)
}

// HighlightMatched writes line in lineStyle with its matched runes in
// matchStyle. Adapted from gum/filter.go.
func HighlightMatched(tb *render.TextBuilder, line string, match fuzzy.Match, lineStyle, matchStyle style.Style) *render.TextBuilder {
	if len(match.MatchedIndexes) == 0 {
		return tb.Styled(line, lineStyle)
	}

	last := 0
	for _, rng := range matchedRanges(match.MatchedIndexes) {
		start := min(rng[0], len(line))
		if start > last {
			tb.Styled(line[last:start], lineStyle)
		}

		_, size := utf8.DecodeRuneInString(line[start:])
		end := min(rng[1]+size, len(line))
		if end > start {
			tb.Styled(line[start:end], matchStyle)
		}
		last = end
	}
	if last < len(line) {
		tb.Styled(line[last:], lineStyle)
	}
	return tb
}

func matchedRanges(in []int) [][2]int {
	current := [2]int{in[0], in[0]}
	if len(in) == 1 {
		return [][2]int{current}
	}
	var out [][2]int
	for i := 1; i < len(in); i++ {
		if in[i] == current[1]+1 {
			current[1] = in[i]
		} else {
			out = append(out, current)
			current = [2]int{in[i], in[i]}
		}
	}
	out = append(out, current)
	return out
}
