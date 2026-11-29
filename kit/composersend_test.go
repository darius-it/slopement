package kit

import "testing"

// Pressing Send leaves the keyboard in the field, so on a phone the on-screen
// keyboard stays up for the next message.
func TestSendKeepsTheFieldFocused(t *testing.T) {
	for _, phone := range []bool{false, true} {
		r := newRig(t, 400, 300, phone)
		r.tt.Type("a")
		r.settle()
		if err := r.tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		r.settle()
		r.tt.Type("b")
		r.settle()
		if r.sent != 1 || r.st.Text != "ab" {
			t.Errorf("phone %v: sent %d times, field holds %q: the focus left it", phone, r.sent, r.st.Text)
		}
	}
}
