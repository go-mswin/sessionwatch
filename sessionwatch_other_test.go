//go:build !(windows && (amd64 || arm64))

package sessionwatch

import (
	"context"
	"errors"
	"testing"
)

func TestWatchUnsupported(t *testing.T) {
	ch, err := Watch(context.Background())
	if !errors.Is(err, ErrUnsupported) || ch != nil {
		t.Fatalf("Watch = %v, %v; want nil, ErrUnsupported", ch, err)
	}
}
