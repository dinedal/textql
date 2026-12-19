package inputs

import (
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/dinedal/textql/v2/test_util"
)

var (
	simple = `a,b,c
1,2,3
4,5,6`

	bad = `a,b,c
1,2,
4,5,6
7,8


9,,10
11,12,13,14
"foo,bar","boo,\"far",","
'foo,bar','"','"'
"test
",multi-line
`
)

func TestCSVInputFakesHeader(t *testing.T) {
	fp := test_util.OpenFileFromString(t, simple)

	opts := &CSVInputOptions{
		HasHeader: false,
		Separator: ',',
		ReadFrom:  fp,
	}

	input, err := NewCSVInput(opts)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"c0", "c1", "c2"}

	if !reflect.DeepEqual(input.Header(), expected) {
		t.Errorf("Header() = %v, want %v", input.Header(), expected)
	}
}

func TestCSVInputReadsHeader(t *testing.T) {
	fp := test_util.OpenFileFromString(t, simple)

	opts := &CSVInputOptions{
		HasHeader: true,
		Separator: ',',
		ReadFrom:  fp,
	}

	input, err := NewCSVInput(opts)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"a", "b", "c"}

	if !reflect.DeepEqual(input.Header(), expected) {
		t.Errorf("Header() = %v, want %v", input.Header(), expected)
	}
}

func TestCSVInputReadsSimple(t *testing.T) {
	fp := test_util.OpenFileFromString(t, simple)

	opts := &CSVInputOptions{
		HasHeader: true,
		Separator: ',',
		ReadFrom:  fp,
	}

	input, err := NewCSVInput(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range [][]string{{"1", "2", "3"}, {"4", "5", "6"}} {
		row, err := input.ReadRecord()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(row, want) {
			t.Errorf("ReadRecord() = %v, want %v", row, want)
		}
	}
}

func TestCSVInputReadsBad(t *testing.T) {
	fp := test_util.OpenFileFromString(t, bad)

	opts := &CSVInputOptions{
		HasHeader: true,
		Separator: ',',
		ReadFrom:  fp,
	}

	input, err := NewCSVInput(opts)
	if err != nil {
		t.Fatal(err)
	}
	expected := [][]string{
		{"1", "2", ""},
		{"4", "5", "6"},
		{"7", "8", ""},
		{"9", "", "10"},
		{"11", "12", "13", "14"},
		{"foo,bar", `boo,\"far`, ","},
		{`'foo`, `bar'`, `'"'`, `'"'`},
		{"test\n", "multi-line", ""},
	}
	for _, want := range expected {
		row, err := input.ReadRecord()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(row, want) {
			t.Errorf("ReadRecord() = %v, want %v", row, want)
		}
	}
	if _, err := input.ReadRecord(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestCSVInputHasAName(t *testing.T) {
	fp := test_util.OpenFileFromString(t, simple)

	opts := &CSVInputOptions{
		HasHeader: true,
		Separator: ',',
		ReadFrom:  fp,
	}

	input, err := NewCSVInput(opts)
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.Base(fp.Name())

	if input.Name() != expected {
		t.Errorf("Name() = %v, want %v", input.Name(), expected)
	}
}

func TestCSVInputBOMAndEOF(t *testing.T) {
	input, err := NewCSVInput(&CSVInputOptions{
		ReadFrom:  strings.NewReader("\ufeff\"first,name\",b\nJane,2\n"),
		HasHeader: true, Separator: ',',
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := input.Header(); !reflect.DeepEqual(got, []string{"first,name", "b"}) {
		t.Fatalf("unexpected header: %q", got)
	}
	if row, err := input.ReadRecord(); err != nil || !reflect.DeepEqual(row, []string{"Jane", "2"}) {
		t.Fatalf("row = %q, error = %v", row, err)
	}
	if _, err := input.ReadRecord(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestShortCSVInput(t *testing.T) {
	for _, header := range []bool{false, true} {
		opts := CSVInputOptions{ReadFrom: strings.NewReader("7"), HasHeader: header, Separator: ','}
		input, err := NewCSVInput(&opts)
		if err != nil {
			t.Fatal(err)
		}
		if header {
			if got := input.Header(); !reflect.DeepEqual(got, []string{"7"}) {
				t.Fatalf("header = %q", got)
			}
		} else if row, err := input.ReadRecord(); err != nil || !reflect.DeepEqual(row, []string{"7"}) {
			t.Fatalf("row = %q, error = %v", row, err)
		}
		opts.ReadFrom = io.MultiReader(strings.NewReader("7"), iotest.ErrReader(io.ErrUnexpectedEOF))
		if _, err := NewCSVInput(&opts); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("lost short read error: %v", err)
		}
	}
}

func TestCSVInputReadFailure(t *testing.T) {
	broken, w := io.Pipe()
	want := errors.New("read interrupted")
	go func() {
		_, _ = io.WriteString(w, "a,b\n")
		w.CloseWithError(want)
	}()
	defer broken.Close()
	input, err := NewCSVInput(&CSVInputOptions{ReadFrom: broken, HasHeader: true, Separator: ','})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := input.ReadRecord(); !errors.Is(err, want) {
		t.Fatalf("lost reader error: %v", err)
	}
}
