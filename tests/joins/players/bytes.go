package players

import "io"

// reader takes values from the front of a packet. What is missing reads as
// zero: a client for tests does not have to survive a hostile server.
type reader struct{ b []byte }

func (r *reader) ReadByte() (byte, error) {
	if len(r.b) == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	c := r.b[0]
	r.b = r.b[1:]
	return c, nil
}

func (r *reader) varint() int {
	n, _ := readVarint(r)
	return n
}

func (r *reader) take(n int) []byte {
	n = max(0, min(n, len(r.b)))
	b := r.b[:n]
	r.b = r.b[n:]
	return b
}

func (r *reader) str() string { return string(r.take(r.varint())) }

func readVarint(r io.ByteReader) (int, error) {
	var n uint32
	for i := range 5 {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		n |= uint32(c&0x7f) << (7 * i)
		if c < 0x80 {
			break
		}
	}
	return int(int32(n)), nil
}

func varint(n int) []byte {
	u, b := uint32(int32(n)), []byte(nil)
	for u >= 0x80 {
		b = append(b, byte(u)|0x80)
		u >>= 7
	}
	return append(b, byte(u))
}

func text(s string) []byte { return append(varint(len(s)), s...) }
