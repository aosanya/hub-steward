package striped

import (
	"hash/fnv"
	"sync"
)

const stripes = 64

type Locks struct {
	held [stripes]sync.Mutex
}

func (l *Locks) Lock(key string) func() {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))
	lock := &l.held[hash.Sum32()%stripes]
	lock.Lock()
	return lock.Unlock
}
