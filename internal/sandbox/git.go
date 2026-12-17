package sandbox

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
)

type gitAccessContextKey struct{}

func ContextWithGitAccess(ctx context.Context, allowed bool) context.Context {
	return context.WithValue(ctx, gitAccessContextKey{}, allowed)
}

func GitAccessFromContext(ctx context.Context) bool {
	allowed, _ := ctx.Value(gitAccessContextKey{}).(bool)
	return allowed
}

type gitScopeKey struct{}

func ContextWithGitScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ContextWithGitAccess(ctx, true), gitScopeKey{}, scope)
}

func GitScope(ctx context.Context) string {
	scope, _ := ctx.Value(gitScopeKey{}).(string)
	return scope
}

func IsGitDeniedPath(path string) bool {
	clean := "/" + filepath.ToSlash(filepath.Clean(path))
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		clean = strings.ToLower(clean)
	}
	return strings.HasSuffix(clean, "/.git") || strings.Contains(clean, "/.git/")
}
