//go:build !linux

package sandbox

type ExecResidence struct{}

func (*ExecResidence) Close() {}
