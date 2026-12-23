package online

import (
	"sync"
	"time"
)

type cachedFetch struct {
	item Fetched
	at   time.Time
}

var (
	fetchMu    sync.Mutex
	fetchCache = map[string]cachedFetch{}
)

func fetchKey(cand Candidate) string {
	return cand.Provider + "\x00" + cand.ID
}

func rememberFetch(cand Candidate, item Fetched) {
	fetchMu.Lock()
	defer fetchMu.Unlock()
	expireLocked()
	key := fetchKey(cand)
	if old, ok := fetchCache[key]; ok && old.item.Dir != item.Dir {
		Cleanup(old.item.Dir)
	}
	fetchCache[key] = cachedFetch{item: item, at: time.Now()}
}

func lookupFetch(cand Candidate) (Fetched, bool) {
	fetchMu.Lock()
	defer fetchMu.Unlock()
	expireLocked()
	item, ok := fetchCache[fetchKey(cand)]
	if !ok {
		return Fetched{}, false
	}
	return item.item, true
}

func expireLocked() {
	cutoff := time.Now().Add(-20 * time.Minute)
	for key, item := range fetchCache {
		if item.at.Before(cutoff) {
			Cleanup(item.item.Dir)
			delete(fetchCache, key)
		}
	}
}
