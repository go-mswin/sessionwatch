package sessionwatch

import (
	"bytes"
	"testing"
)

func TestLogTo(t *testing.T) {
	old := Logf
	defer func() { Logf = old }()
	var b bytes.Buffer
	LogTo(&b)
	Logf("hello %d", 7)
	if got := b.String(); got != "hello 7\n" {
		t.Errorf("log = %q", got)
	}
}

func TestEventValues(t *testing.T) {
	for e, s := range map[Event]string{Lock: "lock", Unlock: "unlock", Sleep: "sleep", Resume: "resume", Shutdown: "shutdown"} {
		if string(e) != s {
			t.Errorf("%q != %q", e, s)
		}
	}
}
