package profile

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed data/*.json
var builtinFS embed.FS

// Builtin adalah profil bawaan beserta dokumen JSON aslinya.
type Builtin struct {
	Doc     []byte
	Profile *Profile
}

// Builtins membaca semua profil bawaan dari binary.
func Builtins() ([]Builtin, error) {
	entries, err := fs.ReadDir(builtinFS, "data")
	if err != nil {
		return nil, err
	}
	out := make([]Builtin, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		doc, err := builtinFS.ReadFile(path.Join("data", e.Name()))
		if err != nil {
			return nil, err
		}
		p, err := Parse(doc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, Builtin{Doc: doc, Profile: p})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Profile.Vendor == out[j].Profile.Vendor {
			return out[i].Profile.Model < out[j].Profile.Model
		}
		return out[i].Profile.Vendor < out[j].Profile.Vendor
	})
	return out, nil
}
