package online

import "testing"

func TestSubdlSearchQueryAndNullFPS(t *testing.T) {
	q := subdlSearchQuery("key", ParsedName{
		Query:    "Inception 2010",
		FileName: "Inception.2010.mkv",
		Year:     2010,
	}, "chs,eng")
	if q.Get("api_key") != "key" || q.Get("film_name") != "Inception 2010" || q.Get("file_name") != "Inception.2010.mkv" {
		t.Fatalf("%v", q)
	}
	if q.Get("type") != "movie" || q.Get("year") != "2010" || q.Get("languages") != "ZH,EN" {
		t.Fatalf("%v", q)
	}
	if q.Get("subs_per_page") != "30" {
		t.Fatalf("subs_per_page=%q", q.Get("subs_per_page"))
	}

	tv := subdlSearchQuery("key", ParsedName{Query: "Show S01E02", TV: true, Season: 1, Episode: 2}, "cht,eng")
	if tv.Get("type") != "tv" || tv.Get("season_number") != "1" || tv.Get("episode_number") != "2" || tv.Get("languages") != "ZH_BG,EN" {
		t.Fatalf("%v", tv)
	}

	raw := []byte(`{"status":true,"subtitles":[{"name":"Inception","release_name":"Inception.2010","url":"/subtitle/1-2.zip","fps":null,"season":null,"episode":0,"language":"EN","hi":false}]}`)
	var resp subdlResp
	if err := jsonUnmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Status || len(resp.Subtitles) != 1 || float64(resp.Subtitles[0].FPS) != 0 {
		t.Fatalf("%+v", resp)
	}
	if subdlDownloadURL(resp.Subtitles[0].URL) != "https://dl.subdl.com/subtitle/1-2.zip" {
		t.Fatalf("download url %s", subdlDownloadURL(resp.Subtitles[0].URL))
	}

	numeric := []byte(`{"status":true,"subtitles":[{"fps":23.976,"season":"1","episode":"2"}]}`)
	if err := jsonUnmarshal(numeric, &resp); err != nil {
		t.Fatal(err)
	}
	if float64(resp.Subtitles[0].FPS) != 23.976 || int(resp.Subtitles[0].Season) != 1 || int(resp.Subtitles[0].Episode) != 2 {
		t.Fatalf("%+v", resp.Subtitles[0])
	}
}
