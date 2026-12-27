package main

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Check production imports at build time, without touching a device.
func TestFeatureDependencies(t *testing.T) {
	for _, feature := range []string{"lighting", "battery", "device"} {
		own := "gmmkctl/desktop/features/" + feature + "/"
		for _, layer := range []string{"ui", "domain", "data"} {
			files, err := filepath.Glob(filepath.Join("features", feature, layer, "*.go"))
			if err != nil || len(files) == 0 {
				t.Fatal("missing feature layer", feature, layer, err)
			}
			for _, file := range files {
				if strings.HasSuffix(file, "_test.go") {
					continue
				}
				f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
				if err != nil {
					t.Fatal(err)
				}
				for _, imp := range f.Imports {
					path, err := strconv.Unquote(imp.Path.Value)
					if err != nil {
						t.Fatal(err)
					}
					featureImport := strings.HasPrefix(path, "gmmkctl/desktop/features/")
					infrastructure := strings.HasPrefix(path, "gmmkctl/") || strings.HasPrefix(path, "github.com/wailsapp/") || strings.HasPrefix(path, "modernc.org/") || strings.HasPrefix(path, "database/sql")
					if featureImport && path != own+"domain" || layer == "domain" && infrastructure || layer == "ui" && infrastructure && path != own+"domain" {
						t.Errorf("%s imports %s across a layer boundary", file, path)
					}
				}
			}
		}
	}
}
