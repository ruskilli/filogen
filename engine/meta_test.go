package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func fullMetaSong() *Song {
	s := DefaultSong()
	s.Title = "My Song"
	s.Author = "Ada"
	s.Description = "Line one.\nLine two \"quoted\" <b>."
	s.License = "CC-BY-4.0"
	s.Tags = []string{"lofi", "rainy day"}
	s.Created = time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	s.Modified = time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)
	return s
}

func TestMetaRoundTripEveryField(t *testing.T) {
	s := fullMetaSong()
	data, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"title": "My Song"`, `"author": "Ada"`, `"description": "Line one.\nLine two \"quoted\" <b>."`,
		`"license": "CC-BY-4.0"`, `"created": "2026-01-02T15:04:05Z"`, `"modified": "2026-03-04T10:00:00Z"`,
		`"lofi"`, `"rainy day"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("file lacks %s:\n%s", want, data[:400])
		}
	}
	got, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != s.Title || got.Author != s.Author || got.Description != s.Description || got.License != s.License ||
		strings.Join(got.Tags, "|") != "lofi|rainy day" || !got.Created.Equal(s.Created) || !got.Modified.Equal(s.Modified) {
		t.Fatalf("metadata changed: %+v", got)
	}
	again, err := MarshalFilo(got)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("not canonical (%v)", err)
	}
	// A clone keeps (and does not share) the tags.
	c := got.Clone()
	c.Tags[0] = "x"
	if got.Tags[0] != "lofi" {
		t.Fatal("Clone shares Tags")
	}
}

func TestMetaOmittedWhenEmptyAndOldFilesUnchanged(t *testing.T) {
	old := DefaultSong()
	old.Description = ""
	data, err := MarshalFilo(old)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"author", "description", "license", "tags", "created", "modified"} {
		if _, ok := m[k]; ok {
			t.Errorf("empty %s is written", k)
		}
	}
	if _, ok := m["title"]; !ok {
		t.Error("title missing")
	}
	// An old file (no metadata) reloads and re-saves byte for byte, and
	// loading does not stamp anything.
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Created.IsZero() || !s.Modified.IsZero() {
		t.Fatal("load set a timestamp")
	}
	again, _ := MarshalFilo(s)
	if !bytes.Equal(again, data) {
		t.Fatal("old file does not re-save unchanged")
	}
}

func TestStampRules(t *testing.T) {
	s := DefaultSong()
	t1 := time.Date(2026, 5, 6, 7, 8, 9, 123456789, time.FixedZone("x", 3600))
	s.Stamp(t1)
	if want := time.Date(2026, 5, 6, 6, 8, 9, 0, time.UTC); !s.Created.Equal(want) || !s.Modified.Equal(want) || s.Created.Location() != time.UTC {
		t.Fatalf("first stamp: %v %v", s.Created, s.Modified)
	}
	first := s.Created
	s.Stamp(t1.Add(time.Hour))
	if !s.Created.Equal(first) {
		t.Fatal("created changed on a later save")
	}
	if !s.Modified.Equal(first.Add(time.Hour)) {
		t.Fatalf("modified = %v", s.Modified)
	}
	// Marshal, render-style clones and reloads never touch them.
	data, _ := MarshalFilo(s)
	l, _ := UnmarshalFilo(data)
	c := l.Clone()
	if !c.Created.Equal(first) || !c.Modified.Equal(s.Modified) {
		t.Fatal("round trip changed timestamps")
	}
	// A file with only "created" keeps modified empty.
	l.Modified = time.Time{}
	d2, _ := MarshalFilo(l)
	if strings.Contains(string(d2), `"modified"`) || !strings.Contains(string(d2), `"created"`) {
		t.Fatal("expected only created")
	}
}

func TestMetaTimestampsParse(t *testing.T) {
	base := string(mustMarshal(t, DefaultSong()))
	with := func(extra string) []byte {
		return []byte(strings.Replace(base, `"bpm"`, extra+`"bpm"`, 1))
	}
	s, err := UnmarshalFilo(with(`"created": "2026-01-02T05:04:05+02:00",` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC); !s.Created.Equal(want) || s.Created.Location() != time.UTC {
		t.Fatalf("created = %v", s.Created)
	}
	for _, bad := range []string{`"created": "yesterday",`, `"modified": "2026-01-02",`} {
		_, err := UnmarshalFilo(with(bad + "\n"))
		if err == nil || !strings.Contains(err.Error(), "RFC 3339") {
			t.Errorf("%s accepted: %v", bad, err)
		}
	}
}

func mustMarshal(t *testing.T, s *Song) []byte {
	t.Helper()
	b, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMetaTrimmedOnLoadAndSave(t *testing.T) {
	s := DefaultSong()
	s.Title, s.Author, s.License = "  T  ", "\tA B \n", " x "
	s.Description = "\n a\r\nb\rc  \n"
	s.Tags = []string{" a ", "A", "", "b"}
	data := mustMarshal(t, s)
	got, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "T" || got.Author != "A B" || got.License != "x" || got.Description != "a\nb\nc" || strings.Join(got.Tags, ",") != "a,b" {
		t.Fatalf("%q %q %q %q %q", got.Title, got.Author, got.License, got.Description, got.Tags)
	}
}

func TestMetaValidation(t *testing.T) {
	long := func(n int) string { return strings.Repeat("é", n) }
	manyTags := make([]string, MaxTags+1)
	for i := range manyTags {
		manyTags[i] = string(rune('a'+i%26)) + strings.Repeat("x", i/26)
	}
	cases := []struct {
		name string
		mod  func(*Song)
		ok   bool
	}{
		{"title at limit", func(s *Song) { s.Title = long(MaxTitleLen) }, true},
		{"title over", func(s *Song) { s.Title = long(MaxTitleLen + 1) }, false},
		{"title padded over but trims to limit", func(s *Song) { s.Title = " " + long(MaxTitleLen) + " " }, true},
		{"author over", func(s *Song) { s.Author = long(MaxAuthorLen + 1) }, false},
		{"license over", func(s *Song) { s.License = long(MaxLicenseLen + 1) }, false},
		{"description at limit", func(s *Song) { s.Description = long(MaxDescriptionLen) }, true},
		{"description over", func(s *Song) { s.Description = long(MaxDescriptionLen + 1) }, false},
		{"description newline ok", func(s *Song) { s.Description = "a\nb\n\nc" }, true},
		{"description tab", func(s *Song) { s.Description = "a\tb" }, false},
		{"description NUL", func(s *Song) { s.Description = "a\x00b" }, false},
		{"title newline", func(s *Song) { s.Title = "a\nb" }, false},
		{"author escape", func(s *Song) { s.Author = "a\x1bb" }, false},
		{"license DEL", func(s *Song) { s.License = "a\x7fb" }, false},
		{"title bad utf8", func(s *Song) { s.Title = "a\xffb" }, false},
		{"too many tags", func(s *Song) { s.Tags = manyTags }, false},
		{"tag too long", func(s *Song) { s.Tags = []string{long(MaxTagLen + 1)} }, false},
		{"tag comma", func(s *Song) { s.Tags = []string{"a,b"} }, false},
		{"tag control", func(s *Song) { s.Tags = []string{"a\tb"} }, false},
	}
	for _, c := range cases {
		s := DefaultSong()
		c.mod(s)
		err := s.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s: Validate = %v", c.name, err)
		}
		_, merr := MarshalFilo(s)
		if (merr == nil) != c.ok {
			t.Errorf("%s: MarshalFilo = %v", c.name, merr)
		}
	}
	// The loader rejects the same files, with a FiloError.
	s := DefaultSong()
	good := string(mustMarshal(t, s))
	bad := strings.Replace(good, `"bpm"`, `"description": "a\u0007b", "bpm"`, 1)
	if _, err := UnmarshalFilo([]byte(bad)); err == nil {
		t.Fatal("control character accepted on load")
	} else if _, ok := err.(*FiloError); !ok {
		t.Fatalf("error type %T", err)
	}
	bad = strings.Replace(good, `"bpm"`, `"author": "`+strings.Repeat("x", MaxAuthorLen+1)+`", "bpm"`, 1)
	if _, err := UnmarshalFilo([]byte(bad)); err == nil {
		t.Fatal("long author accepted on load")
	}
}

func TestParseTags(t *testing.T) {
	got := ParseTags(" lofi, Rain ,,lofi,  night owl ")
	if FormatTags(got) != "lofi, Rain, night owl" {
		t.Fatalf("%q", got)
	}
	if ParseTags("  , ") != nil {
		t.Fatal("expected nil")
	}
}
