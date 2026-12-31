package stats

import "sync/atomic"

// Snapshot is a JSON-serializable view of the origin traffic counters.
type Snapshot struct {
	Requests    int64            `json:"requests"`
	BytesServed int64            `json:"bytes_served"`
	ByBitrate   map[string]int64 `json:"by_bitrate"`
}

// Tracker records origin request and byte counts using atomic operations.
// The byBitrate map is immutable after New, so concurrent Record and Snapshot
// calls are lock-free and race-free.
type Tracker struct {
	requests    atomic.Int64
	bytesServed atomic.Int64
	bitrates    []string
	byBitrate   map[string]*atomic.Int64
}

// New creates a Tracker initialized with zero counters for each bitrate in ladder.
func New(ladder []string) *Tracker {
	bitrates := make([]string, len(ladder))
	byBitrate := make(map[string]*atomic.Int64, len(ladder))
	for i, br := range ladder {
		bitrates[i] = br
		byBitrate[br] = &atomic.Int64{}
	}
	return &Tracker{
		bitrates:  bitrates,
		byBitrate: byBitrate,
	}
}

// Record increments the request counter and adds bytesServed to both the total
// and the matching bitrate counter.
func (t *Tracker) Record(bitrate string, bytesServed int64) {
	t.requests.Add(1)
	if bytesServed <= 0 {
		return
	}
	t.bytesServed.Add(bytesServed)
	if counter, ok := t.byBitrate[bitrate]; ok {
		counter.Add(bytesServed)
	}
}

// Snapshot returns a copy of all current counter values.
func (t *Tracker) Snapshot() Snapshot {
	byBR := make(map[string]int64, len(t.bitrates))
	for _, br := range t.bitrates {
		byBR[br] = t.byBitrate[br].Load()
	}
	return Snapshot{
		Requests:    t.requests.Load(),
		BytesServed: t.bytesServed.Load(),
		ByBitrate:   byBR,
	}
}
