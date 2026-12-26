// Package jsonx encodes JSON the way JavaScript's JSON.stringify does: without
// escaping <, >, & and the Unicode line separators. Stored messages and calendar hashes written by earlier
// versions of studyPal were produced that way and have to keep matching.
package jsonx

import (
	"bytes"
	"encoding/json"
)

// Marshal encodes v compactly.
func Marshal(v any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return rawSeparators(bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))), nil
}

// rawSeparators writes U+2028 and U+2029 as themselves. encoding/json escapes
// them even when told not to escape HTML; JSON.stringify does not.
func rawSeparators(encoded []byte) []byte {
	if !bytes.Contains(encoded, []byte(`\u202`)) {
		return encoded
	}
	out := make([]byte, 0, len(encoded))
	for i := 0; i < len(encoded); i++ {
		rest := encoded[i:]
		switch {
		case bytes.HasPrefix(rest, []byte(`\u2028`)):
			out = append(out, "\u2028"...)
			i += 5
		case bytes.HasPrefix(rest, []byte(`\u2029`)):
			out = append(out, "\u2029"...)
			i += 5
		case rest[0] == '\\':
			// Copied with what it escapes, so that the text \\u2028 stays as it is.
			out = append(out, rest[0], rest[1])
			i++
		default:
			out = append(out, rest[0])
		}
	}
	return out
}

// MarshalIndent encodes v with two-space indentation.
func MarshalIndent(v any) ([]byte, error) {
	compact, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := json.Indent(&buffer, compact, "", "  "); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// String encodes v and returns it as text; for values that cannot fail.
func String(v any) string {
	data, err := Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}
