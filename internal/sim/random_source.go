package sim

// simSource is a small deterministic SplitMix64 source whose state can be
// captured in a save. It is for reproducible simulation, not cryptography.
type simSource struct{ state uint64 }

func newSimSource(seed int64) *simSource { return &simSource{state: uint64(seed)} }
func (s *simSource) Seed(seed int64)     { s.state = uint64(seed) }
func (s *simSource) Uint64() uint64 {
	s.state += 0x9e3779b97f4a7c15
	z := s.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
func (s *simSource) Int63() int64 { return int64(s.Uint64() & ((uint64(1) << 63) - 1)) }
