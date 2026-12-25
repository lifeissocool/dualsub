package online

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"testing"
)

func TestAssrtMixedSearchPayload(t *testing.T) {
	raw := []byte(`{
		"status": 0,
		"sub": {
			"subs": [
				{
					"fileid": "668751",
					"m_title": "Stranger Things 合集",
					"videoname": "Stranger.Things.S01-S05.mkv",
					"down_count": "821",
					"revision": "0",
					"subtype": "3",
					"m_subtype": "SSA",
					"m_lang": "英&nbsp;简&nbsp;双语"
				},
				{
					"id": 713031,
					"native_name": "怪奇物语 第五季",
					"videoname": "Stranger.Things.S05.mkv",
					"subtype": "SSA",
					"vote_score": 0,
					"lang": {"desc": "英 简 双语", "langlist": {"langdou": true}}
				}
			]
		}
	}`)
	var resp assrtSearchResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Sub.Subs) != 2 {
		t.Fatalf("subs=%d", len(resp.Sub.Subs))
	}
	first := resp.Sub.Subs[0]
	if first.id() != "668751" || first.format() != "SSA" || int(first.DownCount) != 821 || !first.bilingual() {
		t.Fatalf("first=%+v id=%s format=%s lang=%s", first, first.id(), first.format(), first.language())
	}
	second := resp.Sub.Subs[1]
	if second.id() != "713031" || second.title() != "怪奇物语 第五季" || !second.bilingual() {
		t.Fatalf("second=%+v", second)
	}
}

func TestAssrtCertMismatch(t *testing.T) {
	err := x509.HostnameError{Host: "api.makedie.me"}
	if !assrtCertMismatch(err) {
		t.Fatal("hostname error should be treated as a certificate mismatch")
	}
	if assrtCertMismatch(errors.New("connection reset")) {
		t.Fatal("plain network errors are not certificate mismatches")
	}
	if err := verifyAssrtMirrorCert(tls.ConnectionState{}); err == nil {
		t.Fatal("empty certificate chain must be rejected")
	}
}
