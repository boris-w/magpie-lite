//go:build !unix

package usage

func mapDiskFile(string) (*diskMapping, bool) { return nil, false }

func (m *diskMapping) read() {}
