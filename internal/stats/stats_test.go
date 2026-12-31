package stats

import (
	"encoding/json"
	"testing"
)

func TestTrackerRecordAndSnapshot(t *testing.T) {
	tr := New([]string{"500", "1000", "2000", "4000"})

	initSnap := tr.Snapshot()
	if initSnap.Requests != 0 || initSnap.BytesServed != 0 {
		t.Fatalf("initial snapshot not zero: %+v", initSnap)
	}
	for _, br := range []string{"500", "1000", "2000", "4000"} {
		if initSnap.ByBitrate[br] != 0 {
			t.Fatalf("initial by_bitrate[%s] = %d, want 0", br, initSnap.ByBitrate[br])
		}
	}

	tr.Record("500", 250000)
	tr.Record("1000", 500000)
	tr.Record("1000", 100)
	tr.Record("4000", 0) // e.g., HEAD request

	snap := tr.Snapshot()
	if snap.Requests != 4 {
		t.Fatalf("requests = %d, want 4", snap.Requests)
	}
	if snap.BytesServed != 750100 {
		t.Fatalf("bytes_served = %d, want 750100", snap.BytesServed)
	}
	if snap.ByBitrate["500"] != 250000 {
		t.Fatalf("by_bitrate[500] = %d, want 250000", snap.ByBitrate["500"])
	}
	if snap.ByBitrate["1000"] != 500100 {
		t.Fatalf("by_bitrate[1000] = %d, want 500100", snap.ByBitrate["1000"])
	}
	if snap.ByBitrate["2000"] != 0 || snap.ByBitrate["4000"] != 0 {
		t.Fatalf("unexpected 2000/4000 counts: %+v", snap.ByBitrate)
	}

	// Ensure JSON matches the expected contract keys.
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if _, ok := m["requests"]; !ok {
		t.Fatalf("missing 'requests' in %s", raw)
	}
	if _, ok := m["bytes_served"]; !ok {
		t.Fatalf("missing 'bytes_served' in %s", raw)
	}
	if _, ok := m["by_bitrate"]; !ok {
		t.Fatalf("missing 'by_bitrate' in %s", raw)
	}
}
