package usage

// complete is whether the snapshot reached the end of the log, so what is
// built from it can be kept for its version.
func (s *logSnapshot) complete() bool {
	return s.info != nil && s.off == s.info.Size()
}
