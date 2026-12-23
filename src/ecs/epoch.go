// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "sync/atomic"

// idEpoch counts the renumberings of the process: every pack (PackWorlds,
// and so every Save) and every Load gives the live entities of the worlds it
// packs or loads other ids (D61, D87). An id kept outside world data belongs
// to the epoch it was read in (D80).
var idEpoch atomic.Uint64

// IdEpoch returns the id epoch of the process: it grows by one on every
// pack and every Load, the moments the ids of the packed and the loaded
// worlds change. A network peer sends the epoch with the ids it hands out;
// a call that carries an older epoch names entities by a numbering that is
// gone, and is refused instead of reaching whatever entity has that id now
// (D80).
// It is safe to call from any goroutine.
func IdEpoch() uint64 { return idEpoch.Load() }

// nextIdEpoch marks a renumbering. It is called between frames, after the
// new ids are in place.
func nextIdEpoch() { idEpoch.Add(1) }
