package ebml

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// Reader walks EBML elements on a seekable stream.
type Reader struct {
	r   io.ReadSeeker
	pos int64
}

func NewReader(r io.ReadSeeker) *Reader {
	return &Reader{r: r}
}

func (r *Reader) Pos() int64 { return r.pos }

func (r *Reader) Seek(pos int64) error {
	if _, err := r.r.Seek(pos, io.SeekStart); err != nil {
		return err
	}
	r.pos = pos
	return nil
}

func (r *Reader) Skip(n int64) error {
	if n < 0 {
		return fmt.Errorf("negative skip")
	}
	return r.Seek(r.pos + n)
}

func (r *Reader) ReadFull(p []byte) error {
	n, err := io.ReadFull(r.r, p)
	r.pos += int64(n)
	return err
}

func (r *Reader) ReadByte() (byte, error) {
	var b [1]byte
	if err := r.ReadFull(b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// ReadVINT reads an EBML variable-size integer. If keepMarker is true the
// length marker bit is preserved (used for element IDs).
func (r *Reader) ReadVINT(keepMarker bool) (value uint64, width int, unknown bool, err error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, 0, false, err
	}
	width = 1
	mask := byte(0x80)
	for width <= 8 && first&mask == 0 {
		width++
		mask >>= 1
	}
	if width > 8 {
		return 0, 0, false, fmt.Errorf("invalid vint at %d", r.pos-1)
	}
	value = uint64(first)
	if !keepMarker {
		value = uint64(first & (mask - 1))
	}
	allOnes := (first & (mask - 1)) == (mask - 1)
	for i := 1; i < width; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, 0, false, err
		}
		value = (value << 8) | uint64(b)
		if b != 0xFF {
			allOnes = false
		}
	}
	if !keepMarker && allOnes {
		unknown = true
	}
	return value, width, unknown, nil
}

func (r *Reader) ReadID() (uint32, error) {
	v, width, _, err := r.ReadVINT(true)
	if err != nil {
		return 0, err
	}
	if width > 4 {
		return 0, fmt.Errorf("element id too wide: %d", width)
	}
	return uint32(v), nil
}

func (r *Reader) ReadSize() (size int64, unknown bool, err error) {
	v, _, unknown, err := r.ReadVINT(false)
	if err != nil {
		return 0, false, err
	}
	if unknown {
		return -1, true, nil
	}
	if v > math.MaxInt64 {
		return 0, false, fmt.Errorf("element size overflow")
	}
	return int64(v), false, nil
}

type Header struct {
	ID      uint32
	Size    int64
	Unknown bool
	Offset  int64
	HeaderN int64
}

func (h Header) DataStart() int64 { return h.Offset + h.HeaderN }

func (h Header) DataEnd() int64 {
	if h.Unknown {
		return -1
	}
	return h.DataStart() + h.Size
}

func (r *Reader) ReadHeader() (Header, error) {
	off := r.pos
	id, err := r.ReadID()
	if err != nil {
		return Header{}, err
	}
	size, unknown, err := r.ReadSize()
	if err != nil {
		return Header{}, err
	}
	return Header{
		ID:      id,
		Size:    size,
		Unknown: unknown,
		Offset:  off,
		HeaderN: r.pos - off,
	}, nil
}

func (r *Reader) ReadUint(n int64) (uint64, error) {
	if n <= 0 || n > 8 {
		return 0, fmt.Errorf("invalid uint size %d", n)
	}
	var buf [8]byte
	if err := r.ReadFull(buf[8-n:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(buf[:]), nil
}

func (r *Reader) ReadFloat(n int64) (float64, error) {
	switch n {
	case 4:
		v, err := r.ReadUint(4)
		if err != nil {
			return 0, err
		}
		return float64(math.Float32frombits(uint32(v))), nil
	case 8:
		v, err := r.ReadUint(8)
		if err != nil {
			return 0, err
		}
		return math.Float64frombits(v), nil
	default:
		return 0, fmt.Errorf("invalid float size %d", n)
	}
}

func (r *Reader) ReadString(n int64) (string, error) {
	if n < 0 {
		return "", fmt.Errorf("invalid string size")
	}
	if n == 0 {
		return "", nil
	}
	buf := make([]byte, n)
	if err := r.ReadFull(buf); err != nil {
		return "", err
	}
	// Matroska strings may be padded with NULs.
	for len(buf) > 0 && buf[len(buf)-1] == 0 {
		buf = buf[:len(buf)-1]
	}
	return string(buf), nil
}

func (r *Reader) ReadBytes(n int64) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("invalid binary size")
	}
	if n == 0 {
		return []byte{}, nil
	}
	buf := make([]byte, n)
	if err := r.ReadFull(buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func AppendVINTSize(dst []byte, size uint64) []byte {
	switch {
	case size < 0x7F:
		return append(dst, byte(size)|0x80)
	case size < 0x3FFF:
		return append(dst, byte(size>>8)|0x40, byte(size))
	case size < 0x1FFFFF:
		return append(dst, byte(size>>16)|0x20, byte(size>>8), byte(size))
	case size < 0x0FFFFFFF:
		return append(dst, byte(size>>24)|0x10, byte(size>>16), byte(size>>8), byte(size))
	default:
		return append(dst, 0x08, byte(size>>24), byte(size>>16), byte(size>>8), byte(size))
	}
}

func AppendID(dst []byte, id uint32) []byte {
	switch {
	case id <= 0xFF:
		return append(dst, byte(id))
	case id <= 0xFFFF:
		return append(dst, byte(id>>8), byte(id))
	case id <= 0xFFFFFF:
		return append(dst, byte(id>>16), byte(id>>8), byte(id))
	default:
		return append(dst, byte(id>>24), byte(id>>16), byte(id>>8), byte(id))
	}
}

func AppendUint(dst []byte, v uint64, n int) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	return append(dst, buf[8-n:]...)
}
