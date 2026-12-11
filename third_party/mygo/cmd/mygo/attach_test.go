package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAttachRetrying(t *testing.T) {
	unmountable := errors.New("hdiutil attach -readwrite ... rw.dmg: exit status 1\nhdiutil: attach failed - no mountable file systems")
	busy := errors.New("hdiutil attach -readwrite ... rw.dmg: exit status 1\nhdiutil: attach failed - Resource busy")
	corrupt := errors.New("hdiutil attach -readwrite ... rw.dmg: exit status 1\nhdiutil: attach failed - image not recognized")
	s := time.Second
	tests := []struct {
		name   string
		errors []error
		waits  []time.Duration
		first  bool // the error says how the first attempt failed
	}{
		{"first success", []error{nil}, nil, false},
		{"unmountable then success", []error{unmountable, nil}, []time.Duration{2 * s}, false},
		{"busy then success", []error{busy, nil}, []time.Duration{2 * s}, false},
		{"five failures to attach", []error{unmountable, unmountable, unmountable, unmountable, busy}, []time.Duration{2 * s, 4 * s, 8 * s, 16 * s}, true},
		{"unmountable then another failure", []error{unmountable, corrupt}, []time.Duration{2 * s}, true},
		{"another failure", []error{corrupt}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var waits []time.Duration
			calls := 0
			attach := func(args ...string) (string, error) {
				if !slices.Equal(args, []string{"-readwrite", "rw.dmg"}) {
					t.Fatalf("attach %q", args)
				}
				err := tt.errors[calls]
				calls++
				if err != nil {
					return "", err
				}
				return "/dev/disk4", nil
			}
			disk, err := attachRetryingWith(attach, func(d time.Duration) { waits = append(waits, d) }, "-readwrite", "rw.dmg")
			last := tt.errors[len(tt.errors)-1]
			switch {
			case calls != len(tt.errors):
				t.Errorf("%d attempts, want %d", calls, len(tt.errors))
			case last == nil && (err != nil || disk != "/dev/disk4"):
				t.Errorf("= %q, %v; want the disk", disk, err)
			case last != nil && !errors.Is(err, last):
				t.Errorf("error %v, want the last attempt's", err)
			case last != nil && strings.Contains(err.Error(), "first attempt:") != tt.first:
				t.Errorf("error %v: says the first attempt %v, want %v", err, !tt.first, tt.first)
			}
			if !slices.Equal(waits, tt.waits) {
				t.Errorf("waits %v, want %v", waits, tt.waits)
			}
		})
	}
}
