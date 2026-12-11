package n9m_test

import (
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func TestParseTimeWindow(t *testing.T) {
	for _, tt := range []struct {
		in string
		ok bool
	}{
		{"20000101000000", true},
		{"21001231235959", true},
		{"20260912093000", true},
		{"19991231235959", false},
		{"21010101000000", false},
		{"00000000000000", false},
		{"00010101000000", false},
		{"99991231235959", false},
	} {
		_, err := n9m.ParseTime(tt.in, time.UTC)
		if (err == nil) != tt.ok {
			t.Errorf("ParseTime(%q): err %v, want ok %v", tt.in, err, tt.ok)
		}
	}
}

// Go would accept none of these, but nothing here may normalise them into the next
// month or day either: a recorder with a broken clock is not at "the 1st of October".
func TestParseTimeRejectsImpossibleFields(t *testing.T) {
	for _, in := range []string{
		"20261301000000", "20260001000000", "20260900000000", "20260931000000",
		"20230229000000", "20260912240000", "20260912006000", "20260912000060",
		"2026-09-12 09:30", "", "abcdefghijklmn",
	} {
		if got, err := n9m.ParseTime(in, time.UTC); err == nil {
			t.Errorf("ParseTime(%q) = %s", in, got)
		}
	}
}

func TestParseTimeLeapDay(t *testing.T) {
	got, err := n9m.ParseTime("20240229120000", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got.Month() != time.February || got.Day() != 29 {
		t.Errorf("got %s", got)
	}
}

// The window is about the year the device wrote, not about the instant in UTC.
func TestParseTimeWindowIgnoresZone(t *testing.T) {
	east := time.FixedZone("+14", 14*3600)
	if _, err := n9m.ParseTime("20000101000000", east); err != nil {
		t.Errorf("first second of the window in +14: %v", err)
	}
	west := time.FixedZone("-12", -12*3600)
	if _, err := n9m.ParseTime("21001231235959", west); err != nil {
		t.Errorf("last second of the window in -12: %v", err)
	}
}
