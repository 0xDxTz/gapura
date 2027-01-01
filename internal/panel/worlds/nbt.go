package worlds

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"unicode/utf16"
	"unicode/utf8"
)

// This is as much of Mojang's NBT format as level.dat needs: it only reads, and
// it drops long arrays, which hold nothing we ask for. The file comes from a
// stranger, so depth, bytes and the number of values are limited.
// https://minecraft.wiki/w/NBT_format
const (
	maxNBTDepth  = 512 // as in the game
	maxNBTBytes  = 32 << 20
	maxNBTValues = 400_000
)

var errNBT = errors.New("level.dat is not valid")

type compound map[string]any

// at follows names into nested compounds.
func (c compound) at(names ...string) compound {
	for _, n := range names {
		c, _ = c[n].(compound)
	}
	return c
}

func (c compound) text(name string) string { s, _ := c[name].(string); return s }

func (c compound) number(name string) int64 { n, _ := c[name].(int64); return n }

// texts returns the strings in a list.
func (c compound) texts(name string) []string {
	list, _ := c[name].([]any)
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (c compound) compounds(name string) []compound {
	list, _ := c[name].([]any)
	var out []compound
	for _, v := range list {
		if v, ok := v.(compound); ok {
			out = append(out, v)
		}
	}
	return out
}

// readNBT reads a gzip-compressed file, as level.dat is one.
func readNBT(r io.Reader) (compound, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, errNBT
	}
	capped := &io.LimitedReader{R: zr, N: maxNBTBytes}
	d := &nbt{r: bufio.NewReader(capped), values: maxNBTValues}
	if d.byte() != 10 {
		return nil, errNBT
	}
	d.string()
	c := d.compound(0)
	if d.err != nil {
		return nil, errNBT
	}
	// The checksum comes last, and only it tells that nothing is damaged.
	if _, err := io.Copy(io.Discard, d.r); err != nil || capped.N <= 0 {
		return nil, errNBT
	}
	return c, nil
}

// nbt remembers the first error; after it everything reads as zero.
type nbt struct {
	r      *bufio.Reader
	values int
	err    error
	buf    [8]byte
}

func (d *nbt) fail() {
	if d.err == nil {
		d.err = errNBT
	}
}

func (d *nbt) read(n int) []byte {
	b := d.buf[:n]
	if d.err == nil {
		_, d.err = io.ReadFull(d.r, b)
	}
	if d.err != nil {
		clear(b)
	}
	return b
}

func (d *nbt) byte() byte { return d.read(1)[0] }

func (d *nbt) length() int {
	n := int32(binary.BigEndian.Uint32(d.read(4)))
	if n < 0 {
		d.fail()
		return 0
	}
	return int(n)
}

func (d *nbt) skip(n int64) {
	if d.err == nil {
		_, d.err = io.CopyN(io.Discard, d.r, n)
	}
}

func (d *nbt) string() string {
	b := make([]byte, binary.BigEndian.Uint16(d.read(2)))
	if d.err == nil {
		_, d.err = io.ReadFull(d.r, b)
	}
	if d.err != nil {
		return ""
	}
	return javaString(b)
}

func (d *nbt) compound(depth int) compound {
	c := compound{}
	for d.err == nil {
		tag := d.byte()
		if tag == 0 {
			break
		}
		name := d.string()
		if v := d.value(tag, depth+1); v != nil {
			c[name] = v
		}
	}
	return c
}

// value returns int64, float64, string, []any, compound, or nil for what is
// left out. Of arrays only those of four numbers stay: these are UUIDs.
func (d *nbt) value(tag byte, depth int) any {
	if d.values--; d.values < 0 || depth > maxNBTDepth {
		d.fail()
	}
	if d.err != nil {
		return nil
	}
	switch tag {
	case 1:
		return int64(int8(d.byte()))
	case 2:
		return int64(int16(binary.BigEndian.Uint16(d.read(2))))
	case 3:
		return int64(int32(binary.BigEndian.Uint32(d.read(4))))
	case 4:
		return int64(binary.BigEndian.Uint64(d.read(8)))
	case 5:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(d.read(4))))
	case 6:
		return math.Float64frombits(binary.BigEndian.Uint64(d.read(8)))
	case 7:
		d.skip(int64(d.length()))
	case 8:
		return d.string()
	case 9:
		of, n := d.byte(), d.length()
		if of == 0 && n > 0 {
			d.fail()
		}
		list := []any{}
		for range n {
			if d.err != nil {
				return nil
			}
			if v := d.value(of, depth+1); v != nil {
				list = append(list, v)
			}
		}
		return list
	case 10:
		return d.compound(depth)
	case 11:
		n := d.length()
		if n != 4 {
			d.skip(4 * int64(n))
			return nil
		}
		var id uuid
		copy(id[:8], d.read(8))
		copy(id[8:], d.read(8))
		return id
	case 12:
		d.skip(8 * int64(d.length()))
	default:
		d.fail()
	}
	return nil
}

// javaString decodes what Java writes: characters beyond the first 65536 are
// two surrogates of three bytes each, and zero is two bytes.
func javaString(b []byte) string {
	plain := true
	for i, c := range b {
		if c == 0xC0 || c == 0xED && i+1 < len(b) && b[i+1] >= 0xA0 {
			plain = false
			break
		}
	}
	if plain && utf8.Valid(b) {
		return string(b)
	}
	out := make([]rune, 0, len(b))
	for i := 0; i < len(b); {
		r, n := javaRune(b[i:])
		if utf16.IsSurrogate(r) {
			low, m := javaRune(b[i+n:])
			if full := utf16.DecodeRune(r, low); full != utf8.RuneError {
				r, n = full, n+m
			} else {
				r = utf8.RuneError
			}
		}
		out = append(out, r)
		i += n
	}
	return string(out)
}

func javaRune(b []byte) (rune, int) {
	tail := func(i int) bool { return i < len(b) && b[i]&0xC0 == 0x80 }
	switch {
	case len(b) == 0:
		return utf8.RuneError, 0
	case b[0] < 0x80:
		return rune(b[0]), 1
	case b[0]&0xE0 == 0xC0 && tail(1):
		return rune(b[0]&0x1F)<<6 | rune(b[1]&0x3F), 2
	case b[0]&0xF0 == 0xE0 && tail(1) && tail(2):
		return rune(b[0]&0x0F)<<12 | rune(b[1]&0x3F)<<6 | rune(b[2]&0x3F), 3
	}
	return utf8.RuneError, 1
}
