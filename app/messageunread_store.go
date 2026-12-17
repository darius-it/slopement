package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// unreadStoreWrite has one owner on the UI thread. The worker publishes err
// before closing done. The next frame acknowledges completion without waiting.
type unreadStoreWrite struct {
	room  string
	marks map[string]unreadBookmark
	done  chan struct{}
	err   error
}

func (a *App) unreadStorePath() string {
	return filepath.Join(filepath.Dir(a.statePath), "unread-markers.json")
}

func (a *App) loadUnreadStore() {
	if a.statePath == "" {
		return
	}
	data, err := os.ReadFile(a.unreadStorePath())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var marks map[string]unreadBookmark
	if err == nil {
		err = json.Unmarshal(data, &marks)
	}
	if err != nil {
		// Never replace an unreadable snapshot with an assumed empty map.
		a.unreadStoreBlocked = true
		a.toast = "Couldn't load unread markers. Reopen the account to try again."
		return
	}
	a.messageUnread = marks
	a.sc = srcCache{}
}

func (a *App) saveUnreadBookmark(room string, mark unreadBookmark) {
	if a.unreadWrite != nil {
		a.toast = "An unread marker change is still saving. Try again when it finishes."
		return
	}
	if a.unreadStoreBlocked {
		a.toast = "Couldn't load unread markers. Reopen the account to try again."
		return
	}
	next := maps.Clone(a.messageUnread)
	if next == nil {
		next = make(map[string]unreadBookmark)
	}
	if mark.Event == "" {
		delete(next, room)
	} else {
		next[room] = mark
	}
	if a.statePath == "" {
		a.applyUnreadBookmarks(room, next) // mock/session without an account store
		return
	}
	w := &unreadStoreWrite{room: room, marks: next, done: make(chan struct{})}
	a.unreadWrite = w
	a.toast = "Saving unread marker change…"
	path, wake := a.unreadStorePath(), a.runUI
	write := writeUnreadStore
	if a.writeUnreadStoreForTest != nil {
		write = a.writeUnreadStoreForTest
	}
	go func() {
		w.err = write(path, next)
		close(w.done)
		if wake != nil {
			wake(func() {})
		} // a frame, even if idle
	}()
}

func (a *App) finishUnreadWrite(c *ui.Context) {
	w := a.unreadWrite
	if w == nil {
		return
	}
	select {
	case <-w.done:
		a.unreadWrite = nil
		if w.err != nil {
			// Keep the previous confirmed snapshot in the UI and on disk. A fresh
			// set/clear retries against that snapshot, not against failed intent.
			log.Printf("unread marker: could not save: %T", w.err)
			a.toast = "Couldn't save the unread marker change. Try again."
		} else {
			a.applyUnreadBookmarks(w.room, w.marks)
			if w.marks[w.room].Event == "" {
				a.toast = "Unread marker cleared"
			} else {
				a.toast = "Unread marker saved on this device"
			}
		}
		c.Invalidate()
	default:
	}
}

func (a *App) applyUnreadBookmarks(room string, marks map[string]unreadBookmark) {
	a.stopUnreadSeek(room)
	a.messageUnread = marks
	a.sc = srcCache{}
}

// Replace the account snapshot only once its private temporary file is
// complete. A failed operation before rename leaves the previous file intact.
func writeUnreadStore(path string, marks map[string]unreadBookmark) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".unread-markers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(marks); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
