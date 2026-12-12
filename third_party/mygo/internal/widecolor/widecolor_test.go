package widecolor

import "testing"

type counter struct{ n int }

func (c *counter) EnableWide() { c.n++ }

func reset() { hook, enable = nil, nil }

// The hook turns on once, at the first wide color made after it is
// registered.
func TestRegisterThenMade(t *testing.T) {
	reset()
	defer reset()
	c := &counter{}
	Register(c)
	if c.n != 0 {
		t.Fatalf("on before a wide color: %d", c.n)
	}
	Made()
	Made()
	if c.n != 1 {
		t.Fatalf("turned on %d times, want once", c.n)
	}
}

// A hook registered after the first wide color turns on at once.
func TestMadeThenRegister(t *testing.T) {
	reset()
	defer reset()
	Made()
	c := &counter{}
	Register(c)
	Made()
	if c.n != 1 {
		t.Fatalf("turned on %d times, want once", c.n)
	}
}
