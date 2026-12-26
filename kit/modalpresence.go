package kit

import "github.com/egoist/mygo/ui"

// ModalPresence tracks modal layers that belong to one window, including
// copies that are still on screen during their exit transitions.
type ModalPresence struct {
	mounted int
	built   bool
	epoch   uint64
	wait    bool
}

// Opened distinguishes a newly opened layer from the one that triggered an
// action and is now exiting.
func (p *ModalPresence) Opened() uint64 { return p.epoch }

// Built reports a modal constructed in this pass, including one dismissing now.
func (p *ModalPresence) Built() bool { return p.built }

// Exiting reports retained modal elements and requests one new frame after
// the last one is gone. Check Built first to distinguish a still-open layer.
func (p *ModalPresence) Exiting() bool {
	if p.mounted == 0 {
		return false
	}
	p.wait = true
	return true
}

// Track scopes the kit's modal constructors to this window for one build.
// Like the theme tokens, this is only used on the UI thread.
func (p *ModalPresence) Track() func() {
	previous := buildingModals
	buildingModals = p
	p.built = false
	return func() { buildingModals = previous }
}

var buildingModals *ModalPresence

type modalMount struct {
	owner    *ModalPresence
	services ui.Services
}

func (m *modalMount) Close() error {
	p := m.owner
	p.mounted--
	if p.wait && p.mounted == 0 {
		p.wait = false
		m.services.Invalidate()
	}
	return nil
}

func trackModal(c *ui.Context, e ui.Element) {
	if p := buildingModals; p != nil {
		p.built = true
		m := ui.Local(e, modalMount{}, func() modalMount { return modalMount{} })
		if m != nil && m.owner != p {
			if m.owner != nil {
				_ = m.Close() // the window switched accounts without unmounting this key
			}
			p.mounted++
			p.epoch++
			*m = modalMount{owner: p, services: c.Services()}
		}
	}
}

// DialogBase is the kit's unstyled modal. It tracks the backdrop's lifetime
// so application actions can check whether a dialog still covers the window.
func DialogBase(c *ui.Context, open *bool, fn func(backdrop, panel ui.Element)) ui.Element {
	return ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		trackModal(c, backdrop)
		fn(backdrop, panel)
	})
}
