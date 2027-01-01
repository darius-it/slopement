package main

import (
	"testing"
	"time"

	"slopement/matrix"
)

func TestNotificationHandoffWaitsForItsSavedAccount(t *testing.T) {
	const alice = "@alice:example.org"
	const bob = "@bob:example.org"
	const aliceBanner = "slopement-notice-v1:QGFsaWNlOmV4YW1wbGUub3Jn.IWNoYXQ.JGV2ZW50"
	sessions := []*matrix.Session{{UserID: bob}, {UserID: alice}}
	now := time.Now()
	var clicks notificationClicks
	clicks.capture(aliceBanner, now, sessions, "") // click before WhenReady
	if s := clicks.startup(now, sessions); s == nil || string(s.UserID) != alice {
		t.Fatalf("startup used last account instead of banner's account: %v", s)
	}
	if got, _ := clicks.take(bob, now); got != "" {
		t.Fatal("Bob consumed Alice's pending click")
	}
	if got, until := clicks.take(alice, now.Add(time.Second)); got != aliceBanner || !until.Equal(now.Add(notificationClickTimeout)) {
		t.Fatalf("unlock lost click or reset its deadline: id=%q until=%v", got, until)
	}
	if got, _ := clicks.take(alice, now); got != "" {
		t.Fatal("click replayed twice")
	}
}

func TestNotificationHandoffRejectsUnboundAndAmbiguousClicks(t *testing.T) {
	const alice = "@alice:example.org"
	const bob = "@bob:example.org"
	const aliceBanner = "slopement-notice-v1:QGFsaWNlOmV4YW1wbGUub3Jn.IWNoYXQ.JGV2ZW50"
	now := time.Now()
	var clicks notificationClicks
	for _, tc := range []struct {
		id, active string
		saved      []*matrix.Session
	}{
		{aliceBanner, "", []*matrix.Session{{UserID: bob}}},
		{aliceBanner + ".junk", "", []*matrix.Session{{UserID: alice}}},
		{"!unbound", "", []*matrix.Session{{UserID: alice}}},
		{"!ambiguous", alice, []*matrix.Session{{UserID: alice}, {UserID: bob}}},
		// A lone saved session can't establish which account received it.
		{"!shared/$opaque:example.org", bob, []*matrix.Session{{UserID: bob}}},
	} {
		if clicks.capture(tc.id, now, tc.saved, tc.active) {
			t.Fatalf("accepted unbound or ambiguous click for active account %q: %q", tc.active, tc.id)
		}
	}
}

func TestNotificationHandoffCancelsOnSwitchAndTimeout(t *testing.T) {
	const alice = "@alice:example.org"
	const bob = "@bob:example.org"
	const first = "slopement-notice-v1:QGFsaWNlOmV4YW1wbGUub3Jn.IWNoYXQ.JGV2ZW50"
	const second = "slopement-notice-v1:QGFsaWNlOmV4YW1wbGUub3Jn.IWNoYXQ.JG5ldw"
	sessions := []*matrix.Session{{UserID: alice}, {UserID: bob}}
	now := time.Now()
	var clicks notificationClicks
	clicks.capture(first, now, sessions, "")
	clicks.capture(second, now, sessions, "")
	if got, _ := clicks.take(alice, now); got != second {
		t.Fatalf("newer click did not supersede old: %q", got)
	}
	clicks.capture(first, now, sessions, "")
	clicks.selectAccount(bob)
	if got, _ := clicks.take(alice, now); got != "" {
		t.Fatal("explicit switch did not cancel pending click")
	}
	if clicks.capture(first, now, sessions, bob) {
		t.Fatal("opened a different account after the user selected Bob")
	}
	clicks.selectAccount(alice)
	clicks.capture(first, now, sessions, alice)
	if got, _ := clicks.take(alice, now.Add(notificationClickTimeout)); got != "" {
		t.Fatal("expired click was delivered")
	}
}
