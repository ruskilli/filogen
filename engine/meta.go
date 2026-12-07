package engine

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Song metadata limits, in characters (runes).
const (
	MaxTitleLen       = 200
	MaxAuthorLen      = 200
	MaxLicenseLen     = 200
	MaxDescriptionLen = 4000
	MaxTags           = 32
	MaxTagLen         = 50
)

// CleanLine trims a single-line metadata value (title, author, license, tag).
func CleanLine(s string) string { return strings.TrimSpace(s) }

// CleanDescription trims a description and turns CRLF and CR line breaks into
// LF.
func CleanDescription(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

// ValidateLine checks a (cleaned) single-line value: at most max characters
// and no control characters.
func ValidateLine(name, v string, max int) error { return validateText(name, v, max, false) }

// ValidateDescription checks a (cleaned) description: at most
// MaxDescriptionLen characters and no control characters except newline.
func ValidateDescription(v string) error {
	return validateText("description", v, MaxDescriptionLen, true)
}

func validateText(name, v string, max int, multiline bool) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("engine: %s is not valid UTF-8", name)
	}
	if n := utf8.RuneCountInString(v); n > max {
		return fmt.Errorf("engine: %s is %d characters, at most %d allowed", name, n, max)
	}
	for _, r := range v {
		if unicode.IsControl(r) && !(multiline && r == '\n') {
			return fmt.Errorf("engine: %s contains the control character U+%04X", name, r)
		}
	}
	return nil
}

// ParseTags splits comma-separated text into tags: trimmed, without empty
// entries or case-insensitive duplicates.
func ParseTags(s string) []string { return CleanTags(strings.Split(s, ",")) }

// CleanTags trims tags and drops empty ones and case-insensitive duplicates.
// It returns nil when no tag is left.
func CleanTags(tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tags {
		t = CleanLine(t)
		k := strings.ToLower(t)
		if t == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

// FormatTags is the inverse of ParseTags.
func FormatTags(tags []string) string { return strings.Join(tags, ", ") }

// ValidateTags checks cleaned tags: at most MaxTags of at most MaxTagLen
// characters each, with no commas (the dialog separates tags with commas) and
// no control characters.
func ValidateTags(tags []string) error {
	if len(tags) > MaxTags {
		return fmt.Errorf("engine: %d tags, at most %d allowed", len(tags), MaxTags)
	}
	for _, t := range tags {
		if strings.Contains(t, ",") {
			return fmt.Errorf("engine: tag %q contains a comma", t)
		}
		if err := ValidateLine("tag", t, MaxTagLen); err != nil {
			return err
		}
	}
	return nil
}

// cleanMeta trims the metadata strings and normalises the timestamps to UTC
// whole seconds (the resolution of the file format).
func (s *Song) cleanMeta() {
	s.Title = CleanLine(s.Title)
	s.Author = CleanLine(s.Author)
	s.License = CleanLine(s.License)
	s.Description = CleanDescription(s.Description)
	s.Tags = CleanTags(s.Tags)
	s.Created = cleanTime(s.Created)
	s.Modified = cleanTime(s.Modified)
}

func cleanTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Time{}
	}
	return t.UTC().Truncate(time.Second)
}

// validateMeta checks the metadata as it would be saved (that is, trimmed).
func (s *Song) validateMeta() error {
	c := *s
	c.cleanMeta()
	for _, f := range []struct {
		name string
		v    string
		max  int
	}{{"title", c.Title, MaxTitleLen}, {"author", c.Author, MaxAuthorLen}, {"license", c.License, MaxLicenseLen}} {
		if err := ValidateLine(f.name, f.v, f.max); err != nil {
			return err
		}
	}
	if err := ValidateDescription(c.Description); err != nil {
		return err
	}
	return ValidateTags(c.Tags)
}

// Stamp records a save at time now: Created is set the first time (when it is
// still empty) and Modified is always set. Saving code calls it, never
// loading, rendering or exporting.
func (s *Song) Stamp(now time.Time) {
	now = cleanTime(now)
	if s.Created.IsZero() {
		s.Created = now
	}
	s.Modified = now
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return cleanTime(t).Format(time.RFC3339)
}

func parseTime(field, v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, &FiloError{Msg: fmt.Sprintf("%s %q is not an RFC 3339 timestamp", field, v)}
	}
	return cleanTime(t), nil
}
