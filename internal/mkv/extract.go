package mkv

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"time"

	"dualsub/internal/ebml"
	"dualsub/internal/subtitle"
)

type CueMap map[int][]subtitle.Cue

type ProgressFunc func(read, total int64)

func Extract(ctx context.Context, path string, trackNumbers []int, onProgress ProgressFunc) (CueMap, *FileInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := Open(path)
	if err != nil {
		return nil, nil, err
	}
	want := map[uint64]trackInfo{}
	for _, n := range trackNumbers {
		tr, ok := info.tracks[uint64(n)]
		if !ok {
			return nil, nil, fmt.Errorf("找不到字幕轨 %d", n)
		}
		if !tr.Text {
			return nil, nil, fmt.Errorf("轨道 %d (%s) 不是文本字幕，无法生成 SRT", n, tr.Codec)
		}
		want[uint64(n)] = tr
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	adviseRandom(f)

	r := ebml.NewReader(f)
	if err := skipToSegment(r); err != nil {
		return nil, nil, err
	}

	out := CueMap{}
	for _, n := range trackNumbers {
		out[n] = nil
	}

	st, _ := f.Stat()
	total := st.Size()
	fileEnd := total
	progress := newProgress(onProgress)

	for r.Pos() < fileEnd {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		h, err := r.ReadHeader()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, nil, err
		}
		progress.report(r.Pos(), total)
		if h.ID != idCluster {
			if h.Unknown {
				break
			}
			if err := r.Seek(h.DataEnd()); err != nil {
				return nil, nil, err
			}
			continue
		}
		if err := readCluster(ctx, r, h, info, want, out, fileEnd, progress, total); err != nil {
			return nil, nil, err
		}
	}

	for n, cues := range out {
		fillMissingEnds(cues)
		out[n] = cues
	}
	progress.report(total, total)
	return out, info, nil
}

func skipToSegment(r *ebml.Reader) error {
	if err := r.Seek(0); err != nil {
		return err
	}
	h, err := r.ReadHeader()
	if err != nil {
		return err
	}
	if err := r.Skip(h.Size); err != nil {
		return err
	}
	seg, err := r.ReadHeader()
	if err != nil {
		return err
	}
	if seg.ID != idSegment {
		return fmt.Errorf("缺少 Segment")
	}
	return nil
}

func readCluster(ctx context.Context, r *ebml.Reader, h ebml.Header, info *FileInfo, want map[uint64]trackInfo, out CueMap, fileEnd int64, progress *throttledProgress, total int64) error {
	clusterEnd := h.DataEnd()
	if h.Unknown || clusterEnd < 0 {
		clusterEnd = fileEnd
	}
	var clusterTC uint64

	for r.Pos() < clusterEnd {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !h.Unknown && r.Pos() >= clusterEnd {
			break
		}
		eh, err := r.ReadHeader()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if h.Unknown && isTopLevel(eh.ID) {
			return r.Seek(eh.Offset)
		}
		switch eh.ID {
		case idClusterTimecode:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return err
			}
			clusterTC = v
		case idSimpleBlock:
			if err := handleBlock(r, eh, clusterTC, 0, info, want, out); err != nil {
				return err
			}
		case idBlockGroup:
			if err := handleBlockGroup(r, eh, clusterTC, info, want, out); err != nil {
				return err
			}
		default:
			if eh.Unknown {
				return fmt.Errorf("cluster 内未知大小元素")
			}
			if err := r.Seek(eh.DataEnd()); err != nil {
				return err
			}
		}
		progress.report(r.Pos(), total)
	}
	return nil
}

func handleBlockGroup(r *ebml.Reader, h ebml.Header, clusterTC uint64, info *FileInfo, want map[uint64]trackInfo, out CueMap) error {
	end := h.DataEnd()
	var duration uint64
	var blockHeader ebml.Header
	var haveBlock bool
	for r.Pos() < end {
		eh, err := r.ReadHeader()
		if err != nil {
			return err
		}
		switch eh.ID {
		case idBlock:
			blockHeader = eh
			haveBlock = true
			track, _, _, _, err := peekTrack(r, eh)
			if err != nil {
				return err
			}
			if _, ok := want[track]; !ok {
				return r.Seek(end)
			}
			if err := r.Seek(eh.DataEnd()); err != nil {
				return err
			}
		case idBlockDuration:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return err
			}
			duration = v
		default:
			if eh.Unknown {
				return fmt.Errorf("BlockGroup 内未知大小元素")
			}
			if err := r.Seek(eh.DataEnd()); err != nil {
				return err
			}
		}
	}
	if !haveBlock {
		return nil
	}
	if err := r.Seek(blockHeader.Offset); err != nil {
		return err
	}
	eh, err := r.ReadHeader()
	if err != nil {
		return err
	}
	return handleBlock(r, eh, clusterTC, duration, info, want, out)
}

func peekTrack(r *ebml.Reader, h ebml.Header) (track uint64, headerLen int, rel int16, flags byte, err error) {
	if err := r.Seek(h.DataStart()); err != nil {
		return 0, 0, 0, 0, err
	}
	remain := h.DataEnd() - h.DataStart()
	if remain < 4 {
		return 0, 0, 0, 0, fmt.Errorf("字幕块过短")
	}
	n := remain
	if n > 12 {
		n = 12
	}
	buf, err := r.ReadBytes(n)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	first := buf[0]
	width := vintWidth(first)
	if width <= 0 || width+3 > len(buf) {
		return 0, 0, 0, 0, fmt.Errorf("无效的 track vint")
	}
	track = uint64(first & (0xFF >> width))
	for i := 1; i < width; i++ {
		track = (track << 8) | uint64(buf[i])
	}
	rel = int16(binary.BigEndian.Uint16(buf[width : width+2]))
	flags = buf[width+2]
	headerLen = width + 3
	if err := r.Seek(h.DataStart() + int64(headerLen)); err != nil {
		return 0, 0, 0, 0, err
	}
	return track, headerLen, rel, flags, nil
}

func handleBlock(r *ebml.Reader, h ebml.Header, clusterTC uint64, duration uint64, info *FileInfo, want map[uint64]trackInfo, out CueMap) error {
	track, _, rel, flags, err := peekTrack(r, h)
	if err != nil {
		return err
	}
	tr, ok := want[track]
	if !ok {
		return r.Seek(h.DataEnd())
	}
	lacing := (flags >> 1) & 0x03
	if lacing != 0 {
		return fmt.Errorf("暂不支持 laced 字幕块")
	}
	remain := h.DataEnd() - r.Pos()
	payload, err := r.ReadBytes(remain)
	if err != nil {
		return err
	}
	payload, err = decompress(payload, tr.compressions)
	if err != nil {
		return fmt.Errorf("解压字幕轨 %d 失败: %w", track, err)
	}
	startTicks := int64(clusterTC) + int64(rel)
	startMs := ticksToMs(startTicks, info.timestampScale)
	endMs := startMs
	if duration > 0 {
		endMs = startMs + ticksToMs(int64(duration), info.timestampScale)
	}
	text := string(bytes.TrimSpace(payload))
	out[int(track)] = append(out[int(track)], subtitle.Cue{
		StartMs: startMs,
		EndMs:   endMs,
		Text:    text,
	})
	return nil
}

func decompress(payload []byte, comps []compression) ([]byte, error) {
	for i := len(comps) - 1; i >= 0; i-- {
		c := comps[i]
		switch c.algo {
		case 0: // zlib
			zr, err := zlib.NewReader(bytes.NewReader(payload))
			if err != nil {
				return nil, err
			}
			decoded, err := io.ReadAll(zr)
			zr.Close()
			if err != nil {
				return nil, err
			}
			payload = decoded
		case 3: // header stripping
			payload = append(append([]byte{}, c.settings...), payload...)
		default:
			return nil, fmt.Errorf("不支持的压缩算法 %d", c.algo)
		}
	}
	return payload, nil
}

func ticksToMs(ticks int64, scale uint64) int64 {
	if scale == 0 {
		scale = 1000000
	}
	return ticks * int64(scale) / 1e6
}

func fillMissingEnds(cues []subtitle.Cue) {
	for i := range cues {
		if cues[i].EndMs > cues[i].StartMs {
			continue
		}
		if i+1 < len(cues) && cues[i+1].StartMs > cues[i].StartMs {
			cues[i].EndMs = cues[i+1].StartMs
			continue
		}
		cues[i].EndMs = cues[i].StartMs + 2000
	}
}

func vintWidth(first byte) int {
	width := 1
	mask := byte(0x80)
	for width <= 8 && first&mask == 0 {
		width++
		mask >>= 1
	}
	if width > 8 {
		return -1
	}
	return width
}

func isTopLevel(id uint32) bool {
	switch id {
	case idCluster, idCues, idTags, idChapters, idAttachments, idTracks, idInfo, idSeekHead:
		return true
	}
	return false
}

type throttledProgress struct {
	fn   ProgressFunc
	last time.Time
}

func newProgress(fn ProgressFunc) *throttledProgress {
	return &throttledProgress{fn: fn}
}

func (p *throttledProgress) report(read, total int64) {
	if p == nil || p.fn == nil {
		return
	}
	now := time.Now()
	if !p.last.IsZero() && now.Sub(p.last) < 200*time.Millisecond && read < total {
		return
	}
	p.last = now
	p.fn(read, total)
}
