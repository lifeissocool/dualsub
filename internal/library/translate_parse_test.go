package library

import "testing"

func TestParseTranslateMap(t *testing.T) {
	cases := []struct {
		name  string
		reply string
		want  map[string]string
	}{
		{
			name:  "plain object",
			reply: `{"1":"该死的。","2":"早餐时间！"}`,
			want:  map[string]string{"1": "该死的。", "2": "早餐时间！"},
		},
		{
			name:  "markdown and trailing text",
			reply: "```json\n{\"1\":\"你好\",\"2\":\"再见\"}\n```\n以上是翻译。}",
			want:  map[string]string{"1": "你好", "2": "再见"},
		},
		{
			name:  "array value and empty array",
			reply: `{"1":["第一行","第二行"],"2":[],"3":"好"}`,
			want:  map[string]string{"1": "第一行\n第二行", "2": "", "3": "好"},
		},
		{
			name:  "raw newline and trailing comma",
			reply: "{\"1\":\"上句\n下句\",\"2\":\"好\",}",
			want:  map[string]string{"1": "上句\n下句", "2": "好"},
		},
		{
			name:  "bare quote inside value",
			reply: `{"1":"他说"你好"","2":"再见"}`,
			want:  map[string]string{"1": `他说"你好"`, "2": "再见"},
		},
		{
			name:  "truncated object keeps complete pairs",
			reply: `{"1":"完整一句","2":"这句被截`,
			want:  map[string]string{"1": "完整一句"},
		},
		{
			name:  "chinese quotes used as json delimiters",
			reply: `{"1":"第一句","5":"我和伙伴们一起困守在此。“，“6”：而如果我要坦率地说，我简直乐不可支。","7":"因为仔细想想，"}`,
			want:  map[string]string{"1": "第一句", "5": "我和伙伴们一起困守在此。", "6": "而如果我要坦率地说，我简直乐不可支。", "7": "因为仔细想想，"},
		},
		{
			name:  "valid json keeps chinese quotes inside a value",
			reply: `{"1":"他说“你好”"}`,
			want:  map[string]string{"1": "他说“你好”"},
		},
	}
	for _, c := range cases {
		got, err := parseTranslateMap(c.reply)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
			continue
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %s = %q want %q", c.name, k, got[k], v)
			}
		}
	}
}

func TestParseTranslateMapRejectsEmpty(t *testing.T) {
	if _, err := parseTranslateMap("抱歉，我无法翻译"); err == nil {
		t.Fatal("expected error")
	}
}
