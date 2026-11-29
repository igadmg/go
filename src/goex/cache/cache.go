package cache

import (
	"goex/mathex"
	"goex/unsafeex"
)

type cacheLinePad struct {
	_ [64]byte
}

var CacheLinePadSize = int(unsafeex.Sizeof[cacheLinePad]())

func PerfectPageSize[T any]() int {
	return mathex.LCM(CacheLinePadSize, int(unsafeex.Sizeof[T]()))
}
