package mkv

import "dualsub/internal/ebml"

// SampleMKV builds a tiny subtitle-only Matroska file for tests and local demos.
func SampleMKV() []byte {
	info := concatBytes(
		elemBytes(idTimestampScale, ebml.AppendUint(nil, 1000000, 3)),
		elemBytes(idDuration, []byte{0x40, 0xb3, 0x88, 0x00, 0x00, 0x00, 0x00, 0x00}),
	)
	tracks := concatBytes(
		sampleTrack(1, "chi", "Simplified Chinese & English", "S_TEXT/ASS"),
		sampleTrack(2, "chi", "Simplified Chinese", "S_TEXT/UTF8"),
		sampleTrack(3, "eng", "English", "S_TEXT/UTF8"),
	)
	cluster := concatBytes(
		elemBytes(idClusterTimecode, []byte{0x00}),
		sampleBlockGroup(2, 1000, 2000, []byte("你好")),
		sampleBlockGroup(3, 1000, 2000, []byte("Hello")),
		sampleBlockGroup(1, 1000, 2000, []byte("1,0,Default,,0,0,0,,你好\\NHello")),
	)
	segmentBody := concatBytes(
		elemBytes(idInfo, info),
		elemBytes(idTracks, tracks),
		elemBytes(idCluster, cluster),
	)
	return concatBytes(
		elemBytes(idEBML, []byte{}),
		elemBytes(idSegment, segmentBody),
	)
}

// SampleBilingualMKV builds a file that only contains a matching bilingual track.
func SampleBilingualMKV() []byte {
	info := concatBytes(
		elemBytes(idTimestampScale, ebml.AppendUint(nil, 1000000, 3)),
		elemBytes(idDuration, []byte{0x40, 0xb3, 0x88, 0x00, 0x00, 0x00, 0x00, 0x00}),
	)
	tracks := concatBytes(
		sampleTrack(1, "chi", "Simplified Chinese & English", "S_TEXT/ASS"),
	)
	cluster := concatBytes(
		elemBytes(idClusterTimecode, []byte{0x00}),
		sampleBlockGroup(1, 1000, 2000, []byte("1,0,Default,,0,0,0,,你好\\NHello")),
	)
	segmentBody := concatBytes(
		elemBytes(idInfo, info),
		elemBytes(idTracks, tracks),
		elemBytes(idCluster, cluster),
	)
	return concatBytes(
		elemBytes(idEBML, []byte{}),
		elemBytes(idSegment, segmentBody),
	)
}

func sampleTrack(num int, lang, name, codec string) []byte {
	body := concatBytes(
		elemBytes(idTrackNumber, []byte{byte(num)}),
		elemBytes(idTrackType, []byte{trackTypeSubtitle}),
		elemBytes(idLanguage, []byte(lang)),
		elemBytes(idName, []byte(name)),
		elemBytes(idCodecID, []byte(codec)),
	)
	return elemBytes(idTrackEntry, body)
}

func sampleBlockGroup(track byte, start, duration int, payload []byte) []byte {
	block := []byte{0x80 | track, byte(start >> 8), byte(start), 0x00}
	block = append(block, payload...)
	body := concatBytes(
		elemBytes(idBlock, block),
		elemBytes(idBlockDuration, ebml.AppendUint(nil, uint64(duration), 2)),
	)
	return elemBytes(idBlockGroup, body)
}

func elemBytes(id uint32, data []byte) []byte {
	out := ebml.AppendID(nil, id)
	out = ebml.AppendVINTSize(out, uint64(len(data)))
	return append(out, data...)
}

func concatBytes(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
