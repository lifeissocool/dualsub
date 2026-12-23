package online

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestOSSearchQueryFollowsOfficialParams(t *testing.T) {
	q := osSearchQuery(ParsedName{
		Query:    "Stranger Things S05E01",
		FileName: "Stranger.Things.S05E01.mkv",
		Season:   5,
		Episode:  1,
		TV:       true,
	}, "0123456789abcdef", "chs,eng")
	if q.Get("query") != "stranger.things.s05e01.mkv" {
		t.Fatalf("query=%q", q.Get("query"))
	}
	if q.Get("languages") != "en,zh-cn" {
		t.Fatalf("languages=%q", q.Get("languages"))
	}
	if q.Get("type") != "episode" || q.Get("season_number") != "5" || q.Get("episode_number") != "1" {
		t.Fatalf("%v", q)
	}
	if q.Get("moviehash") != "0123456789abcdef" {
		t.Fatalf("moviehash=%q", q.Get("moviehash"))
	}
	encoded := q.Encode()
	if encoded != "episode_number=1&languages=en%2Czh-cn&moviehash=0123456789abcdef&query=stranger.things.s05e01.mkv&season_number=5&type=episode" {
		t.Fatalf("params should be sorted lowercase: %s", encoded)
	}

	movie := osSearchQuery(ParsedName{Query: "Inception 2010", Year: 2010}, "bad", "eng")
	if movie.Get("type") != "movie" || movie.Get("query") != "inception 2010" || movie.Get("year") != "2010" {
		t.Fatalf("%v", movie)
	}
	if movie.Get("moviehash") != "" {
		t.Fatalf("invalid hash should be omitted: %v", movie)
	}
	if movie.Get("languages") != "en" {
		t.Fatalf("languages=%q", movie.Get("languages"))
	}
}

func TestOSAPIHostAndJWTExpiry(t *testing.T) {
	if osAPIHost("vip-api.opensubtitles.com") != "vip-api.opensubtitles.com" {
		t.Fatal("vip host")
	}
	if osAPIHost("https://api.opensubtitles.com/api/v1") != "api.opensubtitles.com" {
		t.Fatal("default host")
	}
	if osAPIHost("evil.example") != "api.opensubtitles.com" {
		t.Fatal("unknown host should fall back")
	}

	exp := time.Now().Add(24 * time.Hour).Unix()
	payload, _ := json.Marshal(map[string]any{"exp": exp})
	token := "aaa." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
	got := jwtExpiry(token)
	if got.Unix() != exp {
		t.Fatalf("exp=%v want %d", got, exp)
	}
}
