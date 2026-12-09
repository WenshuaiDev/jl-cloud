package quality

import "testing"

func TestBitPositionsRemainStable(t *testing.T) {
	expected := map[Flag]uint64{
		Valid: 1, InvalidFormat: 2, TypeMismatch: 4, OutOfRange: 8,
		UnitUnknown: 16, UnknownChannel: 32, Missing: 64, Late: 128,
		Retransmitted: 256, Replayed: 512, OutOfOrder: 1024, Duplicate: 2048,
		Conflict: 4096, TimeFutureSkew: 8192, TimeDrift: 16384, TimeInferred: 32768,
		TimeMissing: 65536, Estimated: 131072, Suspect: 262144,
	}
	for flag, bit := range expected {
		if uint64(flag) != bit {
			t.Fatalf("flag changed: got %d want %d", uint64(flag), bit)
		}
	}
}

func TestMaskHelpers(t *testing.T) {
	mask := Add(0, Duplicate, Late)
	if !Has(mask, Duplicate) || !Has(mask, Late) {
		t.Fatal("flags missing")
	}
	if IsClean(mask) {
		t.Fatal("mask must not be clean")
	}
	names := Names(mask)
	if len(names) != 2 || names[0] != "LATE" || names[1] != "DUPLICATE" {
		t.Fatalf("names=%v", names)
	}
}
