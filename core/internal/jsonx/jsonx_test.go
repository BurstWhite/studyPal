package jsonx

import (
	"testing"
)

// The expected strings are what JavaScript's JSON.stringify returns for the
// same values.

func TestMarshalDoesNotEscapeHTMLCharacters(t *testing.T) {
	got, err := Marshal(map[string]string{"a": "<b>&</b>"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":"<b>&</b>"}`; string(got) != want {
		t.Errorf("Marshal = %s, want %s", got, want)
	}
}

func TestMarshalEscapesControlCharactersLikeJavaScript(t *testing.T) {
	got := String("\b\f\n\r\t\x01\x1f\x7f/\"\\")
	want := `"\b\f\n\r\t\u0001\u001f` + "\x7f" + `/\"\\"`
	if got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
	// A backslash followed by the letters u2028 is text, not an escape.
	if got, want := String(`a\u2028 "\`), `"a\\u2028 \"\\"`; got != want {
		t.Errorf("String = %s, want %s", got, want)
	}
}

func TestMarshalKeepsNonASCIITextRaw(t *testing.T) {
	if got, want := String("日程 😀"), `"日程 😀"`; got != want {
		t.Errorf("String = %s, want %s", got, want)
	}
}

// Calendar hashes are computed over this encoding, so it must match what the
// TypeScript version wrote.
func TestMarshalLeavesLineSeparatorsRawLikeJavaScript(t *testing.T) {
	if got, want := String("a\u2028b\u2029c"), "\"a\u2028b\u2029c\""; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}

func TestMarshalIndentMatchesJavaScriptIndentation(t *testing.T) {
	value := map[string]any{
		"a": []any{1, map[string]any{"b": []any{}}},
		"c": map[string]any{},
		"d": "x",
	}
	got, err := MarshalIndent(value)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n" +
		"  \"a\": [\n" +
		"    1,\n" +
		"    {\n" +
		"      \"b\": []\n" +
		"    }\n" +
		"  ],\n" +
		"  \"c\": {},\n" +
		"  \"d\": \"x\"\n" +
		"}"
	if string(got) != want {
		t.Errorf("MarshalIndent =\n%s\nwant\n%s", got, want)
	}
}

// Go encodes a nil slice as null where JavaScript would have written [], so
// callers must pass empty slices. This pins the difference down.
func TestNilSliceIsNullEmptySliceIsEmptyArray(t *testing.T) {
	var nothing []int
	if got := String(nothing); got != "null" {
		t.Errorf("nil slice = %s", got)
	}
	if got := String([]int{}); got != "[]" {
		t.Errorf("empty slice = %s", got)
	}
}

func TestMarshalFailureIsReported(t *testing.T) {
	if _, err := Marshal(map[string]any{"f": func() {}}); err == nil {
		t.Error("Marshal of a function succeeded")
	}
}
