package skill

import (
	"testing"
	"testing/fstest"
)

func TestConstrainedNames(t *testing.T) {
	l := Loader{FS: fstest.MapFS{"note/SKILL.md": &fstest.MapFile{Data: []byte("---\nname: note\n---\nReview.")}}}
	if _, err := l.Load("note"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../note", "./note", "/note", "note/..", ""} {
		if _, err := l.Load(name); err == nil {
			t.Fatal(name)
		}
	}
}
