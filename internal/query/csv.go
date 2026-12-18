package query

import (
	"bytes"
	"errors"
	"io"
)

var errOutputFull = errors.New("output size limit reached")

// csvWriter writes rows as CSV and refuses a row that would take the output
// past max bytes. It quotes empty strings, so a NULL, written as an empty
// field, differs from an empty string; encoding/csv writes both the same way.
type csvWriter struct {
	out     io.Writer
	max     int
	written int
	buf     []byte
}

func (w *csvWriter) writeRow(fields [][]byte) error {
	w.buf = w.buf[:0]
	for i, field := range fields {
		if i > 0 {
			w.buf = append(w.buf, ',')
		}
		if field != nil {
			w.buf = appendField(w.buf, field)
		}
	}
	w.buf = append(w.buf, '\n')
	if w.written+len(w.buf) > w.max {
		return errOutputFull
	}
	n, err := w.out.Write(w.buf)
	w.written += n
	return err
}

func appendField(buf, field []byte) []byte {
	if len(field) > 0 && !bytes.ContainsAny(field, ",\"\r\n") {
		return append(buf, field...)
	}
	buf = append(buf, '"')
	buf = append(buf, bytes.ReplaceAll(field, []byte(`"`), []byte(`""`))...)
	return append(buf, '"')
}
