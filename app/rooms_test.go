package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

// rmSource is a source that manages rooms, recording what the app asked and
// answering at once (as the real one does on the UI thread, a moment later).
type rmSource struct {
	model.Source
	joined, created, invited, accepted, declined []string
	specs                                        []model.RoomSpec
	invites                                      []model.Invite
	dir                                          []model.PublicRoom
	directories                                  [][2]string
	people                                       []model.Person
	searches                                     []string
	searchPeople                                 func(string, func([]model.Person, string))
	failJoin                                     string
}

func (s *rmSource) JoinRoom(t string, done func(string, string)) {
	s.joined = append(s.joined, t)
	if s.failJoin != "" {
		done("", s.failJoin)
		return
	}
	done("!joined:example.org", "")
}
func (s *rmSource) CreateRoom(sp model.RoomSpec, done func(string, string)) {
	s.specs = append(s.specs, sp)
	done("!made:example.org", "")
}
func (s *rmSource) Invite(room, who string, done func(string)) {
	s.invited = append(s.invited, room+" "+who)
	done("")
}
func (s *rmSource) SearchPeople(q string, done func([]model.Person, string)) {
	s.searches = append(s.searches, q)
	if s.searchPeople != nil {
		s.searchPeople(q, done)
		return
	}
	done(s.people, "")
}
func (s *rmSource) PublicRooms(q, server string, done func([]model.PublicRoom, string)) {
	s.directories = append(s.directories, [2]string{q, server})
	done(s.dir, "")
}
func (s *rmSource) Invites() []model.Invite                                        { return s.invites }
func (s *rmSource) AcceptInvite(room string, done func(string, string)) {
	s.accepted = append(s.accepted, room)
	s.invites = nil
	done(room, "")
}
func (s *rmSource) DeclineInvite(room string) {
	s.declined = append(s.declined, room)
	s.invites = nil
}

func rmApp(t *testing.T) (*App, *rmSource) {
	t.Helper()
	a := testApp()
	rs := &rmSource{Source: a.src}
	a.src = rs
	return a, rs
}

// The menu bar's Join a room opens the dialog; an address typed there is
// joined, and the dialog closes.
func TestJoinDialog(t *testing.T) {
	a, rs := rmApp(t)
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	a.Actions().JoinRoom()
	settle(tt)
	if !tt.HasText("Room address or link") {
		t.Fatal("the join dialog did not open")
	}
	a.rd.Target = "#lounge:example.org"
	if err := tt.Click("Join room"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.joined) != 1 || rs.joined[0] != "#lounge:example.org" {
		t.Fatalf("joined: %v", rs.joined)
	}
	if a.rd.Sheet.Open {
		t.Fatal("the dialog stayed open after joining")
	}
	if a.pendingOpen != "!joined:example.org" {
		t.Fatalf("the joined room is not queued to open: %q", a.pendingOpen)
	}

	// A refusal stays in the dialog, in a line.
	rs.failJoin = "No room with that address."
	a.openRooms(0, 0)
	settle(tt)
	a.rd.Target = "#nothere:example.org"
	if err := tt.Click("Join room"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.rd.Sheet.Open || !tt.HasText("No room with that address.") {
		t.Fatal("the refusal is not shown in the dialog")
	}
}

// Create: the three kinds make a private room, a public one, a community; a
// community opens as the current one at once.
func TestCreateDialog(t *testing.T) {
	a, rs := rmApp(t)
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	a.openRooms(1, 2) // the rail's + → create, a community
	settle(tt)
	if !tt.HasText("Community") || !tt.HasText("Private room") {
		t.Fatal("no kinds to choose from")
	}
	a.rd.Name = "Study group"
	if err := tt.Click("Create community"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.specs) != 1 || rs.specs[0].Name != "Study group" || !rs.specs[0].Space || rs.specs[0].Public {
		t.Fatalf("specs: %+v", rs.specs)
	}
	if a.community != "!made:example.org" {
		t.Fatalf("a new community should be open: %q", a.community)
	}

	a.openRooms(1, 1)
	settle(tt)
	a.rd.Name = "Open mic"
	if err := tt.Click("Create room"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if sp := rs.specs[len(rs.specs)-1]; sp.Space || !sp.Public {
		t.Fatalf("a public room: %+v", sp)
	}
}

// Explore lists the directory and joins what is chosen (by its address).
func TestExploreDialog(t *testing.T) {
	a, rs := rmApp(t)
	rs.dir = []model.PublicRoom{
		{ID: "!big:x", Alias: "#big:x", Name: "Big room", Members: 900, Topic: "loud"},
		{ID: "!mine:x", Name: "Already in", Members: 3, Joined: true},
	}
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	a.openRooms(2, 0)
	settle(tt)
	settle(tt)
	if !tt.HasText("Big room") || !tt.HasText("900 members") || !tt.HasText("Joined") {
		t.Fatal("the directory is not listed")
	}
	if err := tt.Click("Join Big room"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.joined) != 1 || rs.joined[0] != "#big:x" {
		t.Fatalf("joined: %v", rs.joined)
	}
}

func TestExploreSearchesRemoteDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, rs := rmApp(t)
	a.openRooms(2, 0)
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	typeIn := func(label, text string) {
		t.Helper()
		for _, node := range tt.AccessAll() {
			if node.Name == label && node.Role == ui.RoleTextField && !node.Offscreen {
				tt.ClickAt(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
				tt.Type(text)
				settle(tt)
				return
			}
		}
		t.Fatalf("no visible text field named %q", label)
	}
	typeIn("Directory server (optional)", "Example.ORG:8448")
	typeIn("Search the directory", "book club")
	rs.dir = []model.PublicRoom{{ID: "!aBc_dEf-01", Name: "Book club", Members: 9}}
	settle(tt)
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := rs.directories[len(rs.directories)-1]; got != [2]string{"book club", "Example.ORG:8448"} {
		t.Fatalf("wrong directory request: %q, all requests: %v", got, rs.directories)
	}
	if !tt.HasText("Listed on Example.ORG:8448") {
		t.Fatal("the result did not show which directory listed it")
	}
	snap(t, "remote-room-directory", tt)
	tt.SetSize(390, 665)
	settle(tt)
	if !tt.HasText("Listed on Example.ORG:8448") {
		t.Fatal("the compact result lost its directory label")
	}
	snap(t, "compact-remote-room-directory", tt)
	if err := tt.Click("Join Book club"); err != nil {
		t.Fatal(err)
	}
	if len(rs.joined) != 1 || rs.joined[0] != "matrix:roomid/aBc_dEf-01?via=Example.ORG%3A8448" {
		t.Fatalf("join lost the opaque room ID or directory server: %v", rs.joined)
	}
}

// Invitations show above the chats; Accept joins and opens; Decline turns
// down.
func TestInvitationsSection(t *testing.T) {
	a, rs := rmApp(t)
	rs.invites = []model.Invite{{ID: "!inv:x", Name: "Lunch club", Inviter: "@kai:example.org"}}
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	if !tt.HasText("Invitations") || !tt.HasText("Lunch club") {
		t.Fatal("the invitation is not shown")
	}
	if err := tt.Click("Accept"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.accepted) != 1 || rs.accepted[0] != "!inv:x" || a.pendingOpen != "!inv:x" {
		t.Fatalf("accepted %v, opening %q", rs.accepted, a.pendingOpen)
	}
	settle(tt)
	if tt.HasText("Lunch club") {
		t.Fatal("an accepted invitation is still shown")
	}

	rs.invites = []model.Invite{{ID: "!no:x", Name: "Spam", Inviter: "@x:y"}}
	settle(tt)
	if err := tt.Click("Decline"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.declined) != 1 || rs.declined[0] != "!no:x" {
		t.Fatalf("declined: %v", rs.declined)
	}
}

// Inviting: the room's Invite searches people as one types and asks the one
// chosen; Add person in People starts a chat with the one chosen.
func TestInviteAndAddPerson(t *testing.T) {
	a, rs := rmApp(t)
	rs.people = []model.Person{{ID: "@kai:example.org", Name: "Kai Fire"}}
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)

	a.openInvite("!room:x")
	settle(tt)
	if !tt.HasText("Invite people") {
		t.Fatal("no invite dialog")
	}
	a.inv.Query = "ka"
	settle(tt)
	settle(tt)
	if len(rs.searches) == 0 || rs.searches[len(rs.searches)-1] != "ka" {
		t.Fatalf("searches: %v", rs.searches)
	}
	if !tt.HasText("Kai Fire") {
		t.Fatal("the person found is not listed")
	}
	if err := tt.Click("Invite"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(rs.invited) != 1 || !strings.Contains(rs.invited[0], "!room:x @kai:example.org") {
		t.Fatalf("invited: %v", rs.invited)
	}
	if !tt.HasText("Invited Kai Fire") {
		t.Fatal("no word that the invitation went")
	}

	a.openAddPerson()
	settle(tt)
	if !tt.HasText("Start a chat") {
		t.Fatal("Add person is not a chat starter")
	}
}

func TestInviteDoesNotOfferResultsFromPreviousSearch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src := rmApp(t)
	var finishBob func([]model.Person, string)
	src.searchPeople = func(q string, done func([]model.Person, string)) {
		switch q {
		case "ali":
			done([]model.Person{{ID: "@alice:example.org", Name: "Alice"}}, "")
		case "bob":
			finishBob = done
		}
	}
	a.openInvite("!crit")
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	tt.Type("ali")
	settle(tt)
	if !tt.HasText("Alice") {
		t.Fatal("first search did not show Alice")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("bob")
	settle(tt)
	if finishBob == nil {
		t.Fatalf("second search was not started: %v", src.searches)
	}
	if err := tt.Click("Invite"); err == nil || len(src.invited) != 0 {
		t.Fatalf("previous search still has an active Invite button: %v, sent %v", err, src.invited)
	}
	finishBob([]model.Person{{ID: "@bob:example.org", Name: "Bob"}}, "")
	settle(tt)
	if err := tt.Click("Invite"); err != nil {
		t.Fatal(err)
	}
	if len(src.invited) != 1 || src.invited[0] != "!crit @bob:example.org" {
		t.Fatalf("expected only a Bob invite, got %v", src.invited)
	}
}

func TestPhoneRoomOptionsOpensInvite(t *testing.T) {
	a, _ := rmApp(t)
	a.open("!crit")
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Invite people"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.inv.Sheet.Open || a.inv.Room != "!crit" || a.roomSheet.Open {
		t.Fatalf("room options did not open the invite sheet for the room: %+v", a.inv)
	}
	snap(t, "phone-room-invite", tt)
}

func TestCreateRoomFromCommunityMenu(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, rs := rmApp(t)
	cm := a.communities()[0]
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	x, y := centerOf(t, tt, cm.Name)
	tt.RightClickAt(x, y)
	if err := tt.ChooseMenuItem("Create room here…"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Create a room in " + cm.Name) {
		t.Fatal("dialog did not identify the target community")
	}
	snap(t, "create-room-in-space", tt)
	a.rd.Name = "Book club"
	settle(tt)
	if err := tt.Click("Create room"); err != nil {
		t.Fatal(err)
	}
	if len(rs.specs) != 1 || rs.specs[0].ParentSpace != cm.ID || rs.specs[0].Space {
		t.Fatalf("create specs: %+v", rs.specs)
	}
}
