package editor

import (
	"strings"
	"testing"
)

func BenchmarkSnapshotPositions(b *testing.B) {
	for _, tc := range []struct{ name, line string }{
		{"Code", "func main() { println(123) }\n"},
		{"Mixed", "hello 世界 中文测试 🌍\n"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := NewBuffer(strings.Repeat(tc.line, 10000)).Snapshot()
			b.ReportAllocs()
			for b.Loop() {
				for i := range 10000 {
					_ = s.Pos(i*len(tc.line) + 3)
				}
			}
		})
	}
}
