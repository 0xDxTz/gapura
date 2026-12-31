package main

import (
	"slices"
	"testing"
)

func TestPortsOf(t *testing.T) {
	if got := portsOf("[::]:8420", ":2022"); !slices.Equal(got, []int{8420, 2022}) {
		t.Error(got)
	}
	if got := portsOf("/run/gapura.sock", ""); got != nil {
		t.Error(got)
	}
}
