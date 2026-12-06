package songs_test

import (
	"testing"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
)

func TestExamplesLoadAndValidate(t *testing.T) {
	list := songs.List()
	if len(list) < 3 {
		t.Fatalf("only %d examples embedded", len(list))
	}
	for _, ex := range list {
		if ex.Title == "" {
			t.Errorf("%s: empty title", ex.Name)
		}
		data, err := songs.Open(ex.Name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := engine.UnmarshalFilo(data)
		if err != nil {
			t.Fatalf("%s: %v", ex.Name, err)
		}
		if err := engine.New().SetSong(s); err != nil {
			t.Errorf("%s: %v", ex.Name, err)
		}
	}
	if _, err := songs.Open("nope"); err == nil {
		t.Fatal("Open of unknown name succeeded")
	}
}
