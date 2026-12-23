package online

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDecodeGBKAndUTF8(t *testing.T) {
	if got := DecodeText([]byte("你好")); got != "你好" {
		t.Fatalf("utf8=%q", got)
	}
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("你好世界"))
	if err != nil {
		t.Fatal(err)
	}
	if got := DecodeText(gbk); got != "你好世界" {
		t.Fatalf("gbk=%q", got)
	}
}
