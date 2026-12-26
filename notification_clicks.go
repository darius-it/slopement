package main

import (
	"time"

	"slopement/app"
	"slopement/matrix"
)

const notificationClickTimeout = 90 * time.Second

// notificationClicks owns an undelivered native click on the main thread.
// Once the intended account is attached, that App owns the room/event wait.
type notificationClicks struct {
	id, owner string
	deadline  time.Time
	selected  string // an explicit account choice made during sign-in or a switch
}

func (c *notificationClicks) capture(id string, now time.Time, saved []*matrix.Session, active string) bool {
	owner, bound := app.NotificationOwner(id)
	if !bound {
		return false // a room-only ID never establishes its account
	}
	if active != "" && active != owner || c.selected != "" && c.selected != owner {
		return false
	}
	if savedNotificationAccount(saved, owner) == nil || !app.NotificationForAccount(id, owner) {
		return false
	}
	c.id, c.owner, c.deadline = id, owner, now.Add(notificationClickTimeout)
	return true
}

func savedNotificationAccount(sessions []*matrix.Session, user string) *matrix.Session {
	for _, s := range sessions {
		if string(s.UserID) == user {
			return s
		}
	}
	return nil
}

func (c *notificationClicks) clear() { c.id, c.owner, c.deadline = "", "", time.Time{} }

func (c *notificationClicks) selectAccount(user string) {
	if user == "" || c.owner != user {
		c.clear()
	}
	c.selected = user
}

func (c *notificationClicks) startup(now time.Time, saved []*matrix.Session) *matrix.Session {
	if c.id == "" || !now.Before(c.deadline) {
		c.clear()
		return nil
	}
	s := savedNotificationAccount(saved, c.owner)
	if s == nil {
		c.clear()
	}
	return s
}

func (c *notificationClicks) take(user string, now time.Time) (string, time.Time) {
	if !now.Before(c.deadline) {
		c.clear()
	}
	if c.owner != user || c.id == "" {
		return "", time.Time{}
	}
	id, deadline := c.id, c.deadline
	c.clear()
	return id, deadline
}
