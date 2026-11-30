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
		fmt.Println("Ошибка при запуске сервера:", err)
		return
	}
	defer listener.Close()

	fmt.Println("Сервер запущен на порту 1234")

	// Closing the listener on cancellation unblocks Accept.
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()

	// Принимаем соединения и обслуживаем RPC-запросы
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				fmt.Println("Закрываем сервер. Ожидаем задачи")
				s.wg.Wait()
				fmt.Println("сервер закрыт")
				return
			}
			fmt.Println("Ошибка при принятии соединения:", err)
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
