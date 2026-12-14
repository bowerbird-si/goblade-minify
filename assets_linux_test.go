package minify

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAssetRefusesFIFO(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "resources")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(path, "pipe.css"), 0600); err != nil {
		t.Fatal(err)
	}
	asset, err := ServeAsset("pipe.css", DefaultAssetSettings(base))
	if !errors.Is(err, ErrAssetNotFound) {
		if asset.Body != nil {
			asset.Body.Close()
		}
		t.Fatal("served a FIFO", err)
	}
}
