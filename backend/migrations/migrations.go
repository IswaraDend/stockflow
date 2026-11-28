// Package migrations embeds the SQL files so tests apply exactly what the
// postgres container applies through docker-entrypoint-initdb.d.
package migrations

import (
	"embed"
	"io/fs"
	"sort"
)

//go:embed *.sql
var files embed.FS

const seedFile = "002_seed.sql"

// Schema returns every schema migration (everything except the seed), in order.
func Schema() ([]string, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []string
	for _, n := range names {
		if n == seedFile {
			continue
		}
		b, err := files.ReadFile(n)
		if err != nil {
			return nil, err
		}
		out = append(out, string(b))
	}
	return out, nil
}

// Seed returns the demo seed data.
func Seed() (string, error) {
	b, err := files.ReadFile(seedFile)
	return string(b), err
}
