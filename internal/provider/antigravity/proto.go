package antigravity

import (
	"encoding/binary"
	"time"
)

// message holds the fields of a protobuf message by number. Values are uint64
// for integers and []byte for everything with a length.
type message map[uint64][]any

// decode reads the wire format of a message. It keeps the fields before the
// first malformed one.
func decode(data []byte) message {
	fields := make(message)
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 || tag>>3 == 0 {
			return fields
		}
		data = data[n:]
		number := tag >> 3
		switch tag & 7 {
		case 0: // varint
			value, n := binary.Uvarint(data)
			if n <= 0 {
				return fields
			}
			fields[number] = append(fields[number], value)
			data = data[n:]
		case 2: // length-delimited
			size, n := binary.Uvarint(data)
			if n <= 0 || size > uint64(len(data)-n) {
				return fields
			}
			data = data[n:]
			fields[number] = append(fields[number], data[:size:size])
			data = data[size:]
		case 1, 5: // fixed 64 or 32 bits, unused here
			size := 8
			if tag&7 == 5 {
				size = 4
			}
			if len(data) < size {
				return fields
			}
			data = data[size:]
		default:
			return fields
		}
	}
	return fields
}

func (m message) bytes(number uint64) []byte {
	for _, v := range m[number] {
		if b, ok := v.([]byte); ok {
			return b
		}
	}
	return nil
}

func (m message) text(number uint64) string     { return string(m.bytes(number)) }
func (m message) message(number uint64) message { return decode(m.bytes(number)) }

// count returns an integer field, or 0 if it is missing or implausible.
func (m message) count(number uint64) int64 {
	const limit = 1 << 40
	for _, v := range m[number] {
		if n, ok := v.(uint64); ok && n < limit {
			return int64(n)
		}
	}
	return 0
}

// time returns a google.protobuf.Timestamp field, or the zero time.
func (m message) time(number uint64) time.Time {
	stamp := m.message(number)
	const latest = 4_102_444_800 // the year 2100; larger values are not seconds
	seconds := stamp.count(1)
	if seconds <= 0 || seconds >= latest {
		return time.Time{}
	}
	return time.Unix(seconds, stamp.count(2)%1e9).UTC()
}

// integers returns a repeated integer field, packed or not.
func (m message) integers(number uint64) []int64 {
	var values []int64
	for _, v := range m[number] {
		switch v := v.(type) {
		case uint64:
			values = append(values, int64(v))
		case []byte:
			for len(v) > 0 {
				value, n := binary.Uvarint(v)
				if n <= 0 {
					break
				}
				values = append(values, int64(value))
				v = v[n:]
			}
		}
	}
	return values
}
