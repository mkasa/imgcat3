package main

import (
	"strings"
	"testing"
)

func TestDiacriticTable(t *testing.T) {
	if len(rowColDiacritics) != 297 {
		t.Fatalf("table has %d entries, want 297", len(rowColDiacritics))
	}
	// Known entries from kitty's rowcolumn-diacritics.txt.
	for i, want := range []rune{0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D} {
		if rowColDiacritics[i] != want {
			t.Errorf("entry %d = U+%04X, want U+%04X", i, rowColDiacritics[i], want)
		}
	}
	if last := rowColDiacritics[296]; last != 0x1D244 {
		t.Errorf("last entry = U+%04X, want U+1D244", last)
	}
	seen := map[rune]bool{}
	for _, r := range rowColDiacritics {
		if seen[r] {
			t.Errorf("duplicate diacritic U+%04X", r)
		}
		seen[r] = true
	}
}

func TestWritePlaceholders(t *testing.T) {
	var sb strings.Builder
	if err := writePlaceholders(&sb, 0x2AABCDEF, 3, 2); err != nil {
		t.Fatal(err)
	}
	d := rowColDiacritics
	h := string(d[0x2A]) // high byte of the ID
	want := "\x1b[38;2;171;205;239m" +
		"\U0010EEEE" + string(d[0]) + string(d[0]) + h +
		"\U0010EEEE" + string(d[0]) + string(d[1]) + h +
		"\U0010EEEE" + string(d[0]) + string(d[2]) + h +
		"\x1b[39m\n" +
		"\x1b[38;2;171;205;239m" +
		"\U0010EEEE" + string(d[1]) + string(d[0]) + h +
		"\U0010EEEE" + string(d[1]) + string(d[1]) + h +
		"\U0010EEEE" + string(d[1]) + string(d[2]) + h +
		"\x1b[39m\n"
	if sb.String() != want {
		t.Errorf("output mismatch:\ngot  %q\nwant %q", sb.String(), want)
	}
}

func TestWritePlaceholdersCap(t *testing.T) {
	var sb strings.Builder
	if err := writePlaceholders(&sb, 1, 500, 1); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(sb.String(), "\x1b[39m\n")
	cells := strings.Count(line, "\U0010EEEE")
	if cells != maxPlaceholderCells {
		t.Errorf("emitted %d cells, want cap %d", cells, maxPlaceholderCells)
	}
}
