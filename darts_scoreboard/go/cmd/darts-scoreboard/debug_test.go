package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestDebugCaptureDropsOldest(t *testing.T) {
	dir := t.TempDir()
	touch := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The oldest by time sorts last by name.
	touch("rejected-20261201-000000.png")
	for i := 1; i < debugMax; i++ {
		touch(fmt.Sprintf("caption-20261202-%06d.png", i))
	}
	touch("notes.png")
	newDebugCapture(dir).save(image.NewRGBA(image.Rect(0, 0, 2, 2)), "missing")
	files, _ := filepath.Glob(filepath.Join(dir, "*-*.png"))
	if len(files) != debugMax {
		t.Errorf("%d captures, want %d", len(files), debugMax)
	}
	if _, err := os.Stat(filepath.Join(dir, "rejected-20261201-000000.png")); err == nil {
		t.Error("oldest capture still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.png")); err != nil {
		t.Error("a file of another kind was deleted")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "missing-*.png")); len(m) != 1 {
		t.Errorf("new captures: %v", m)
	}
}
