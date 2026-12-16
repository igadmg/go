// Package raylib is a minimal stand-in for the engine's raylib package: the
// generated Keys method names rl.UnifiedKeyType.
package raylib

type UnifiedKeyType int

const (
	KeyEscape UnifiedKeyType = iota + 1
	KeyRight
	MouseLeft
)
