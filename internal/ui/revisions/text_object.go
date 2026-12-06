package revisions

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/render"
)

const (
	textObjectNode        = "node"
	textObjectChangeId    = "change_id"
	textObjectCommitId    = "commit_id"
	textObjectAuthor      = "author"
	textObjectTimestamp   = "timestamp"
	textObjectBookmark    = "bookmark"
	textObjectTag         = "tag"
	textObjectDescription = "description"
	textObjectDivergent   = "divergent"
	textObjectConflict    = "conflict"
	textObjectWorkspace   = "workspace"
	textObjectFile        = "file"
	textObjectElided      = "elided"
)

type textObject struct {
	Kind  string
	Value string
	// Index is the ordinal of the object among objects of the same kind.
	Index int
	// Remote and Conflicted are only set for bookmarks and tags.
	Remote     string
	Conflicted bool
	line       int
	x          int
	// width spans the object on its first line.
	width int
}

// checkedObject identifies a checked object in a way that, unlike its position
// in the row, survives a refresh.
type checkedObject struct {
	kind     string
	commitId string
	changeId string
	name     string
	remote   string
}

func checkedRevision(commit *jj.Commit) checkedObject {
	return checkedObject{kind: textObjectNode, commitId: commit.CommitId}
}

// checkedFile is keyed by change id because details actions rewrite the commit id.
func checkedFile(changeId, path string) checkedObject {
	return checkedObject{kind: textObjectFile, changeId: changeId, name: path}
}

// checkedRef identifies a bookmark or a tag.
func checkedRef(kind, name, remote string) checkedObject {
	return checkedObject{kind: kind, name: name, remote: remote}
}

// checkedObjectFor returns the identity under which o is painted as checked.
func checkedObjectFor(o textObject, commit *jj.Commit) (checkedObject, bool) {
	switch o.Kind {
	case textObjectNode, textObjectChangeId:
		return checkedRevision(commit), true
	case textObjectBookmark, textObjectTag:
		return checkedRef(o.Kind, o.Value, o.Remote), true
	case textObjectDescription, textObjectAuthor, textObjectTimestamp:
		return checkedObject{kind: o.Kind, commitId: commit.CommitId}, true
	}
	return checkedObject{}, false
}

// textObjectKind maps a `--color=debug` labelled segment to the kind of text
// object it belongs to.
func textObjectKind(segment *screen.Segment) string {
	switch {
	case segment.HasLabel("elided"):
		return textObjectElided
	case segment.HasLabel("node"):
		return textObjectNode
	case segment.HasLabel("change_id"), segment.HasLabel("change_offset"):
		return textObjectChangeId
	case segment.HasLabel("commit_id"):
		return textObjectCommitId
	case segment.HasLabel("timestamp"):
		return textObjectTimestamp
	case segment.HasLabel("author"):
		return textObjectAuthor
	case segment.HasLabel("bookmarks"), segment.HasLabel("local_bookmarks"), segment.HasLabel("remote_bookmarks"):
		return textObjectBookmark
	case segment.HasLabel("tags"):
		return textObjectTag
	case segment.HasLabel("description"):
		return textObjectDescription
	case segment.HasLabel("divergent"):
		return textObjectDivergent
	case segment.HasLabel("conflict"):
		return textObjectConflict
	case segment.HasLabel("working_copies"):
		return textObjectWorkspace
	}
	return ""
}

func textObjectsForRow(row parser.Row) []textObject {
	return textObjectsForRowInto(nil, row)
}

// textObjectsForRowInto is textObjectsForRow reusing buf's memory.
func textObjectsForRowInto(buf []textObject, row parser.Row) []textObject {
	objects := buf[:0]
	counts := map[string]int{}
	last := func() *textObject {
		if len(objects) == 0 {
			return nil
		}
		return &objects[len(objects)-1]
	}
	add := func(kind, text string, line, x int) {
		objects = append(objects, textObject{Kind: kind, Value: text, Index: counts[kind], line: line, x: x, width: render.StringWidth(text)})
		counts[kind]++
	}
	extend := func(o *textObject, line, start int, text string) {
		if o.line == line {
			o.width = start + render.StringWidth(text) - o.x
		}
	}

	gap := false
	for lineIndex, line := range row.Lines {
		x := 0
		for _, segments := range [2][]*screen.Segment{line.Gutter.Segments, line.Segments} {
			for _, segment := range segments {
				width := render.StringWidth(segment.Text)
				kind := textObjectKind(segment)
				text := strings.TrimSpace(segment.Text)
				if kind == "" || text == "" {
					gap = gap || segment.Text != ""
					x += width
					continue
				}
				joinWithSpace := gap
				gap = false
				start := x + render.StringWidth(segment.Text[:strings.Index(segment.Text, text)])
				x += width

				// Workspaces sharing a working-copy commit render as "a@ b@" in one
				// segment; the value is the name without the @.
				if kind == textObjectWorkspace {
					pos := start
					for name := range strings.SplitSeq(text, " ") {
						if name != "" {
							add(kind, strings.TrimSuffix(name, "@"), lineIndex, pos)
							objects[len(objects)-1].width = render.StringWidth(name)
						}
						pos += render.StringWidth(name) + 1
					}
					continue
				}

				// Bookmarks and tags render as a name followed by @remote and
				// markers such as ?? or *.
				if kind == textObjectBookmark || kind == textObjectTag {
					prev := last()
					switch {
					case segment.HasLabel("name"):
						add(kind, text, lineIndex, start)
						objects[len(objects)-1].Value = jj.UnquoteRefName(text)
					case prev == nil || prev.Kind != kind:
					default:
						extend(prev, lineIndex, start, text)
						if segment.HasLabel("remote") {
							prev.Remote = jj.UnquoteRefName(text)
						} else if text == "??" {
							prev.Conflicted = true
						}
					}
					continue
				}
				// Consecutive spans of the same kind (e.g. the local part, @ and the
				// domain of an email) form one object.
				if prev := last(); prev != nil && prev.Kind == kind && kind != textObjectNode && (kind != textObjectElided || prev.line == lineIndex) {
					if prev.line != lineIndex {
						prev.Value += "\n"
					} else if joinWithSpace {
						prev.Value += " "
					}
					prev.Value += text
					extend(prev, lineIndex, start, text)
					continue
				}
				add(kind, text, lineIndex, start)
			}
		}
	}
	return objects
}

// resolveTextObject finds the object matching the wanted kind and index,
// falling back to another object of the same kind and then to the node.
func resolveTextObject(objects []textObject, kind string, index int) *textObject {
	var sameKind, node *textObject
	for i := range objects {
		o := &objects[i]
		if o.Kind == kind && o.Index == index {
			return o
		}
		if o.Kind == kind && sameKind == nil {
			sameKind = o
		}
		if o.Kind == textObjectNode && node == nil {
			node = o
		}
	}
	if sameKind != nil {
		return sameKind
	}
	return node
}

func textObjectCursor() *tea.Cursor {
	cursor := tea.NewCursor(0, 0)
	cursor.Shape = tea.CursorBlock
	cursor.Blink = false
	return cursor
}
