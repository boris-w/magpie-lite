package proc

// MemTotal is this computer's physical memory, in bytes; 0 when not known.
func MemTotal() int64 { return memTotal() }
