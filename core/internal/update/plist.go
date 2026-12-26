package update

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
)

// bundleVersion returns CFBundleShortVersionString from an Info.plist, which
// may be XML or binary.
func bundleVersion(infoPlist string) (string, error) {
	data, err := os.ReadFile(infoPlist)
	if err != nil {
		return "", err
	}
	if bytes.HasPrefix(data, []byte("bplist00")) {
		// Converting with the system tool avoids a binary plist parser.
		data, err = exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", infoPlist).Output()
		if err != nil {
			return "", err
		}
	}
	version, found, err := plistString(data, "CFBundleShortVersionString")
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("Info.plist has no CFBundleShortVersionString")
	}
	return version, nil
}

// plistString returns the string under key in the top-level dictionary of an
// XML property list. Keys of nested dictionaries are skipped.
func plistString(data []byte, key string) (string, bool, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	// lastKey is the key just read at the top level, until a value replaces it.
	lastKey := ""
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if end, ok := token.(xml.EndElement); ok {
			if end.Name.Local == "dict" {
				depth--
			}
			continue
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if depth == 1 && start.Name.Local != "key" {
			if start.Name.Local == "string" && lastKey == key {
				var value string
				if err := decoder.DecodeElement(&value, &start); err != nil {
					return "", false, err
				}
				return value, true, nil
			}
			lastKey = ""
		}
		switch start.Name.Local {
		case "dict":
			depth++
		case "key":
			if depth == 1 {
				if err := decoder.DecodeElement(&lastKey, &start); err != nil {
					return "", false, err
				}
			}
		}
	}
}
