package revisions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPreviewObject(t *testing.T) {
	tests := []struct {
		name      string
		obj       textObject
		wantKind  string
		wantValue string
	}{
		{"plain bookmark", textObject{Kind: textObjectBookmark, Value: "exp/text-objects"}, "bookmark", `bookmarks(exact:"exp/text-objects")`},
		{"remote bookmark", textObject{Kind: textObjectBookmark, Value: "main", Remote: "origin"}, "bookmark", `remote_bookmarks(exact:"main", exact:"origin")`},
		{"quoted bookmark", textObject{Kind: textObjectBookmark, Value: `a "b"`, Remote: "origin"}, "bookmark", `remote_bookmarks(exact:"a \"b\"", exact:"origin")`},
		{"conflicted bookmark", textObject{Kind: textObjectBookmark, Value: "main", Conflicted: true}, "bookmark", `bookmarks(exact:"main")`},
		{"node is the revision", textObject{Kind: textObjectNode, Value: "○"}, "revision", "○"},
		{"other kind", textObject{Kind: textObjectAuthor, Value: "me"}, "author", "me"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			kind, value := previewObject(&tc.obj)
			assert.Equal(t, tc.wantKind, kind)
			assert.Equal(t, tc.wantValue, value)
		})
	}
}
