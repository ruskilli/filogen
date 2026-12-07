package main

import (
	"regexp"
	"testing"
)

// TestJobNumbersUnique guards against two jobs sharing a number prefix (or
// file name) across main.go and the jobs_*.go files.
func TestJobNumbersUnique(t *testing.T) {
	num := regexp.MustCompile(`^(\d\d[a-z]?)-`)
	numbers := map[string]string{}
	files := map[string]bool{}
	for _, j := range append(jobs(), extraJobs...) {
		if files[j.file] {
			t.Errorf("duplicate file name %s", j.file)
		}
		files[j.file] = true
		m := num.FindStringSubmatch(j.file)
		if m == nil {
			t.Errorf("%s: missing number prefix", j.file)
			continue
		}
		if prev, ok := numbers[m[1]]; ok {
			t.Errorf("number %s used by both %s and %s", m[1], prev, j.file)
		}
		numbers[m[1]] = j.file
	}
}
