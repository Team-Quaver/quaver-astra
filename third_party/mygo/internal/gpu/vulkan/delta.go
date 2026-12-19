//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

// patch returns the words of the module that delta, made by gen.go's
// diff, makes of base: records of three counts, words of base kept, words
// of base dropped and words inserted, followed by the words inserted; the
// words of base after the last record are kept. The dual-source fragment
// shader differs from the other in a few hundred of its 20,000 words, so
// it is kept as a delta of it, 80 KB smaller.
func patch(base, delta []uint32) []uint32 {
	out := make([]uint32, 0, len(base)+len(delta))
	i := 0
	for len(delta) >= 3 {
		keep, drop, ins := int(delta[0]), int(delta[1]), int(delta[2])
		out = append(out, base[i:i+keep]...)
		i += keep + drop
		out = append(out, delta[3:3+ins]...)
		delta = delta[3+ins:]
	}
	return append(out, base[i:]...)
}
