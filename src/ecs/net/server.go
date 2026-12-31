// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import (
	"context"
	"fmt"
	"net"
	"net/rpc"
	"sync"
)

type Server struct {
	wg sync.WaitGroup
}

func (s *Server) Listen(ctx context.Context) {
	cfg := net.ListenConfig{}
	listener, err := cfg.Listen(ctx, "tcp", ":1234")
	if err != nil {
		fmt.Println("ecs/net: cannot start the server:", err)
		return
	}
	defer listener.Close()

	fmt.Println("ecs/net: listening on port 1234")

	// Closing the listener on cancellation unblocks Accept.
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()

	// Accept connections and serve their RPC requests.
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				fmt.Println("ecs/net: closing the server, waiting for its connections")
				s.wg.Wait()
				fmt.Println("ecs/net: server closed")
				return
			}
			fmt.Println("ecs/net: cannot accept a connection:", err)
			continue
		}

		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			rpc.ServeConn(conn)
		}()
	}
}

func (s *Server) Register(types ...any) {
	for _, rcvr := range types {
		rpc.Register(rcvr)
	}
}
