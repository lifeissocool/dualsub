package mkv

import (
	"fmt"
	"os"
	"strings"

	"dualsub/internal/ebml"
	"dualsub/internal/subtitle"
)

type compression struct {
	algo     uint64
	settings []byte
}

type trackInfo struct {
	subtitle.Track
	compressions []compression
}

type FileInfo struct {
	Probe          subtitle.ProbeResult
	timestampScale uint64
	segmentData    int64
	tracks         map[uint64]trackInfo
	subtitleOrder  []int
}

func (info *FileInfo) SubtitleOrder() []int {
	if info == nil {
		return nil
	}
	return append([]int(nil), info.subtitleOrder...)
}

func (info *FileInfo) TrackCodec(number int) string {
	if info == nil {
		return ""
	}
	if tr, ok := info.tracks[uint64(number)]; ok {
		return tr.Codec
	}
	return ""
}

func Probe(path string) (subtitle.ProbeResult, error) {
	info, err := Open(path)
	if err != nil {
		return subtitle.ProbeResult{}, err
	}
	return info.Probe, nil
}

func Open(path string) (*FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, err
	}

	r := ebml.NewReader(f)
	head, err := r.ReadHeader()
	if err != nil {
		return nil, fmt.Errorf("读取 EBML 头失败: %w", err)
	}
	if head.ID != idEBML {
		return nil, fmt.Errorf("不是有效的 Matroska/WebM 文件")
	}
	if err := r.Skip(head.Size); err != nil {
		return nil, err
	}

	seg, err := r.ReadHeader()
	if err != nil {
		return nil, fmt.Errorf("读取 Segment 失败: %w", err)
	}
	if seg.ID != idSegment {
		return nil, fmt.Errorf("缺少 Segment")
	}

	info := &FileInfo{
		timestampScale: 1000000,
		segmentData:    seg.DataStart(),
		tracks:         map[uint64]trackInfo{},
		Probe: subtitle.ProbeResult{
			Path:   path,
			Format: "mkv",
			Size:   st.Size(),
		},
	}

	seekTracks := int64(-1)
	seekInfo := int64(-1)
	fileEnd := st.Size()
	segEnd := seg.DataEnd()
	if seg.Unknown || segEnd < 0 || segEnd > fileEnd {
		segEnd = fileEnd
	}

	for r.Pos() < segEnd {
		h, err := r.ReadHeader()
		if err != nil {
			break
		}
		switch h.ID {
		case idSeekHead:
			t, i, err := parseSeekHead(r, h)
			if err != nil {
				return nil, err
			}
			if t >= 0 {
				seekTracks = info.segmentData + t
			}
			if i >= 0 {
				seekInfo = info.segmentData + i
			}
		case idInfo:
			if err := parseInfo(r, h, info); err != nil {
				return nil, err
			}
		case idTracks:
			if err := parseTracks(r, h, info); err != nil {
				return nil, err
			}
		default:
			if h.Unknown {
				return nil, fmt.Errorf("遇到未知大小的元素 0x%X，无法继续探测", h.ID)
			}
			if err := r.Seek(h.DataEnd()); err != nil {
				return nil, err
			}
		}
		if len(info.tracks) > 0 && info.Probe.Duration > 0 && h.ID == idCluster {
			break
		}
	}

	if len(info.tracks) == 0 && seekTracks >= 0 {
		if err := r.Seek(seekTracks); err != nil {
			return nil, err
		}
		h, err := r.ReadHeader()
		if err != nil {
			return nil, err
		}
		if h.ID == idTracks {
			if err := parseTracks(r, h, info); err != nil {
				return nil, err
			}
		}
	}
	if info.Probe.Duration == 0 && seekInfo >= 0 {
		if err := r.Seek(seekInfo); err != nil {
			return nil, err
		}
		h, err := r.ReadHeader()
		if err != nil {
			return nil, err
		}
		if h.ID == idInfo {
			if err := parseInfo(r, h, info); err != nil {
				return nil, err
			}
		}
	}

	if len(info.tracks) == 0 {
		return nil, fmt.Errorf("未找到字幕轨")
	}

	for _, t := range info.tracks {
		info.Probe.Tracks = append(info.Probe.Tracks, t.Track)
	}
	// Stable order by track number.
	for i := 0; i < len(info.Probe.Tracks); i++ {
		for j := i + 1; j < len(info.Probe.Tracks); j++ {
			if info.Probe.Tracks[j].Number < info.Probe.Tracks[i].Number {
				info.Probe.Tracks[i], info.Probe.Tracks[j] = info.Probe.Tracks[j], info.Probe.Tracks[i]
			}
		}
	}
	return info, nil
}

func parseSeekHead(r *ebml.Reader, h ebml.Header) (tracksPos, infoPos int64, err error) {
	tracksPos, infoPos = -1, -1
	end := h.DataEnd()
	for r.Pos() < end {
		sh, err := r.ReadHeader()
		if err != nil {
			return -1, -1, err
		}
		if sh.ID != idSeek {
			if err := r.Seek(sh.DataEnd()); err != nil {
				return -1, -1, err
			}
			continue
		}
		var seekID uint64
		var seekPos int64 = -1
		seekEnd := sh.DataEnd()
		for r.Pos() < seekEnd {
			eh, err := r.ReadHeader()
			if err != nil {
				return -1, -1, err
			}
			switch eh.ID {
			case idSeekID:
				b, err := r.ReadBytes(eh.Size)
				if err != nil {
					return -1, -1, err
				}
				for _, x := range b {
					seekID = (seekID << 8) | uint64(x)
				}
			case idSeekPosition:
				v, err := r.ReadUint(eh.Size)
				if err != nil {
					return -1, -1, err
				}
				seekPos = int64(v)
			default:
				if err := r.Seek(eh.DataEnd()); err != nil {
					return -1, -1, err
				}
			}
		}
		switch seekID {
		case idTracks:
			tracksPos = seekPos
		case idInfo:
			infoPos = seekPos
		}
	}
	return tracksPos, infoPos, nil
}

func parseInfo(r *ebml.Reader, h ebml.Header, info *FileInfo) error {
	end := h.DataEnd()
	var durationTicks float64
	for r.Pos() < end {
		eh, err := r.ReadHeader()
		if err != nil {
			return err
		}
		switch eh.ID {
		case idTimestampScale:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return err
			}
			if v > 0 {
				info.timestampScale = v
			}
		case idDuration:
			v, err := r.ReadFloat(eh.Size)
			if err != nil {
				return err
			}
			durationTicks = v
		default:
			if err := r.Seek(eh.DataEnd()); err != nil {
				return err
			}
		}
	}
	if durationTicks > 0 {
		info.Probe.Duration = durationTicks * float64(info.timestampScale) / 1e9
	}
	return nil
}

func parseTracks(r *ebml.Reader, h ebml.Header, info *FileInfo) error {
	end := h.DataEnd()
	for r.Pos() < end {
		eh, err := r.ReadHeader()
		if err != nil {
			return err
		}
		if eh.ID != idTrackEntry {
			if err := r.Seek(eh.DataEnd()); err != nil {
				return err
			}
			continue
		}
		tr, err := parseTrackEntry(r, eh)
		if err != nil {
			return err
		}
		if tr.Track.Number == 0 {
			continue
		}
		if tr.Codec != "" && isSubtitleCodec(tr.Codec) {
			if _, exists := info.tracks[uint64(tr.Number)]; !exists {
				info.subtitleOrder = append(info.subtitleOrder, tr.Number)
			}
			info.tracks[uint64(tr.Number)] = tr
		}
	}
	return nil
}

func parseTrackEntry(r *ebml.Reader, h ebml.Header) (trackInfo, error) {
	var tr trackInfo
	tr.Language = "und"
	end := h.DataEnd()
	var trackType uint64
	for r.Pos() < end {
		eh, err := r.ReadHeader()
		if err != nil {
			return tr, err
		}
		switch eh.ID {
		case idTrackNumber:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return tr, err
			}
			tr.Number = int(v)
		case idTrackType:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return tr, err
			}
			trackType = v
		case idFlagDefault:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return tr, err
			}
			tr.Default = v != 0
		case idFlagForced:
			v, err := r.ReadUint(eh.Size)
			if err != nil {
				return tr, err
			}
			tr.Forced = v != 0
		case idLanguage:
			s, err := r.ReadString(eh.Size)
			if err != nil {
				return tr, err
			}
			if s != "" {
				tr.Language = strings.ToLower(s)
			}
		case idLanguageIETF:
			s, err := r.ReadString(eh.Size)
			if err != nil {
				return tr, err
			}
			if s != "" && (tr.Language == "" || tr.Language == "und") {
				tr.Language = strings.ToLower(s)
			}
		case idName:
			s, err := r.ReadString(eh.Size)
			if err != nil {
				return tr, err
			}
			tr.Name = s
		case idCodecID:
			s, err := r.ReadString(eh.Size)
			if err != nil {
				return tr, err
			}
			tr.Codec = s
		case idContentEncodings:
			comps, err := parseEncodings(r, eh)
			if err != nil {
				return tr, err
			}
			tr.compressions = comps
		default:
			if err := r.Seek(eh.DataEnd()); err != nil {
				return tr, err
			}
		}
	}
	if trackType != 0 && trackType != trackTypeSubtitle && !isSubtitleCodec(tr.Codec) {
		tr.Codec = ""
		return tr, nil
	}
	tr.Text = isTextCodec(tr.Codec)
	tr.Bitmap = isBitmapCodec(tr.Codec)
	return tr, nil
}

func parseEncodings(r *ebml.Reader, h ebml.Header) ([]compression, error) {
	var out []compression
	end := h.DataEnd()
	for r.Pos() < end {
		eh, err := r.ReadHeader()
		if err != nil {
			return nil, err
		}
		if eh.ID != idContentEncoding {
			if err := r.Seek(eh.DataEnd()); err != nil {
				return nil, err
			}
			continue
		}
		encEnd := eh.DataEnd()
		for r.Pos() < encEnd {
			ch, err := r.ReadHeader()
			if err != nil {
				return nil, err
			}
			if ch.ID != idContentCompression {
				if err := r.Seek(ch.DataEnd()); err != nil {
					return nil, err
				}
				continue
			}
			var c compression
			compEnd := ch.DataEnd()
			for r.Pos() < compEnd {
				ah, err := r.ReadHeader()
				if err != nil {
					return nil, err
				}
				switch ah.ID {
				case idContentCompAlgo:
					v, err := r.ReadUint(ah.Size)
					if err != nil {
						return nil, err
					}
					c.algo = v
				case idContentCompSettings:
					b, err := r.ReadBytes(ah.Size)
					if err != nil {
						return nil, err
					}
					c.settings = b
				default:
					if err := r.Seek(ah.DataEnd()); err != nil {
						return nil, err
					}
				}
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func isSubtitleCodec(codec string) bool {
	return isTextCodec(codec) || isBitmapCodec(codec)
}

func isTextCodec(codec string) bool {
	switch strings.ToUpper(codec) {
	case "S_TEXT/UTF8", "S_TEXT/ASCII", "S_TEXT/ASS", "S_TEXT/SSA", "S_TEXT/WEBVTT":
		return true
	}
	return false
}

func isBitmapCodec(codec string) bool {
	c := strings.ToUpper(codec)
	return strings.Contains(c, "PGS") || strings.Contains(c, "VOBSUB") || strings.Contains(c, "DVBSUB") || strings.Contains(c, "HDMV")
}
