package iscsit

import "testing"

func TestPortalsMatchWildcardListener(t *testing.T) {
	tests := []struct {
		local, configured string
		want              bool
	}{
		{"10.0.0.12:3260", "0.0.0.0:3260", true},
		{"[fd00::12]:3260", "[::]:3260", true},
		{"10.0.0.12:3261", "0.0.0.0:3260", false},
		{"10.0.0.12:3260", "10.0.0.13:3260", false},
	}
	for _, test := range tests {
		if got := portalsMatch(test.local, test.configured); got != test.want {
			t.Errorf("portalsMatch(%q, %q) = %v, want %v", test.local, test.configured, got, test.want)
		}
	}
}
