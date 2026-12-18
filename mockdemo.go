package main

import (
	"time"

	"slopement/app"
	"slopement/model"
	"slopement/model/mock"
	"slopement/picker"
)

// mockDemo gives the fake account (SLOPEMENT_MOCK=1) the things only a real
// sign-in has, so the profile popup shows its whole menu when developing the
// interface: a presence choice and two saved accounts. Nothing is stored.
type mockDemo struct {
	model.Source
	presence model.SyncPresence
	name     string
}

// Me carries a display name changed in the popup; nothing is stored.
func (m *mockDemo) Me() model.Person {
	me := m.Source.Me()
	if m.name != "" {
		me.Name = m.name
	}
	return me
}

func (m *mockDemo) SetDisplayName(name string, done func(string)) {
	m.name = name
	done("")
}

func (m *mockDemo) SetAvatar(model.File, func(string)) {}
func (m *mockDemo) RemoveAvatar(done func(string))      { done("") }

func (m *mockDemo) SyncPresence() model.SyncPresence { return m.presence }

func (m *mockDemo) SetSyncPresence(p model.SyncPresence) bool {
	m.presence = p
	return true
}

func newMockApp(pick *picker.Controller) *app.App {
	src := mock.New(time.Now())
	src.Realistic(time.Now())
	a := app.New(&mockDemo{Source: src}, pick)
	me := src.Me().ID
	a.SetAccounts(&app.Accounts{
		List: func() []app.AccountEntry {
			return []app.AccountEntry{
				{User: me, Server: "matrix.org", Current: true},
				{User: "@robin.work:example.org", Server: "example.org"},
			}
		},
		Switch: func(string) {},
		Add:    func() {},
		Remove: func(string) {},
	})
	return a
}
