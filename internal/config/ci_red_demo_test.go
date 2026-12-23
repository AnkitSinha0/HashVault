package config

import "testing"

// Deliberately failing, on a throwaway branch only: its pull request must go
// red and stay unmergeable. Never merged.
func TestCIRedDemo(t *testing.T) {
	t.Fatal("deliberate failure: proves CI turns a pull request red")
}
