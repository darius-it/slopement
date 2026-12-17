package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"

	"slopement/model"
)

var writeFileClipboard = mygo.Clipboard.Write

func stageClipboardFile(m model.Media, data []byte) (publish func() error, cleanup func(), err error) {
	if len(data) > maxFile {
		return nil, nil, errors.New("file is too large")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, nil, err
	}
	root := filepath.Join(cache, "slopement", "clipboard")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, nil, err
	}
	pruneCopiedFiles(root, time.Now().Add(-24*time.Hour))
	dir, err := os.MkdirTemp(root, "copy-")
	if err != nil {
		return nil, nil, err
	}
	name := clipboardFileName(m)
	file := filepath.Join(dir, name)
	cleanup = func() {
		_ = os.Remove(file)
		_ = os.Remove(dir)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		cleanup()
		return nil, nil, err
	}
	item, err := transfer.FileData(file)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return func() error {
		return writeFileClipboard(item, mygo.ClipboardOptions{Concealed: m.Secret != "", OnRelease: func() {
			// A receiver can read the URI before it opens the file itself.
			time.AfterFunc(15*time.Minute, cleanup)
		}})
	}, cleanup, nil
}

func clipboardFileName(m model.Media) string {
	name := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, mediaFileName(m))
	name = strings.TrimRight(name, " .")
	if !filepath.IsLocal(name) || len(name) > 240 {
		return "file" + extensionOf(m.Mime)
	}
	return name
}

// A crash or exit can leave a copy behind before its release timer runs.
func pruneCopiedFiles(root string, before time.Time) {
	dirs, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, dir := range dirs {
		if !dir.IsDir() || !strings.HasPrefix(dir.Name(), "copy-") {
			continue
		}
		info, err := dir.Info()
		if err != nil || !info.ModTime().Before(before) {
			continue
		}
		path := filepath.Join(root, dir.Name())
		files, err := os.ReadDir(path)
		if err != nil {
			continue
		}
		// An app-created staging directory contains at most one regular file.
		if len(files) == 1 && files[0].Type().IsRegular() {
			_ = os.Remove(filepath.Join(path, files[0].Name()))
		}
		_ = os.Remove(path)
	}
}
