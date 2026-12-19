package util

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestSplitSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.csv")
	if table, file := SplitSource("a:orders.csv"); table != "a" || file != "orders.csv" {
		t.Fatalf("single-letter label: table %q, path %q", table, file)
	}
	for _, label := range []string{"", "measurements", "a"} {
		arg := path
		if label != "" {
			arg = label + ":" + path
		}
		if table, file := SplitSource(arg); table != label || file != path {
			t.Errorf("%q: got table %q, path %q", arg, table, file)
		}
	}
	if runtime.GOOS == "windows" {
		if table, file := SplitSource(`D:\data.csv`); table != "" || file != `D:\data.csv` {
			t.Fatalf("drive letter interpreted as a table: %q %q", table, file)
		}
	}
}

func TestSeparator(t *testing.T) {
	for arg, want := range map[string]rune{"tab": '\t', "0x7c": '|', "£": '£', "0xc2a3": '£'} {
		if got, err := DetermineSeparator(arg); got != want || err != nil {
			t.Errorf("%q: got %q, %v", arg, got, err)
		}
	}
	for _, arg := range []string{"", "0x", "0xff", "0x7", "0x0a", "ab", "\""} {
		if _, err := DetermineSeparator(arg); err == nil {
			t.Errorf("accepted invalid delimiter %q", arg)
		}
	}
}
