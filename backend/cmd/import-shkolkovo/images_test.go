package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalImages(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	data := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`)
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, write := range []bool{false, true} {
		r := record{Metadata: map[string]any{"condition_parts": []any{"A < B", nil, "C"}, "local_images": []any{"pic.svg"}, "solution_local_images": []any{"pic.svg"}}}
		assets, err := prepareImages(&r, dir, root, write)
		if err != nil || len(assets) != 2 || assets[1].ArtifactKey != "solution_image_1" || !strings.Contains(r.Metadata["content_html"].(string), "A &lt; B<img>C") {
			t.Fatalf("%v %v", assets, err)
		}
		_, err = os.Stat(filepath.Join(root, assets[0].FilePath))
		if (err == nil) != write {
			t.Fatalf("unexpected file state %v", err)
		}
		r.Metadata["local_images"] = []any{"../pic.svg"}
		if _, err = prepareImages(&r, dir, root, write); err == nil {
			t.Fatal("unsafe path")
		}
	}
	if staticSVG([]byte("<svg><script/></svg>")) {
		t.Fatal("active image")
	}
}
