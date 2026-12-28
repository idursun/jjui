package render

import (
	"iter"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// WrapHeight returns how many rows a line takes up when wrapped at width
// columns.
func WrapHeight(line string, width int) int {
	if width <= 0 || StringWidth(line) <= width {
		return 1
	}
	rows := 1
	for _, breaks := range wrapSequences(line, width, nil) {
		if breaks {
			rows++
		}
	}
	return rows
}

// WrapLine breaks a line, which may carry escape sequences, into the rows it
// takes up when wrapped at width columns. Each row carries the style that was
// open where it starts.
func WrapLine(line string, width int) []string {
	if width <= 0 || StringWidth(line) <= width {
		return []string{line}
	}
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	var (
		rows  []string
		row   strings.Builder
		style uv.Style
	)
	for seq, breaks := range wrapSequences(line, width, p) {
		if breaks {
			rows = append(rows, row.String())
			row.Reset()
			if !style.IsZero() {
				row.WriteString(style.String())
			}
		}
		row.WriteString(seq)
		if ansi.HasCsiPrefix(seq) && p.Command() == 'm' {
			uv.ReadStyle(p.Params(), &style)
		}
	}
	return append(rows, row.String())
}

// wrapSequences yields the characters and escape sequences of a line, and
// whether each one starts a new row. A wide character that would cross the
// edge starts the next row, so a row can be a column short.
func wrapSequences(line string, width int, p *ansi.Parser) iter.Seq2[string, bool] {
	return func(yield func(string, bool) bool) {
		x := 0
		var state byte
		for len(line) > 0 {
			seq, w, n, next := widthMethod.DecodeSequenceInString(line, state, p)
			breaks := x+w > width
			if breaks {
				x = 0
			}
			if !yield(seq, breaks) {
				return
			}
			x += w
			line, state = line[n:], next
		}
	}
}
