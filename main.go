// slopement is a minimal Matrix client drawn with MyGo's native UI.
//
// The window shows the sign-in screen (package login) over the Matrix
// backend, then the app (package app) on the signed-in account. For
// interface work only, SLOPEMENT_MOCK=1 boots the app on fake data (package
// model/mock) instead. The design kit's gallery (package gallery) opens
// from Debug → Component Gallery, in a window of its own.
package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"maunium.net/go/mautrix"

	"slopement/app"
	"slopement/gallery"
	"slopement/internal/dotenv"
	"slopement/login"
	"slopement/matrix"
	"slopement/picker"
	"slopement/platform"
	"slopement/sharetarget"
)

// trayIcon is the app's icon, for the tray ("Minimize to tray").
//
//go:embed resources/icon.png
var trayIcon []byte

// live is the account on screen: its source (the sync), its stores, and the
// cancel that ends the sync.
type live struct {
	src    *matrix.Source
	acc    *matrix.Account
	cancel context.CancelFunc
	user   string
}

func main() {
	// KLIPY_API_KEY and other local secrets, from .env (gitignored).
	if err := dotenv.Load(); err != nil {
		log.Printf("reading .env: %v", err)
	}
	platform.Install()
	startLogging()
	pick := picker.NewWithKey()

	// The window's content: the sign-in screen in login mode until a
	// session exists, then the app on the account.
	var a *app.App
	var lg *login.Login
	var signed bool
	root := func(c *ui.Context) {
		if lg == nil || signed {
			a.View(c)
		} else {
			lg.View(c)
		}
	}

	// The app signs in. The fake account (model/mock) is for developing the
	// interface only, and only with SLOPEMENT_MOCK=1: a build never starts on it.
	if os.Getenv("SLOPEMENT_MOCK") == "1" {
		a = newMockApp(pick)
	} else {
		lg = login.New()
	}

	app.TrayIcon = trayIcon
	useNativeMic() // voice messages, where the platform has a microphone module

	// Files handed to the app (Open with, the Dock icon, a command line) wait here
	// until there is an app on an account to ask "Send to…" in (sharein.go).
	var shareWin *mygo.Window
	flushShares := func() { // UI thread
		if a == nil || (lg != nil && !signed) {
			return
		}
		if s := takeShared(); len(s.Paths) > 0 || s.Text != "" {
			a.ReceiveShare(s)
		}
	}
	bringForward := func() {
		if shareWin != nil {
			shareWin.Update(func() {
				flushShares()
				shareWin.Show() // out of the tray, if it hid the window
				shareWin.Restore()
				shareWin.Focus()
			})
		}
	}
	mygo.App.OnOpenFile(func(path string) {
		addShared(app.Share{Paths: []string{path}})
		bringForward()
	})
	// Android's share sheet (and nothing elsewhere): files copied into the cache
	// for us, and words.
	sharetarget.OnShare(func(s sharetarget.Share) {
		in := app.Share{Text: s.Text, Temp: true}
		for _, f := range s.Files {
			in.Paths = append(in.Paths, f.Path)
		}
		addShared(in)
		bringForward()
	})
	// Windows and Linux start a new process for each file opened: the first one
	// keeps the window and gets the others' files. Not for a development build,
	// which must run beside an installed app.
	if os.Getenv(matrix.DevSecretsEnv) != "1" {
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
		mygo.App.OnSecondInstance(func([]string, string) {
			if shareWin != nil {
				shareWin.Update(func() { shareWin.Show(); shareWin.Restore(); shareWin.Focus() })
			}
		})
	}
	// MyGo delivers native clicks on the main thread, possibly before
	// WhenReady (e.g. a macOS banner that launches the app). Capture there,
	// not in a queued Window.Update that may run after an account switch.
	var noticeClicks notificationClicks
	var noticeAccount string // active or currently opening account
	var addingAccount bool
	var noticeSessions []*matrix.Session
	if lg != nil {
		noticeSessions, _ = matrix.Sessions()
	}
	flushNotification := func() {
		if a != nil && signed {
			if id, deadline := noticeClicks.take(noticeAccount, time.Now()); id != "" {
				a.OpenNotificationUntil(id, deadline)
			}
		}
	}
	mygo.App.OnNotificationClick(func(id string) {
		if lg != nil && !addingAccount {
			active := ""
			if signed {
				active = noticeAccount
			}
			if noticeClicks.capture(id, time.Now(), noticeSessions, active) {
				flushNotification()
			}
		}
		if shareWin != nil {
			shareWin.Show() // out of the tray, if it hid the window
			shareWin.Restore()
			shareWin.Focus()
			shareWin.Invalidate()
		}
	})
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(platform.Window(mygo.WindowOptions{
			Title:     "slopement",
			Width:     1280,
			Height:    860,
			MinWidth:  360,
			MinHeight: 480,
			// The kit's Bg, light and dark, so the window opens without a flash.
			BackgroundColor: "light-dark(#FCFCFD, #121116)",
			StateKey:        "main",
			Content:         ui.View(root),
		}))

		shareWin = win
		setMenu := func() { mygo.App.SetMenu(platform.MenuBar(a.Actions(), win.Update)) }

		// Debug → Component Gallery: the kit's gallery, in its own window
		// (one at a time).
		var gwin *mygo.Window
		openGallery := func() {
			if gwin != nil {
				gwin.Focus()
				return
			}
			g := gallery.NewWith(pick)
			gwin = mygo.NewWindow(platform.Window(mygo.WindowOptions{
				Title: "slopement · Component Gallery", Width: 1280, Height: 860, MinWidth: 360, MinHeight: 480,
				BackgroundColor: "light-dark(#FCFCFD, #121116)", StateKey: "gallery",
				Content: ui.View(g.View),
			}))
			g.Attach(gwin)
			gwin.OnClose(func(*mygo.CloseEvent) { gwin = nil })
		}

		if lg != nil {
			lg.SetUpdate(win.Update)

			// The account on screen, if any: what is stopped to switch.
			var cur *live
			var entries []app.AccountEntry // the menu's list, kept so it is not read from disk per frame
			refresh := func() {
				entries = entries[:0]
				sessions, _ := matrix.Sessions()
				noticeSessions = sessions
				for _, s := range sessions {
					entries = append(entries, app.AccountEntry{
						User: string(s.UserID), Server: s.ServerName,
						Current: cur != nil && cur.user == string(s.UserID),
					})
				}
				sort.Slice(entries, func(i, j int) bool { return entries[i].User < entries[j].User })
			}
			// stop puts the account on screen away: its sync ends, what it
			// learned is on disk, its stores and lock are released.
			stop := func() {
				if cur == nil {
					return
				}
				cur.cancel()
				cur.src.Flush()
				a.SaveState()
				a.CancelNotificationVisit()
				a.Detach()
				cur.acc.Close()
				cur = nil
			}
			var openAccount func(s *matrix.Session, client *mautrix.Client)
			find := func(user string) *matrix.Session {
				sessions, _ := matrix.Sessions()
				for _, s := range sessions {
					if string(s.UserID) == user {
						return s
					}
				}
				return nil
			}
			accounts := &app.Accounts{
				List: func() []app.AccountEntry { return entries },
				Switch: func(user string) {
					if s := find(user); s != nil {
						noticeClicks.clear()
						openAccount(s, nil)
					}
				},
				Add: func() {
					// The sign-in over the running app, with a way back.
					noticeClicks.clear()
					a.CancelNotificationVisit()
					addingAccount = true
					lg.BeginAdd(func() { signed, addingAccount = cur != nil, false })
					signed = false
				},
				Remove: func(user string) {
					s := find(user)
					if s == nil {
						return
					}
					wasCurrent := cur != nil && cur.user == user
					if wasCurrent || noticeClicks.owner == user {
						noticeClicks.selectAccount("")
					}
					if wasCurrent {
						stop()
						noticeAccount = ""
					}
					if err := s.Delete(); err != nil {
						log.Printf("removing %s: %v", user, err)
					}
					refresh()
					if wasCurrent {
						// On to another account if there is one, else the sign-in.
						lg.EndAdd()
						signed = false
						lg.Reload()
						if len(noticeSessions) != 0 {
							openAccount(noticeSessions[0], nil)
						}
					}
				},
			}

			// openAccount shows an account: the stores, the client and the
			// sync loop are opened off the UI thread, then the window swaps
			// to the app on the account, with the loop running.
			openAccount = func(s *matrix.Session, client *mautrix.Client) {
				noticeAccount = string(s.UserID)
				noticeClicks.selectAccount(noticeAccount)
				addingAccount = false
				lg.BeginOpen()
				stop()
				signed = false
				go func() {
					ctx := context.Background()
					cli := client
					if cli == nil {
						var err error
						cli, err = matrix.Dial(ctx, s)
						if err != nil {
							lg.Fail(savedLoginFailure(err))
							return
						}
					}
					acc, err := matrix.Open(ctx, s.UserID, s.DeviceID)
					if err != nil {
						if errors.Is(err, matrix.ErrLocked) {
							lg.Fail("This account is already open in another slopement window. Quit that one and sign in here again.")
							return
						}
						lg.Fail("Opening the account failed: " + err.Error())
						return
					}
					src, err := matrix.NewSynced(ctx, acc, cli)
					if err != nil {
						acc.Close()
						lg.Fail("Preparing the sync failed: " + err.Error())
						return
					}
					win.Update(func() {
						a = app.New(src, pick)
						// Preferences, recents and drafts come back with the
						// account; opening a room is a separate action.
						if dir, err := matrix.AccountDir(string(s.UserID)); err == nil {
							a.SetStatePath(filepath.Join(dir, "ui.json"))
						}
						a.OpenGallery = openGallery
						a.Attach(win)
						a.MenuChanged = setMenu
						// The next launch opens this account on its own.
						_ = matrix.SetLastUsed(string(s.UserID))
						syncCtx, cancel := context.WithCancel(context.Background())
						cur = &live{src: src, acc: acc, cancel: cancel, user: string(s.UserID)}
						refresh()
						a.SetAccounts(accounts)
						lg.EndAdd()
						lg.Reload()
						signed = true
						setMenu()
						src.Start(syncCtx)
						flushNotification()
						flushShares() // a file the app was opened with
					})
				}()
			}
			lg.OnSignedIn = openAccount
			// What the sync learned is on disk before the window goes (the
			// cache also writes a second after every change, so a crash
			// loses at most that).
			win.OnClose(func(*mygo.CloseEvent) {
				if cur != nil {
					cur.src.Flush()
					a.SaveState()
				}
			})
			// Back from the background (a phone unlocked, the app switched
			// to) or from sleep: a sync the system froze starts again at once,
			// rather than the offline bar waiting out its retries
			// (matrix/wake.go; a healthy sync is left alone).
			wake := func() {
				win.Update(func() {
					if cur != nil {
						cur.src.Wake()
					}
				})
			}
			mygo.App.OnDidBecomeActive(wake)
			mygo.Power.OnResume(wake)
			// The account used last opens on its own: the sign-in shows only
			// when there is none, or it cannot be opened.
			if s := noticeClicks.startup(time.Now(), noticeSessions); s != nil {
				openAccount(s, nil)
			} else if len(noticeSessions) != 0 {
				// Name the account before authentication starts, so even a click
				// during wallet unlock is bound to the account being opened.
				openAccount(noticeSessions[0], nil)
			}
		} else {
			a.OpenGallery = openGallery
			a.Attach(win)
			a.MenuChanged = setMenu
			setMenu()
			flushShares()
		}
	})
	app.BindCalls() // the call page's bridge (app/callsession.go)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func savedLoginFailure(err error) string {
	switch {
	case errors.Is(err, matrix.ErrNoToken):
		return "Sign in again — this login has no token."
	case errors.Is(err, matrix.ErrKeychain):
		return "The system keychain would not give the saved login. " + matrix.KeychainHelp()
	default:
		return "The saved login could not be read — sign in again."
	}
}
