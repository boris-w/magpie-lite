package gateway

func probeQueued(key string) bool {
	restProbes.Lock()
	defer restProbes.Unlock()
	_, ok := restProbes.m[key]
	return ok
}
