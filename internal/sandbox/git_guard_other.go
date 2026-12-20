//go:build darwin || windows

package sandbox

import "errors"

func newGitScopeGuard(*gitAccessPaths) (gitScopeGuard, error) {
	return nil, errors.New("Git scope monitoring requires Linux")
}
