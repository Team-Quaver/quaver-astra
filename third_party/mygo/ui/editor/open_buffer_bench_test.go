package editor

import (
	"strings"
	"testing"
)

func BenchmarkOpenTextBuffer(b *testing.B) {
	for _, tc := range []struct {
		name, line string
		size       int
	}{
		{"Small", "hello world\n", 512},
		{"Code", "func main() { println(123) }\n", 4 << 20},
		{"Mixed", "hello 世界 中文测试 🌍\n", 4 << 20},
		{"Windows", "func main() { println(123) }\r\n", 4 << 20},
	} {
		b.Run(tc.name, func(b *testing.B) {
			text := strings.Repeat(tc.line, tc.size/len(tc.line))
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				NewBuffer(text)
			}
		})
	}
}
