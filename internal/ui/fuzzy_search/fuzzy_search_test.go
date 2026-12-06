package fuzzy_search

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/sahilm/fuzzy"
	"github.com/stretchr/testify/assert"
)

type simpleSource []string

func (s simpleSource) Len() int {
	return len(s)
}

func (s simpleSource) String(i int) string {
	return s[i]
}

func TestRefinedSourceSearch_EmptyInputReturnsPrefix(t *testing.T) {
	src := &RefinedSource{Source: simpleSource{"one", "two", "three"}}

	matches := src.Search("", 2)

	if assert.Len(t, matches, 2) {
		assert.Equal(t, "one", matches[0].Str)
		assert.Equal(t, 0, matches[0].Index)
		assert.Equal(t, "two", matches[1].Str)
		assert.Equal(t, 1, matches[1].Index)
	}
}

func TestRefinedSourceSearch_RefinesAcrossTokens(t *testing.T) {
	src := &RefinedSource{Source: simpleSource{"abc", "bcd", "cde"}}

	matches := src.Search("ab cd", 5)

	assert.Empty(t, matches, "second token should filter previous matches, leaving none")
}

func TestHighlightMatched_StylesOnlyTheMatchedRunes(t *testing.T) {
	line := "héllo"
	match := fuzzy.Match{Str: line, MatchedIndexes: []int{1, 3}}
	matched := style.Style{}.Foreground(ansi.Red).Bold(true)

	dl := render.NewDisplayContext()
	HighlightMatched(dl.Text(0, 0, 0), line, match, style.Style{}, matched).Done()
	buf := render.NewScreenBuffer(5, 1)
	dl.Render(buf)

	assert.Equal(t, line, ansi.Strip(buf.Render()))
	for x := range 5 {
		want := uv.Style{}
		if x == 1 || x == 2 {
			want = matched.UV()
		}
		assert.Equal(t, want, buf.CellAt(x, 0).Style, "cell %d", x)
	}
}
