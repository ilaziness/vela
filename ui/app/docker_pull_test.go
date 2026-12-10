package app

import (
	"errors"
	"strings"
	"testing"
)

func TestPullRemoteErrPrefersDaemonLine(t *testing.T) {
	out := "Trying to pull localhost/nope:latest...\r" +
		"Getting image source signatures\n" +
		"Error: short-name resolution enforced but cannot resolve name: nope\n"
	got := pullRemoteErr(out, errors.New("exit status 125"))
	if !strings.Contains(got, "cannot resolve") {
		t.Fatalf("got %q", got)
	}
}
