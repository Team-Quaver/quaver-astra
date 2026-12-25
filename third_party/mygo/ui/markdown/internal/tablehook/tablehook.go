// Package tablehook lets ui/markdown ask its parser what a streamed table
// kept, which is no part of the parser's public API.
package tablehook

// RetainedRows returns how many rows of table i of a *parser.Document its
// last tail parse kept unchanged: their blocks, source and inlines. The
// parser sets it.
var RetainedRows func(doc any, i int) int
