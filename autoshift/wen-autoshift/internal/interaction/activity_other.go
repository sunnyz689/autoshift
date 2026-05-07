//go:build !windows

package interaction

import (
	"context"
	"log"
)

type ActivitySnapshot struct {
	MouseMoved  bool
	RecentInput bool
	MediaPlaying bool
}

func DetectUserOperating(ctx context.Context, logger *log.Logger) (bool, ActivitySnapshot) {
	_ = ctx
	if logger != nil {
		logger.Printf("activity detection fallback: non-windows platform")
	}
	return false, ActivitySnapshot{}
}
