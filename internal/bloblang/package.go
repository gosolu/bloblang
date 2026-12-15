// Copyright 2025 Redpanda Data, Inc.

package bloblang

import (
	"github.com/gosolu/bloblang/internal/bloblang/plugins"
)

func init() {
	if err := plugins.Register(); err != nil {
		panic(err)
	}
}
