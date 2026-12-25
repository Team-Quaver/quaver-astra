package richtext

// blockAttachment returns the attachment of the paragraph, when it is one
// alone in it, with an element to build. A row of a table is not a block:
// its cells are laid out as the table's, and an attachment alone in one is
// shown in its cell, as an image or a drawing is.
func blockAttachment(para *richPara) *Attachment {
	if para.n != 1 || para.runs == nil || para.style.Row != NoRow {
		return nil
	}
	r := runFirst(para.runs)
	if r.n != 1 || r.a.Attachment == nil || r.a.Attachment.Element == nil {
		return nil
	}
	return r.a.Attachment
}

// countBlocks returns how many of the paragraphs are blocks: an attachment
// alone in a paragraph, with an element to build.
func countBlocks(paras []richPara) int {
	n := 0
	for i := range paras {
		if blockAttachment(&paras[i]) != nil {
			n++
		}
	}
	return n
}

// countBlocksIn returns how many of the paragraphs of the sequence from
// index from to index to are blocks.
func countBlocksIn(s *seq[richPara], from, to int) int {
	n := 0
	seqEach(s, from, func(i int, p *richPara) bool {
		if blockAttachment(p) != nil {
			n++
		}
		return i < to
	})
	return n
}
