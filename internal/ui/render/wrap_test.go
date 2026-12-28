package render

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestWrapLine(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		width int
		want  []string
	}{
		{name: "empty", line: "", width: 5, want: []string{""}},
		{name: "fits", line: "abcde", width: 5, want: []string{"abcde"}},
		{name: "breaks at the edge", line: "abcdefghijk", width: 5, want: []string{"abcde", "fghij", "k"}},
		{name: "keeps spaces", line: "abcde  gh", width: 5, want: []string{"abcde", "  gh"}},
		{name: "wide characters fill the row", line: "一二三四", width: 4, want: []string{"一二", "三四"}},
		{name: "wide characters do not fit at the edge", line: "一二三四五", width: 5, want: []string{"一二", "三四", "五"}},
		{name: "wide and narrow characters", line: "a一二三b四五", width: 4, want: []string{"a一", "二三", "b四", "五"}},
		{
			name:  "style is carried over",
			line:  "\x1b[31mabcd\x1b[mefgh",
			width: 3,
			want:  []string{"\x1b[31mabc", "\x1b[31md\x1b[mef", "gh"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, WrapLine(tt.line, tt.width))
			assert.Equal(t, len(tt.want), WrapHeight(tt.line, tt.width))
		})
	}
}

func TestWrapLineFollowsTheWidthMethod(t *testing.T) {
	t.Cleanup(func() {
		SetWidthMethod(ansi.WcWidth)
	})
	family := "👨‍👩‍👧"

	SetWidthMethod(ansi.WcWidth)
	assert.Equal(t, []string{family, family}, WrapLine(family+family, 6))

	SetWidthMethod(ansi.GraphemeWidth)
	assert.Equal(t, []string{family + family}, WrapLine(family+family, 6))
}
