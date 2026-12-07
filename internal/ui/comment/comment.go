package comment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type lineRange struct {
	Start int
	End   int
}

type Comment struct {
	ID       int
	ChangeID string
	File     string
	OldLines lineRange
	NewLines lineRange
	Snippet  string
	Text     string
}

type commentStore struct {
	items   []Comment
	nextID  int
	version uint64
}

func (s *commentStore) Add(comment Comment) Comment {
	s.nextID++
	comment.ID = s.nextID
	s.items = append(s.items, comment)
	s.version++
	return comment
}

func (s *commentStore) Find(id int) (Comment, bool) {
	index := s.index(id)
	if index < 0 {
		return Comment{}, false
	}
	return s.items[index], true
}

func (s *commentStore) UpdateComment(id int, comment string) bool {
	index := s.index(id)
	if index < 0 {
		return false
	}
	s.items[index].Text = comment
	s.version++
	return true
}

func (s *commentStore) Remove(id int) bool {
	index := s.index(id)
	if index < 0 {
		return false
	}
	s.items = slices.Delete(s.items, index, index+1)
	s.version++
	return true
}

func (s *commentStore) Clear() int {
	count := len(s.items)
	s.items = nil
	if count > 0 {
		s.version++
	}
	return count
}

func (s *commentStore) All() []Comment {
	return s.items
}

func (s *commentStore) countRevision(changeID string) int {
	count := 0
	for _, comment := range s.items {
		if comment.ChangeID == changeID {
			count++
		}
	}
	return count
}

func (s *commentStore) ForFile(changeID, file string) []Comment {
	var comments []Comment
	for _, comment := range s.items {
		if comment.ChangeID == changeID && comment.File == file {
			comments = append(comments, comment)
		}
	}
	return comments
}

func (s *commentStore) index(id int) int {
	return slices.IndexFunc(s.items, func(comment Comment) bool {
		return comment.ID == id
	})
}

func formatCommentsMarkdown(comments []Comment) string {
	var out strings.Builder
	for index, comment := range comments {
		if index > 0 {
			out.WriteString("\n\n")
		}
		locations := make([]string, 0, 2)
		if comment.OldLines.Start != 0 || comment.OldLines.End != 0 {
			locations = append(locations, "old "+formatLineRange(comment.OldLines))
		}
		if comment.NewLines.Start != 0 || comment.NewLines.End != 0 {
			locations = append(locations, "new "+formatLineRange(comment.NewLines))
		}
		if len(locations) == 0 {
			locations = append(locations, "line 0")
		}

		out.WriteString(fmt.Sprintf("### @%s (%s)", comment.File, strings.Join(locations, ", ")))
		out.WriteString("\n\n")
		out.WriteString("```diff\n")
		out.WriteString(comment.Snippet)
		out.WriteString("\n```\n\n")
		out.WriteString(comment.Text)
	}
	return out.String()
}

func formatLineRange(lines lineRange) string {
	if lines.Start == 0 && lines.End == 0 {
		return "0"
	}
	if lines.End == 0 {
		lines.End = lines.Start
	}
	if lines.Start == lines.End {
		return strconv.Itoa(lines.Start)
	}
	return fmt.Sprintf("%d-%d", lines.Start, lines.End)
}
