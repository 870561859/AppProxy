package engine

import (
	"net/netip"
	"sync"
	"time"
)

type route struct {
	key      flow
	pid      uint32
	seq      uint32
	port     uint16
	iface    [8]byte
	accepted bool
	expires  time.Time
}

type decision struct {
	seq     uint32
	expires time.Time
}

type ownership struct {
	pid      uint32
	endpoint uint64
	expires  time.Time
}

type routes struct {
	mu     sync.Mutex
	byFlow map[flow]*route
	byPort map[uint16]*route
	direct map[flow]decision
	owners map[flow]ownership
	next   uint16
}

func newRoutes() *routes {
	return &routes{byFlow: make(map[flow]*route), byPort: make(map[uint16]*route), direct: make(map[flow]decision), owners: make(map[flow]ownership), next: 19999}
}

func (r *routes) rememberOwner(key flow, pid uint32, endpoint uint64, closeEvent bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if closeEvent {
		if entry, found := r.owners[key]; found && entry.endpoint == endpoint {
			delete(r.owners, key)
		}
		return
	}
	r.owners[key] = ownership{pid, endpoint, time.Now().Add(30 * time.Second)}
}

func (r *routes) owner(key flow) uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.owners[key]
	if !ok {
		key = flow{Local: netip.AddrPortFrom(netip.IPv4Unspecified(), key.Local.Port()), Remote: key.Remote}
		entry = r.owners[key]
	}
	delete(r.owners, key)
	if entry.expires.Before(time.Now()) {
		return 0
	}
	return entry.pid
}

func (r *routes) find(key flow, syn bool, seq uint32) *route {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.byFlow[key]
	if entry != nil && syn && seq != entry.seq && entry.accepted && !entry.expires.IsZero() {
		// The old proxy socket has closed. Keep its virtual port reserved until
		// delayed packets age out, while allowing a new connection to use the tuple.
		delete(r.byFlow, key)
		return nil
	}
	return entry
}

func (r *routes) rememberDirect(key flow, seq uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.direct) < 100000 {
		r.direct[key] = decision{seq, time.Now().Add(2 * time.Minute)}
	}
}

func (r *routes) isDirect(key flow, seq uint32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.direct[key]
	return ok && d.seq == seq && time.Now().Before(d.expires)
}

func (r *routes) add(key flow, pid, seq uint32, iface [8]byte) *route {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing := r.byFlow[key]; existing != nil {
		return existing
	}
	for range 45536 {
		r.next++
		if r.next < 20000 {
			r.next = 20000
		}
		if r.byPort[r.next] != nil {
			continue
		}
		entry := &route{key: key, pid: pid, seq: seq, port: r.next, iface: iface, expires: time.Now().Add(time.Minute)}
		r.byFlow[key], r.byPort[r.next] = entry, entry
		return entry
	}
	return nil
}

func (r *routes) reverse(local netip.Addr, peer netip.AddrPort) *route {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.byPort[peer.Port()]
	if entry == nil || entry.key.Local.Addr() != local || entry.key.Remote.Addr() != peer.Addr() {
		return nil
	}
	return entry
}

func (r *routes) accept(local netip.Addr, peer netip.AddrPort) *route {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.byPort[peer.Port()]
	if entry == nil || entry.accepted || entry.key.Local.Addr() != local || entry.key.Remote.Addr() != peer.Addr() {
		return nil
	}
	entry.accepted, entry.expires = true, time.Time{}
	return entry
}

func (r *routes) finish(entry *route) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry.expires = time.Now().Add(2 * time.Minute)
}

func (r *routes) reap(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for port, entry := range r.byPort {
		if !entry.expires.IsZero() && now.After(entry.expires) {
			if r.byFlow[entry.key] == entry {
				delete(r.byFlow, entry.key)
			}
			delete(r.byPort, port)
		}
	}
	for key, entry := range r.direct {
		if now.After(entry.expires) {
			delete(r.direct, key)
		}
	}
	for key, entry := range r.owners {
		if now.After(entry.expires) {
			delete(r.owners, key)
		}
	}
}
