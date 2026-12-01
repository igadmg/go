package demo

// Add exists to show that plain Go and GONE declarations coexist in a package.
func Add(a, b int) int { return a + b }

// initRan is set by the user's init below. A package with GONE worlds gets
// a generated init as well; the two must coexist (init declares no name).
var initRan bool

func init() { initRan = true }
