package imeutil

import "testing"

type fakeHost struct{ display string }

func (fakeHost) Scale(uintptr) float32 { return 1 }
func (fakeHost) RequestFrame()         {}
func (h fakeHost) HostDisplay(uintptr) string {
	return h.display
}

type plainHost struct{}

func (plainHost) Scale(uintptr) float32 { return 1 }
func (plainHost) RequestFrame()         {}

func TestHostIsWayland(t *testing.T) {
	cases := []struct {
		name string
		host interface {
			Scale(uintptr) float32
			RequestFrame()
		}
		env  bool
		want bool
	}{
		{"host-wayland", fakeHost{display: "wayland:wayland-0"}, false, true},
		{"host-x11", fakeHost{display: "x11::0"}, true, false},
		{"env-fallback", plainHost{}, true, true},
		{"env-fallback-off", plainHost{}, false, false},
	}
	for _, c := range cases {
		if got := HostIsWayland(c.host, 1, c.env); got != c.want {
			t.Fatalf("%s: got=%v want=%v", c.name, got, c.want)
		}
	}
}
