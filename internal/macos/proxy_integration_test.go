//go:build integration

package macos

import "testing"

// Bind the SDK entry points without executing the user's PAC or sending traffic.
func TestCFNetworkSymbols(t *testing.T) {
	if err := bindProxy(); err != nil {
		t.Fatal(err)
	}
}
