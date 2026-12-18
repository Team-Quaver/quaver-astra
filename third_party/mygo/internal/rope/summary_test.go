package rope

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestSummaryTextCounts(t *testing.T) {
	for _, s := range []string{"", "a\r\n", "中文🌍\n𐀀\uffff", "\x80a\xf0\x9f", strings.Repeat("a", 4095) + "é🌍\n"} {
		for i := 0; i <= len(s); i++ {
			p := s[:i]
			want := Summary{len(p), utf8.RuneCountInString(p), len(utf16.Encode([]rune(p))), strings.Count(p, "\n")}
			if got := Summarize(p); got != want || CountRunes(p) != want.Runes {
				t.Fatalf("prefix %d: got %+v, want %+v", i, got, want)
			}
		}
	}
}

func BenchmarkSummarize(b *testing.B) {
	for _, tc := range []struct{ name, line string }{{"Code", "func main() { println(123) }\n"}, {"Chinese", "这是一个文档示例。\n"}, {"Mixed", "hello 世界 中文测试 🌍\n"}} {
		b.Run(tc.name, func(b *testing.B) {
			s := strings.Repeat(tc.line, ChunkBytes/len(tc.line))
			b.SetBytes(int64(len(s)))
			b.ReportAllocs()
			for b.Loop() {
				Summarize(s)
			}
		})
	}
}
