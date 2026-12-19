// @file blocklist_test.go
// @description Tests the blocklist by identity: a fingerprint is stored once, read back for the title (and global
// rows), and an unusable one is not stored.
// Used by: go test.
package acquire

import (
	"testing"

	"reel/internal/decide"
	"reel/internal/testutil"
)

func TestBlocklistFingerprintIsStoredOnceAndReadBack(t *testing.T) {
	app := testutil.NewApp(t)
	s := New(app, nil, nil, nil, "k")
	fp := decide.Fingerprint{Season: 2, Episodes: []int{8}, Resolution: 1080, Codec: "h265", Size: 3 << 30}
	s.BlocklistFingerprint("t1", "Show - S02E08", "Reported: sound.", fp)
	s.BlocklistFingerprint("t1", "Show - S02E08", "Reported: sound.", fp)
	s.BlocklistFingerprint("t1", "x", "y", decide.Fingerprint{Season: 1}) // too little to recognise anything
	got := s.turnedDown("t1")
	if len(got) != 1 || got[0].Resolution != 1080 || got[0].Size != 3<<30 || got[0].Episodes[0] != 8 {
		t.Fatalf("turned down: %+v", got)
	}
	if other := s.turnedDown("t2"); len(other) != 0 {
		t.Errorf("another title sees %+v", other)
	}
	// Plain name rows have no fingerprint and are not returned.
	s.Blocklist("t1", "g", "Some.Release", "Stub", "Failed.")
	if got := s.turnedDown("t1"); len(got) != 1 {
		t.Errorf("after a plain row: %+v", got)
	}
}
