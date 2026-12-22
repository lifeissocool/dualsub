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
	if pos < 0 {
		return fmt.Errorf("无效的定位偏移 %d", pos)
	}
	if _, err := r.r.Seek(pos, io.SeekStart); err != nil {
		return fmt.Errorf("定位到 %d 失败: %w", pos, err)
	}
	r.pos = pos
	return nil
}

func (r *Reader) Skip(n int64) error {
	if n < 0 {
		return fmt.Errorf("无效的跳过长度 %d", n)
	}
	next := r.pos + n
	if next < r.pos {
		return fmt.Errorf("跳过长度溢出")
	}
	return r.Seek(next)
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
	if h.Unknown || h.Size < 0 {
		return -1
	}
	start := h.DataStart()
	end := start + h.Size
	if end < start {
		return -1
	}
	return end
}

func (h Header) KnownSize() bool {
	return !h.Unknown && h.Size >= 0 && h.DataEnd() >= 0
}

func (r *Reader) ReadHeader() (Header, error) {
	off := r.pos
	var buf [16]byte
	n, err := r.r.Read(buf[:])
	if n == 0 {
		if err == nil {
			err = io.EOF
		}
		return Header{}, err
	}
	id, idW, err := parseVINT(buf[:n], true)
	if err != nil {
		_ = r.Seek(off)
		return Header{}, fmt.Errorf("invalid vint at %d", off)
	}
	if idW > 4 {
		_ = r.Seek(off)
		return Header{}, fmt.Errorf("element id too wide: %d", idW)
	}
	if n < idW+1 {
		_ = r.Seek(off)
		return Header{}, io.ErrUnexpectedEOF
	}
	sizeVal, sizeW, unknown, err := parseSize(buf[idW:n])
	if err != nil {
		_ = r.Seek(off)
		return Header{}, err
	}
	headerN := idW + sizeW
	if n < headerN {
		_ = r.Seek(off)
		return Header{}, io.ErrUnexpectedEOF
	}
	if err := r.Seek(off + int64(headerN)); err != nil {
		return Header{}, err
	}
	return Header{
		ID:      uint32(id),
		Size:    sizeVal,
		Unknown: unknown,
		Offset:  off,
		HeaderN: int64(headerN),
	}, nil
}

func parseVINT(buf []byte, keepMarker bool) (value uint64, width int, err error) {
	if len(buf) == 0 {
		return 0, 0, io.EOF
	}
	first := buf[0]
	width = 1
	mask := byte(0x80)
	for width <= 8 && first&mask == 0 {
		width++
		mask >>= 1
	}
	if width > 8 {
		return 0, 0, fmt.Errorf("invalid vint")
	}
	if len(buf) < width {
		return 0, 0, io.ErrUnexpectedEOF
	}
	value = uint64(first)
	if !keepMarker {
		value = uint64(first & (mask - 1))
	}
	for i := 1; i < width; i++ {
		value = (value << 8) | uint64(buf[i])
	}
	return value, width, nil
}

func parseSize(buf []byte) (size int64, width int, unknown bool, err error) {
	if len(buf) == 0 {
		return 0, 0, false, io.EOF
	}
	first := buf[0]
	width = 1
	mask := byte(0x80)
	for width <= 8 && first&mask == 0 {
		width++
		mask >>= 1
	}
	if width > 8 {
		return 0, 0, false, fmt.Errorf("invalid vint")
	}
	if len(buf) < width {
		return 0, 0, false, io.ErrUnexpectedEOF
	}
	value := uint64(first & (mask - 1))
	allOnes := (first & (mask - 1)) == (mask - 1)
	for i := 1; i < width; i++ {
		value = (value << 8) | uint64(buf[i])
		if buf[i] != 0xFF {
			allOnes = false
		}
	}
	if allOnes {
		return -1, width, true, nil
	}
	if value > math.MaxInt64 {
		return 0, 0, false, fmt.Errorf("element size overflow")
	}
	return int64(value), width, false, nil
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
	for width := 1; width <= 8; width++ {
		max := uint64(1)<<(7*width) - 2 // all-ones is reserved for unknown size
		if size <= max {
			return appendVINT(dst, size, width, false)
		}
	}
	return appendVINT(dst, size, 8, false)
}

func appendVINT(dst []byte, value uint64, width int, keepMarker bool) []byte {
	buf := make([]byte, width)
	v := value
	for i := width - 1; i >= 0; i-- {
		buf[i] = byte(v)
		v >>= 8
	}
	if !keepMarker {
		buf[0] |= 1 << (8 - width)
	}
	return append(dst, buf...)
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
