// @file bplist.go
// @description Apple's binary property list ("bplist00"), the body format of every AirPlay 2 control message. Only what AirPlay uses is written: dictionaries with string keys, arrays, strings, integers, reals, booleans and data. Reading also accepts dates and UIDs (returned as numbers) so a message with one is not refused. Rules: map keys are written in sorted order so output is stable; Go values map as map[string]any, []any, string, int/int64/uint64, float64, bool, []byte.
// Used by: session.go and events.go (every request and event), and their tests.
package airplay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"unicode/utf16"
)

// MarshalPlist encodes v as a binary property list.
func MarshalPlist(v any) ([]byte, error) {
	w := &plistWriter{}
	if _, err := w.add(v); err != nil {
		return nil, err
	}
	n := len(w.objects)
	refSize := sizeFor(uint64(n))
	var out bytes.Buffer
	out.WriteString("bplist00")
	offsets := make([]uint64, n)
	for i, obj := range w.objects {
		offsets[i] = uint64(out.Len())
		obj(&out, refSize)
	}
	tableAt := uint64(out.Len())
	offSize := sizeFor(tableAt)
	for _, off := range offsets {
		writeSized(&out, off, offSize)
	}
	out.Write(make([]byte, 6))
	out.WriteByte(byte(offSize))
	out.WriteByte(byte(refSize))
	_ = binary.Write(&out, binary.BigEndian, uint64(n))
	_ = binary.Write(&out, binary.BigEndian, uint64(0))
	_ = binary.Write(&out, binary.BigEndian, tableAt)
	return out.Bytes(), nil
}

type plistWriter struct {
	// Each object writes itself once reference sizes are known.
	objects []func(out *bytes.Buffer, refSize int)
}

func (w *plistWriter) reserve() int {
	w.objects = append(w.objects, nil)
	return len(w.objects) - 1
}

func (w *plistWriter) add(v any) (int, error) {
	id := w.reserve()
	switch x := v.(type) {
	case nil:
		w.objects[id] = func(out *bytes.Buffer, _ int) { out.WriteByte(0x00) }
	case bool:
		w.objects[id] = func(out *bytes.Buffer, _ int) {
			if x {
				out.WriteByte(0x09)
			} else {
				out.WriteByte(0x08)
			}
		}
	case int:
		w.objects[id] = intObject(int64(x))
	case int32:
		w.objects[id] = intObject(int64(x))
	case int64:
		w.objects[id] = intObject(x)
	case uint32:
		w.objects[id] = intObject(int64(x))
	case uint64:
		w.objects[id] = intObject(int64(x))
	case float64:
		w.objects[id] = func(out *bytes.Buffer, _ int) {
			out.WriteByte(0x23)
			_ = binary.Write(out, binary.BigEndian, math.Float64bits(x))
		}
	case string:
		w.objects[id] = stringObject(x)
	case []byte:
		w.objects[id] = func(out *bytes.Buffer, _ int) {
			writeMarker(out, 0x40, len(x))
			out.Write(x)
		}
	case []any:
		refs := make([]int, len(x))
		for i, item := range x {
			ref, err := w.add(item)
			if err != nil {
				return 0, err
			}
			refs[i] = ref
		}
		w.objects[id] = func(out *bytes.Buffer, refSize int) {
			writeMarker(out, 0xA0, len(refs))
			for _, r := range refs {
				writeSized(out, uint64(r), refSize)
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		keyRefs, valRefs := make([]int, len(keys)), make([]int, len(keys))
		for i, k := range keys {
			ref, _ := w.add(k)
			keyRefs[i] = ref
		}
		for i, k := range keys {
			ref, err := w.add(x[k])
			if err != nil {
				return 0, err
			}
			valRefs[i] = ref
		}
		w.objects[id] = func(out *bytes.Buffer, refSize int) {
			writeMarker(out, 0xD0, len(keys))
			for _, r := range keyRefs {
				writeSized(out, uint64(r), refSize)
			}
			for _, r := range valRefs {
				writeSized(out, uint64(r), refSize)
			}
		}
	default:
		return 0, fmt.Errorf("plist: cannot encode %T", v)
	}
	return id, nil
}

func intObject(x int64) func(*bytes.Buffer, int) {
	return func(out *bytes.Buffer, _ int) { writeInt(out, x) }
}

func writeInt(out *bytes.Buffer, x int64) {
	switch {
	case x < 0 || x > math.MaxUint32:
		out.WriteByte(0x13)
		_ = binary.Write(out, binary.BigEndian, x)
	case x > math.MaxUint16:
		out.WriteByte(0x12)
		_ = binary.Write(out, binary.BigEndian, uint32(x))
	case x > math.MaxUint8:
		out.WriteByte(0x11)
		_ = binary.Write(out, binary.BigEndian, uint16(x))
	default:
		out.WriteByte(0x10)
		out.WriteByte(byte(x))
	}
}

func stringObject(s string) func(*bytes.Buffer, int) {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	return func(out *bytes.Buffer, _ int) {
		if ascii {
			writeMarker(out, 0x50, len(s))
			out.WriteString(s)
			return
		}
		units := utf16.Encode([]rune(s))
		writeMarker(out, 0x60, len(units))
		for _, u := range units {
			_ = binary.Write(out, binary.BigEndian, u)
		}
	}
}

// writeMarker writes a type nibble with its count: counts of 15 and more follow as an integer object.
func writeMarker(out *bytes.Buffer, kind byte, count int) {
	if count < 15 {
		out.WriteByte(kind | byte(count))
		return
	}
	out.WriteByte(kind | 0x0F)
	writeInt(out, int64(count))
}

func sizeFor(max uint64) int {
	switch {
	case max <= math.MaxUint8:
		return 1
	case max <= math.MaxUint16:
		return 2
	case max <= math.MaxUint32:
		return 4
	}
	return 8
}

func writeSized(out *bytes.Buffer, v uint64, size int) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	out.Write(buf[8-size:])
}

var errPlist = errors.New("plist: malformed binary property list")

// UnmarshalPlist decodes a binary property list into Go values (see the file header for the mapping).
func UnmarshalPlist(data []byte) (any, error) {
	if len(data) < 40 || string(data[:6]) != "bplist" {
		return nil, errPlist
	}
	trailer := data[len(data)-32:]
	r := &plistReader{
		data:    data,
		offSize: int(trailer[6]),
		refSize: int(trailer[7]),
		count:   binary.BigEndian.Uint64(trailer[8:16]),
		table:   binary.BigEndian.Uint64(trailer[24:32]),
	}
	top := binary.BigEndian.Uint64(trailer[16:24])
	if r.offSize < 1 || r.offSize > 8 || r.refSize < 1 || r.refSize > 8 || r.count > uint64(len(data)) || r.table > uint64(len(data)) {
		return nil, errPlist
	}
	return r.object(top, 0)
}

type plistReader struct {
	data             []byte
	offSize, refSize int
	count, table     uint64
}

func (r *plistReader) sized(at uint64, size int) (uint64, error) {
	if at+uint64(size) > uint64(len(r.data)) {
		return 0, errPlist
	}
	var v uint64
	for _, b := range r.data[at : at+uint64(size)] {
		v = v<<8 | uint64(b)
	}
	return v, nil
}

// count reads a marker's count: the low nibble, or the integer object after it when the nibble is 15.
func (r *plistReader) length(at uint64) (n, next uint64, err error) {
	low := uint64(r.data[at] & 0x0F)
	if low != 0x0F {
		return low, at + 1, nil
	}
	if at+1 >= uint64(len(r.data)) || r.data[at+1]&0xF0 != 0x10 {
		return 0, 0, errPlist
	}
	size := 1 << (r.data[at+1] & 0x0F)
	v, err := r.sized(at+2, size)
	return v, at + 2 + uint64(size), err
}

func (r *plistReader) object(ref uint64, depth int) (any, error) {
	if ref >= r.count || depth > 32 {
		return nil, errPlist
	}
	at, err := r.sized(r.table+ref*uint64(r.offSize), r.offSize)
	if err != nil || at >= uint64(len(r.data)) {
		return nil, errPlist
	}
	marker := r.data[at]
	switch marker & 0xF0 {
	case 0x00:
		switch marker {
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		}
		return nil, nil
	case 0x10:
		size := 1 << (marker & 0x0F)
		if size > 8 {
			// 16-byte integers: the low 8 bytes carry every value AirPlay sends.
			v, err := r.sized(at+1+uint64(size)-8, 8)
			return int64(v), err
		}
		v, err := r.sized(at+1, size)
		return int64(v), err
	case 0x20:
		size := 1 << (marker & 0x0F)
		v, err := r.sized(at+1, size)
		if err != nil {
			return nil, err
		}
		if size == 4 {
			return float64(math.Float32frombits(uint32(v))), nil
		}
		return math.Float64frombits(v), nil
	case 0x30:
		v, err := r.sized(at+1, 8)
		return math.Float64frombits(v), err
	case 0x40, 0x50, 0x60:
		n, start, err := r.length(at)
		if err != nil {
			return nil, err
		}
		width := uint64(1)
		if marker&0xF0 == 0x60 {
			width = 2
		}
		if start+n*width > uint64(len(r.data)) {
			return nil, errPlist
		}
		raw := r.data[start : start+n*width]
		switch marker & 0xF0 {
		case 0x40:
			return append([]byte(nil), raw...), nil
		case 0x50:
			return string(raw), nil
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[2*i:])
		}
		return string(utf16.Decode(units)), nil
	case 0x80:
		v, err := r.sized(at+1, int(marker&0x0F)+1)
		return int64(v), err
	case 0xA0, 0xC0:
		n, start, err := r.length(at)
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, min(n, 1024))
		for i := uint64(0); i < n; i++ {
			ref, err := r.sized(start+i*uint64(r.refSize), r.refSize)
			if err != nil {
				return nil, err
			}
			item, err := r.object(ref, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, nil
	case 0xD0:
		n, start, err := r.length(at)
		if err != nil {
			return nil, err
		}
		out := make(map[string]any, min(n, 1024))
		for i := uint64(0); i < n; i++ {
			kref, err := r.sized(start+i*uint64(r.refSize), r.refSize)
			if err != nil {
				return nil, err
			}
			vref, err := r.sized(start+(n+i)*uint64(r.refSize), r.refSize)
			if err != nil {
				return nil, err
			}
			k, err := r.object(kref, depth+1)
			if err != nil {
				return nil, err
			}
			v, err := r.object(vref, depth+1)
			if err != nil {
				return nil, err
			}
			out[fmt.Sprint(k)] = v
		}
		return out, nil
	}
	return nil, errPlist
}

// plistDict decodes data and returns it when it is a dictionary.
func plistDict(data []byte) (map[string]any, bool) {
	v, err := UnmarshalPlist(data)
	if err != nil {
		return nil, false
	}
	d, ok := v.(map[string]any)
	return d, ok
}
