package ui

// Orientation says which way an element runs: Horizontal across,
// Vertical up and down, as ARIA's aria-orientation, and which arrows move
// the focus in a FocusGroup (Horizontal|Vertical for all four).
type Orientation uint8

const (
	Horizontal Orientation = 1 << iota
	Vertical
)
