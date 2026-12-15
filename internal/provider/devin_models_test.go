package provider

import (
	"time"
)

// devinFamiliesCached stands in for a model list read from the CLI.
func devinFamiliesCached(families []DevinFamily) {
	devinFamiliesCache.Lock()
	devinFamiliesCache.families, devinFamiliesCache.at = families, time.Now()
	devinFamiliesCache.failed, devinFamiliesCache.err = time.Time{}, nil
	devinFamiliesCache.Unlock()
}
