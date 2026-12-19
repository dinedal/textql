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
		{"\ufeffSELECT * FROM stdin;", []string{"SELECT * FROM stdin"}},
		{"\ufeff-- comment\nUPDATE t SET x=1;", []string{"-- comment\nUPDATE t SET x=1"}},
		{`/* comment to EOF`, nil},
		{`SELECT 1; SELECT /* unfinished;`, []string{`SELECT 1`, `SELECT /* unfinished;`}},
	} {
		if got, err := SplitStatements(tt.sql); err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("SplitStatements(%q) = %q, %v; want %q", tt.sql, got, err, tt.want)
		}
	}
}

func TestUnterminatedQuotes(t *testing.T) {
	for _, quote := range []string{"'", `"`, "[", "`"} {
		if got, err := SplitStatements("select 1; select " + quote + "unfinished;"); err == nil || got != nil {
			t.Errorf("unfinished %s: statements %q, error %v", quote, got, err)
		}
	}
}
