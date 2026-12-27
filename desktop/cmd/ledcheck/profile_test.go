package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSavedProfile(t *testing.T) {
	const json = `{"profiles":[{"order":1,"presetLightingRecord":{"effectIdentifier":"NormallyOn","colors":[[0,0,255,100]],"brightness":100,"speed":50,"multicolorMode":false},"perKeyLightingRecord":{"brightness":100,"keyLightingRecords":[{"keyIdentifier":"KeyA","color":[255,0,0,100],"breathing":false}]}}]}`
	for _, part := range []string{"both", "preset", "overlay"} {
		got, err := profileLighting(strings.NewReader(json), 2, part)
		if err != nil {
			t.Fatal(err)
		}
		reference, err := expectedLighting(0, part)
		if err != nil || !slices.EqualFunc(got, reference, slices.Equal[[]byte]) {
			t.Fatal(part, err)
		}
	}
	if _, err := profileLighting(strings.NewReader(json), 1, "both"); err == nil {
		t.Fatal("used a different profile")
	}
	green := strings.Replace(json, "255,0,0,100", "0,255,0,37", 1)
	got, err := profileLighting(strings.NewReader(green), 2, "overlay")
	if err != nil || len(got) != 12 || got[0][37] != 94 || got[9][18] != 1 {
		t.Fatal("KeyA", err)
	}
	if _, err := profileLighting(strings.NewReader(strings.Replace(json, "KeyA", "UnknownKey", 1)), 2, "overlay"); err == nil {
		t.Fatal("invalid address accepted")
	}
}
