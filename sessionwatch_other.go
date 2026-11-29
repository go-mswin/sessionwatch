//go:build !(windows && (amd64 || arm64))

package sessionwatch

import "context"

func watch(context.Context) (<-chan Event, error) { return nil, ErrUnsupported }
