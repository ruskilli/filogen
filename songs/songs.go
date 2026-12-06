// Package songs embeds the example songs (*.filo) that ship with filogen.
package songs

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

//go:embed *.filo
var files embed.FS

// Example is one embedded song. Name is the file name without ".filo" and is
// what Open and the -example flag take; Title is for display.
type Example struct {
	Name  string
	Title string
}

// List returns the embedded songs sorted by name.
func List() []Example {
	entries, _ := fs.ReadDir(files, ".")
	var out []Example
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".filo")
		data, _ := files.ReadFile(e.Name())
		out = append(out, Example{Name: name, Title: title(name, data)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Open returns the raw .filo bytes of the example called name.
func Open(name string) ([]byte, error) {
	data, err := files.ReadFile(name + ".filo")
	if err != nil {
		return nil, fmt.Errorf("unknown example %q", name)
	}
	return data, nil
}

// title is the song's own "title" field, else the file name with dashes and
// underscores turned into spaces.
func title(name string, data []byte) string {
	var f struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(data, &f) == nil && strings.TrimSpace(f.Title) != "" {
		return f.Title
	}
	return strings.NewReplacer("-", " ", "_", " ").Replace(name)
}
