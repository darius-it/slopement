package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestSidebarRoomSettingsArbitratesQueuedLatestRead(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	for _, tc := range []struct {
		name  string
		width int
		other bool
		cover bool
	}{
		{name: "same chat docked", width: 1280},
		{name: "same chat covered", width: 760, cover: true},
		{name: "different chat docked", width: 1280, other: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := notificationFixture()
			a := New(src, nil)
			room, tail := src.room.ID, src.events[89].Body
			a.openInboxRoom(room, openRoomPassively)
			var receipt func()
			a.afterInput = func(f func()) { receipt = f }
			tt := ui.NewTester(a.View, tc.width, 800)
			settle(tt)
			a.listState(room).ScrollTo(0, ui.Start)
			settle(tt)
			clickReadIntent(t, tt, "Jump to latest")
			if receipt == nil || !tt.HasText(tail) || len(src.reads) != 0 {
				t.Fatal("fixture did not queue a receipt for a visible tail")
			}
			target, label := room, src.room.Name
			if tc.other {
				target, label = "!dm-alex", "Alex Rivera"
			}
			var row ui.Rect
			for _, node := range tt.AccessAll() {
				if node.Name == label && !node.Offscreen && node.Bounds.X < 290 {
					row = node.Bounds
					break
				}
			}
			if row.W == 0 {
				t.Fatalf("sidebar row %q missing", label)
			}
			tt.RightClickAt(row.X+row.W/2, row.Y+row.H/2)
			if err := tt.ChooseMenuItem("Settings"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !tt.HasText("Room info") || a.room != target || a.modals.Built() != tc.cover {
				t.Fatalf("wrong Room info surface: room=%q modal=%t", a.room, a.modals.Built())
			}
			var want []string
			if !tc.cover && !tc.other {
				if !tt.HasText(tail) {
					t.Fatal("docked Room info must leave the latest row visible")
				}
				snap(t, "read70-sidebar-settings-docked", tt)
				want = []string{room}
			}
			receipt()
			settle(tt)
			if !slices.Equal(src.reads, want) {
				t.Fatalf("Room info acknowledged %v, want %v", src.reads, want)
			}
		})
	}
}

type delayedSpaceSource struct {
	*rmSource
	complete func(string, string)
	onChange func()
	created  model.Community
}

func (s *delayedSpaceSource) CreateRoom(spec model.RoomSpec, done func(string, string)) {
	s.specs = append(s.specs, spec)
	s.complete = done
}

func (s *delayedSpaceSource) OnChange(f func()) {
	s.Source.OnChange(f)
	s.onChange = f
}

func (s *delayedSpaceSource) Communities() []model.Community {
	spaces := s.Source.Communities()
	if s.created.ID == "" {
		return spaces
	}
	return append(slices.Clone(spaces), s.created)
}

func TestCreateCommunityRetiresQueuedLatestReadBeforeRender(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	old := notificationFixture()
	src := &delayedSpaceSource{rmSource: &rmSource{Source: old}}
	a := New(src, nil)
	a.nav = kit.NavRail
	a.openInboxRoom(old.room.ID, openRoomPassively)
	var fifo []func()
	a.afterInput = func(f func()) { fifo = append(fifo, f) }
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	clickReadIntent(t, tt, "Add a space")
	if err := tt.ChooseMenuItem("Create a space"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, "Name")
	if !ok {
		t.Fatal("Create Community did not render its name field")
	}
	const name, space = "New scope", "!made:example.org"
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Type(name)
	clickReadIntent(t, tt, "Create community")
	if src.complete == nil || len(src.specs) != 1 || !src.specs[0].Space || src.specs[0].Name != name || !a.rd.Busy {
		t.Fatalf("fixture did not start asynchronous community creation: %v", src.specs)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.modals.Built() || a.modals.Exiting() || a.room != old.room.ID {
		t.Fatal("create dialog did not leave the original chat visible")
	}
	// Matrix publishes the created space and calls completion in one UI update,
	// which can be ahead of the read in FIFO before either callback is run.
	fifo = append(fifo, func() {
		src.created = model.Community{ID: space, Name: name}
		src.complete(space, "")
		src.onChange()
	})
	a.listState(old.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if len(fifo) != 2 || !tt.HasText(old.events[89].Body) || len(old.reads) != 0 {
		t.Fatalf("wanted queued completion then receipt: callbacks=%d reads=%v", len(fifo), old.reads)
	}
	fifo[0]()
	if a.community != space || a.room != old.room.ID {
		t.Fatal("creation did not change the scope before the next layout")
	}
	fifo[1]()
	settle(tt)
	if a.room != "" || !tt.HasText("Select a room in "+name) {
		t.Fatalf("creation did not passively open the new community: room=%q scope=%q", a.room, a.community)
	}
	if len(old.reads) != 0 {
		t.Fatalf("queued receipt escaped after the community switch: %v", old.reads)
	}
}

func TestSwitcherReadsExplicitSelectionAcrossScopes(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	const room = "!crit"
	src.MarkUnread(room)
	a := New(src, nil)
	a.openInboxRoom("!dm-alex", openRoomPassively)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	k := a.workflowKey(switcherShortcut)
	tt.Key(k.mods, k.key)
	settle(tt)
	tt.Type("design-crit")
	settle(tt)
	if !a.switcher.Open || !tt.HasText("design-crit") || len(src.reads) != 0 {
		t.Fatal("searching in Quick Switcher should show the result without reading")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	r, _ := src.Room(room)
	if a.room != room || a.community != "!design" || r.Unread != 0 || !slices.Equal(src.reads, []string{room}) {
		t.Fatalf("explicit switcher selection did not read the new scope once: room=%q scope=%q badge=%d reads=%v", a.room, a.community, r.Unread, src.reads)
	}
}
