//go:build !darwin && !windows && !linux

package systemproxy

import "context"

const (
	hasSettings      = false
	readsEnvironment = true
)

func settingsProxies(context.Context, string) ([]string, error) { return nil, nil }
