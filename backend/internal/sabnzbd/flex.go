// @file flex.go
// @description JSON field types that accept a value as SABnzbd may send it: as a number or as a string ("64", "3049.61",
// "True"). The type of a field has changed between SABnzbd releases, so decoding by the exact type would break on an
// upgrade. Values that cannot be read become zero instead of failing the whole answer.
// Used by: api.go, client.go.
package sabnzbd

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := unquote(b)
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		*f = 0
		return nil
	}
	*f = flexFloat(n)
	return nil
}

type flexInt int64

func (i *flexInt) UnmarshalJSON(b []byte) error {
	var f flexFloat
	_ = f.UnmarshalJSON(b)
	*i = flexInt(f)
	return nil
}

type flexBool bool

func (v *flexBool) UnmarshalJSON(b []byte) error {
	switch strings.ToLower(strings.TrimSpace(unquote(b))) {
	case "true", "1", "yes":
		*v = true
	default:
		*v = false
	}
	return nil
}

type flexString string

func (v *flexString) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		*v = ""
		return nil
	}
	*v = flexString(unquote(b))
	return nil
}

// unquote returns a JSON string's value, or the raw text of any other JSON value.
func unquote(b []byte) string {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return s
		}
	}
	return string(b)
}
