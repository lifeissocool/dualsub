package online

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

func OpenSubtitlesHash(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	size := st.Size()
	if size < 65536*2 {
		return "", size, fmt.Errorf("文件太小，无法计算哈希")
	}
	var hash uint64 = uint64(size)
	if err := addHashChunk(f, 0, &hash); err != nil {
		return "", size, err
	}
	if err := addHashChunk(f, size-65536, &hash); err != nil {
		return "", size, err
	}
	return fmt.Sprintf("%016x", hash), size, nil
}

func addHashChunk(f *os.File, offset int64, hash *uint64) error {
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 65536)
	if _, err := io.ReadFull(f, buf); err != nil {
		return err
	}
	for i := 0; i < len(buf); i += 8 {
		*hash += binary.LittleEndian.Uint64(buf[i : i+8])
	}
	return nil
}

func ShooterHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	if size < 12288 {
		return "", fmt.Errorf("文件太小，无法计算射手哈希")
	}
	offsets := []int64{4096, size / 3 * 2, size / 3, size - 8192}
	parts := make([]string, 0, 4)
	buf := make([]byte, 4096)
	for _, off := range offsets {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return "", err
		}
		if _, err := io.ReadFull(f, buf); err != nil {
			return "", err
		}
		sum := md5.Sum(buf)
		parts = append(parts, hex.EncodeToString(sum[:]))
	}
	return parts[0] + ";" + parts[1] + ";" + parts[2] + ";" + parts[3], nil
}
