package query

import (
	"bytes"
	"errors"
	"testing"
)

func TestCSVWriter(t *testing.T) {
	var out bytes.Buffer
	w := &csvWriter{out: &out, max: 1 << 20}
	rows := [][][]byte{
		{[]byte("id"), []byte("note")},
		{[]byte("1"), nil},
		{[]byte("2"), []byte("")},
		{[]byte("3"), []byte(`say "hi", then
leave`)},
		{[]byte(" 4 "), []byte("a\rb")},
	}
	for _, row := range rows {
		if err := w.writeRow(row); err != nil {
			t.Fatal(err)
		}
	}
	want := "id,note\n1,\n2,\"\"\n3,\"say \"\"hi\"\", then\nleave\"\n 4 ,\"a\rb\"\n"
	if out.String() != want {
		t.Errorf("CSV = %q, want %q", out.String(), want)
	}
}

func TestCSVWriterLimit(t *testing.T) {
	var out bytes.Buffer
	w := &csvWriter{out: &out, max: 10}
	if err := w.writeRow([][]byte{[]byte("12345")}); err != nil {
		t.Fatal(err)
	}
	if err := w.writeRow([][]byte{[]byte("67890")}); !errors.Is(err, errOutputFull) {
		t.Fatalf("second row = %v, want errOutputFull", err)
	}
	if out.String() != "12345\n" {
		t.Errorf("output = %q, the refused row must not be written", out.String())
	}
}
