package quality

import (
	"strings"
	"testing"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
)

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

func TestProtoEnumMappingDoesNotDrift(t *testing.T) {
	byFlag := make(map[Flag]string, len(ordered))
	for _, item := range ordered {
		if item.flag == 0 || uint64(item.flag)&(uint64(item.flag)-1) != 0 {
			t.Fatalf("%s is not a single non-zero bit", item.name)
		}
		if _, exists := byFlag[item.flag]; exists {
			t.Fatalf("duplicate flag mapping %s", item.name)
		}
		byFlag[item.flag] = item.name
	}
	values := telemetryv1.QualityFlag(0).Descriptor().Values()
	mapped := 0
	for i := 0; i < values.Len(); i++ {
		value := values.Get(i)
		protoName := string(value.Name())
		if protoName == "QUALITY_FLAG_UNSPECIFIED" {
			continue
		}
		flag := Flag(value.Number())
		external, ok := byFlag[flag]
		if !ok {
			t.Fatalf("proto quality flag %s has no ordered mapping", protoName)
		}
		if want := strings.TrimPrefix(protoName, "QUALITY_FLAG_"); external != want {
			t.Fatalf("%s maps to %s, want %s", protoName, external, want)
		}
		mapped++
	}
	if mapped != len(ordered) {
		t.Fatalf("mapped proto flags=%d, ordered mappings=%d", mapped, len(ordered))
	}
}
