package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// errNotObject is returned for JSON that is valid but is not an object.
var errNotObject = errors.New("not a JSON object")

// member is one key of an object. Its value is kept as the raw text it was
// read as, so editing one setting leaves every other value untouched.
type member struct {
	key   string
	value json.RawMessage
}

// object is a JSON object that keeps its keys in the order they were read.
// encoding/json maps would reorder them, and the user's settings file is
// theirs to keep as it is.
type object []member

// parseObject reads a JSON object. A key given twice keeps its first place
// and takes its last value, as JavaScript's JSON.parse does.
func parseObject(data []byte) (object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	open, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := open.(json.Delim); !ok || delim != '{' {
		return nil, errNotObject
	}
	var obj object
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		obj = obj.set(key.(string), value)
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the JSON object")
	}
	return obj, nil
}

// get returns the raw value of key.
func (o object) get(key string) (json.RawMessage, bool) {
	for _, m := range o {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

// set replaces the value of key in place, or appends the key if it is new.
func (o object) set(key string, value json.RawMessage) object {
	for i := range o {
		if o[i].key == key {
			o[i].value = value
			return o
		}
	}
	return append(o, member{key: key, value: value})
}

// delete removes key if it is present.
func (o object) delete(key string) object {
	for i := range o {
		if o[i].key == key {
			return append(o[:i], o[i+1:]...)
		}
	}
	return o
}

// encode writes the object on one line. Values are copied as they were read.
func (o object) encode() json.RawMessage {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, m := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(jsonx.String(m.key))
		buf.WriteByte(':')
		buf.Write(m.value)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

// indentJSON lays out JSON with two-space indentation, the way
// JSON.stringify(value, null, 2) does. Key order and number text are kept.
func indentJSON(raw json.RawMessage) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// isNull reports whether raw is the JSON null.
func isNull(raw json.RawMessage) bool { return string(raw) == "null" }

// truthy reports whether a JSON value is truthy in JavaScript.
func truthy(raw json.RawMessage) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != ""
	}
	return true
}
