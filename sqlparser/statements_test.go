package sqlparser

import (
	"slices"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	for _, tt := range []struct {
		sql  string
		want []string
	}{
		{"  ; ;\r\n-- ignored;\n /* ; */", nil},
		{" SELECT *;\n\t", []string{"SELECT *"}},
		{`select 'some text with ; semicolon' || ' another text';`, []string{`select 'some text with ; semicolon' || ' another text'`}},
		{`SELECT 'it''s;here', "a"";b", [c;d]; SELECT ` + "`e``;f`", []string{`SELECT 'it''s;here', "a"";b", [c;d]`, "SELECT `e``;f`"}},
		{"SELECT 1 /* ; */; -- ;\n SELECT 2; -- end", []string{"SELECT 1 /* ; */", "-- ;\n SELECT 2"}},
		{`SELECT 1; SELECT 'unfinished; SELECT 2`, []string{`SELECT 1`, `SELECT 'unfinished; SELECT 2`}},
		{`SELECT 1; SELECT /* unfinished;`, []string{`SELECT 1`, `SELECT /* unfinished;`}},
	} {
		if got := SplitStatements(tt.sql); !slices.Equal(got, tt.want) {
			t.Errorf("SplitStatements(%q) = %q, want %q", tt.sql, got, tt.want)
		}
	}
}
