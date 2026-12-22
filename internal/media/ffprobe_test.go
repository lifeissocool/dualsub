package media

import "testing"

func TestParseFFprobeJSONKeepsZeroIndexAndDisposition(t *testing.T) {
	raw := []byte(`{
	  "streams": [
	    {"index":0,"codec_type":"video","codec_name":"h264"},
	    {"index":1,"codec_type":"subtitle","codec_name":"subrip","disposition":{"default":1,"forced":0},"tags":{"LANGUAGE":"CHI","TITLE":"Simplified Chinese"}},
	    {"index":2,"codec_type":"subtitle","codec_name":"hdmv_pgs_subtitle","tags":{"language":"eng"}}
	  ],
	  "format": {"duration":"12.5","format_name":"matroska,webm"}
	}`)
	res, err := parseFFprobeJSON("a.mkv", 99, raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Duration != 12.5 || len(res.Tracks) != 2 {
		t.Fatalf("%+v", res)
	}
	if res.Tracks[0].Number != 1 || res.Tracks[0].Language != "chi" || !res.Tracks[0].Default || !res.Tracks[0].Text {
		t.Fatalf("%+v", res.Tracks[0])
	}
	if !res.Tracks[1].Bitmap || res.Tracks[1].Text {
		t.Fatalf("%+v", res.Tracks[1])
	}
}
