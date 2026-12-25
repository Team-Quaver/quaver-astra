package main

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestStapleRetrying(t *testing.T) {
	network := errors.New("xcrun stapler staple A.app: exit status 68\nError Domain=NSURLErrorDomain Code=-1005 \"The network connection was lost.\"\nCloudKit's response is inconsistent with expections: (null)")
	last := errors.New(network.Error() + "\nlast attempt's complete output")
	ticket := errors.New("xcrun stapler staple A.app: exit status 65\nCould not find ticket for this application")
	urlError := func(code string) error {
		return errors.New("xcrun stapler staple A.app: exit status 68\nerror is Error Domain=NSURLErrorDomain Code=" + code + " UserInfo={NSURLErrorFailingURLStringKey=https://api.apple-cloudkit.com/}")
	}
	tests := []struct {
		name   string
		errors []error
		waits  []time.Duration
	}{
		{"first success", []error{nil}, nil},
		{"network then success", []error{network, nil}, []time.Duration{2 * time.Second}},
		{"timeout", []error{urlError("-1001"), nil}, []time.Duration{2 * time.Second}},
		{"host not found", []error{urlError("-1003"), nil}, []time.Duration{2 * time.Second}},
		{"nested DNS error", []error{errors.New("Error Domain=CKErrorDomain Code=4 UserInfo={NSUnderlyingError={Error Domain=NSURLErrorDomain Code=-1003}}"), nil}, []time.Duration{2 * time.Second}},
		{"cannot connect", []error{urlError("-1004"), nil}, []time.Duration{2 * time.Second}},
		{"DNS lookup failed", []error{urlError("-1006"), nil}, []time.Duration{2 * time.Second}},
		{"offline", []error{urlError("-1009"), nil}, []time.Duration{2 * time.Second}},
		{"five network failures", []error{network, network, network, network, last}, []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}},
		{"network then ticket failure", []error{network, ticket}, []time.Duration{2 * time.Second}},
		{"ticket failure", []error{ticket}, nil},
	}
	for _, output := range []string{
		"exit status 68",
		"CloudKit's response is inconsistent with expections: (null)",
		"Error Domain=NSURLErrorDomain Code=-10050",
		"Error Domain=NSURLErrorDomain Code=-1005.0",
		"Error Domain=NSURLErrorDomain Code=-1005e1",
		"Error Domain=NSURLErrorDomain Code=-1005_0",
		"Error Domain=NSURLErrorDomain Code=-1005+0",
		"Error Domain=NSURLErrorDomain Code=-1005-0",
		"Error Domain=OtherDomain Code=-1005",
		"Error Domain=NSURLErrorDomain Code=-10030",
		"Error Domain=NSURLErrorDomain Code=-1002",
		"Error Domain=NSURLErrorDomain Code=-1007",
		"Error Domain=NSURLErrorDomain Code=-1008",
		"Error Domain=NSURLErrorDomain Code=-1200",
		"Error Domain=NSURLErrorDomain Code=-1202",
		"Error Domain=NSURLErrorDomain Code=-1000\nError Domain=OtherDomain Code=-1005",
		"Error Domain=NSURLErrorDomain\nCode=-1005",
		"Error Domain=NSURLErrorDomain Code=-1000; Code=-1005",
		"signature validation failed",
		"exec: xcrun: executable file not found in $PATH",
	} {
		tests = append(tests, struct {
			name   string
			errors []error
			waits  []time.Duration
		}{output, []error{errors.New(output)}, nil})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, path := range []string{"A.app", "A.dmg"} {
				t.Run(path, func(t *testing.T) {
					calls := 0
					var waits []time.Duration
					got := stapleRetryingWith(path, func(name string, args ...string) error {
						if name != "xcrun" || !slices.Equal(args, []string{"stapler", "staple", path}) {
							t.Fatalf("unexpected command: %s %q", name, args)
						}
						if calls >= len(tt.errors) {
							t.Fatal("unexpected extra attempt")
						}
						err := tt.errors[calls]
						calls++
						return err
					}, func(wait time.Duration) { waits = append(waits, wait) })
					want := tt.errors[len(tt.errors)-1]
					if got != want {
						t.Errorf("error = %v, want original last error %v", got, want)
					}
					if calls != len(tt.errors) || !slices.Equal(waits, tt.waits) {
						t.Errorf("calls = %d, waits = %v; want %d, %v", calls, waits, len(tt.errors), tt.waits)
					}
				})
			}
		})
	}
}

func TestStapleNetworkErrorRecord(t *testing.T) {
	for _, suffix := range []string{"", " \"The network connection was lost.\"", "\r\n", ",", "}"} {
		if !stapleNetworkError.MatchString("Error Domain=NSURLErrorDomain Code=-1005" + suffix) {
			t.Errorf("valid code boundary rejected: %q", suffix)
		}
	}
}
