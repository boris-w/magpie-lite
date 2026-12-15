package gateway

import "github.com/yetone/magpie/internal/settings"

// HidesRequestText keeps request and response bodies out of the live
// trace and recent calls until explicitly enabled in Settings. The
// gateway may be shared. A malformed settings file must not opt in.
func HidesRequestText() bool {
	s, err := settings.SharedChecked()
	return err != nil || s.HideRequestText || !s.ShowRequestText
}

// dropBodies lets go of every request body the trace keeps for its text,
// and of the pictures they held.
func (t *trace) dropBodies() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range t.bodies {
		letGoImages(b.images)
	}
	clear(t.bodies)
	t.bodies = nil
}

// withoutText is c without what its request and reply said.
func withoutText(c Call) Call {
	c.RequestBody, c.ResponseBody = "", ""
	c.RequestTruncated, c.ResponseTruncated = false, false
	c.maskIn = nil
	return c
}

// forgetRingText takes the bodies out of every call in the Recent-calls
// ring; s.mu is held.
func (s *Server) forgetRingText() {
	for i := range s.recent {
		s.recent[i] = withoutText(s.recent[i])
	}
}
