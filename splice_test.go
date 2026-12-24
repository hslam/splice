// Copyright (c) 2020 Meng Huang (mhboy@outlook.com)
// This package is licensed under a MIT license that can be found in the LICENSE file.

package splice

import (
	"bytes"
	"io"
	"io/ioutil"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestSplice(t *testing.T) {
	addr := "127.0.0.1:8888"
	proxyAddr := "127.0.0.1:9999"
	contents := "Hello world"
	wg := sync.WaitGroup{}
	// Start server listening on a socket.
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		t.Error(err)
	}
	defer lis.Close()
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn, err := lis.Accept()
		if err != nil {
			t.Error(err)
		}
		defer conn.Close()
		b, _ := ioutil.ReadAll(conn)
		if string(b) != contents {
			t.Errorf("contents not transmitted: got %s (len=%d), want %s\n", string(b), len(b), contents)
		}
	}()

	// Start server listening on a socket.
	plis, err := net.Listen("tcp", proxyAddr)
	if err != nil {
		t.Error(err)
	}
	defer plis.Close()
	wg.Add(1)
	go func() {
		defer wg.Wait()
		defer wg.Done()
		conn, err := plis.Accept()
		if err != nil {
			t.Error(err)
		}
		defer conn.Close()
		proxy, err := net.Dial("tcp", addr)
		if err != nil {
			t.Error(err)
		}
		defer proxy.Close()
		time.Sleep(time.Millisecond * 100)
		written, err := Splice(proxy, conn, 1024)
		if err != nil && err != syscall.EAGAIN && err != EOF {
			t.Error(err)
		}
		if int(written) != len(contents) {
			t.Error()
		}
	}()
	// Send source file to server.
	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Error(err)
	}
	conn.Write([]byte(contents))
	conn.Close()
	wg.Wait()
}

func TestSpliceBuffer(t *testing.T) {
	addr := "127.0.0.1:8888"
	proxyAddr := "127.0.0.1:9999"
	contents := "Hello world"
	wg := sync.WaitGroup{}
	// Start server listening on a socket.
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		t.Error(err)
	}
	defer lis.Close()
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn, err := lis.Accept()
		if err != nil {
			t.Error(err)
		}
		defer conn.Close()
		b, _ := ioutil.ReadAll(conn)
		if string(b) != contents {
			t.Errorf("contents not transmitted: got %s (len=%d), want %s\n", string(b), len(b), contents)
		}
	}()

	// Start server listening on a socket.
	plis, err := net.Listen("tcp", proxyAddr)
	if err != nil {
		t.Error(err)
	}
	defer plis.Close()
	wg.Add(1)
	go func() {
		defer wg.Wait()
		defer wg.Done()
		conn, err := plis.Accept()
		if err != nil {
			t.Error(err)
		}
		defer conn.Close()
		proxy, err := net.Dial("tcp", addr)
		if err != nil {
			t.Error(err)
		}
		defer proxy.Close()
		time.Sleep(time.Millisecond * 100)
		written, err := spliceBuffer(proxy, conn, 1024)
		if err != nil && err != syscall.EAGAIN && err != EOF {
			t.Error(err)
		}
		if int(written) != len(contents) {
			t.Error()
		}
	}()
	// Send source file to server.
	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Error(err)
	}
	conn.Write([]byte(contents))
	conn.Close()
	wg.Wait()
}

type testConn struct {
	net.Conn
	read  func([]byte) (int, error)
	write func([]byte) (int, error)
}

func (c testConn) Read(p []byte) (int, error) {
	return c.read(p)
}

func (c testConn) Write(p []byte) (int, error) {
	return c.write(p)
}

func TestSpliceBufferLimit(t *testing.T) {
	for _, limit := range []int64{0, 2} {
		const data = "abcdef"
		src := bytes.NewBufferString(data)
		var dst bytes.Buffer
		n, err := Splice(testConn{write: dst.Write}, testConn{read: src.Read}, limit)
		if err != nil || n != limit || dst.String() != data[:limit] || src.String() != data[limit:] {
			t.Errorf("limit %d: got (%d, %v), sent %q, remaining %q", limit, n, err, dst.String(), src.String())
		}
	}
}

func TestSpliceBufferLargeRead(t *testing.T) {
	const size = maxSpliceSize + 1
	src := bytes.NewReader(make([]byte, size))
	n, err := Splice(testConn{write: ioutil.Discard.Write}, testConn{read: src.Read}, size)
	if n != size || err != nil {
		t.Errorf("got (%d, %v), want (%d, nil)", n, err, size)
	}
}

func TestSpliceBufferReadError(t *testing.T) {
	for _, readErr := range []error{io.EOF, io.ErrUnexpectedEOF} {
		src := testConn{read: func(p []byte) (int, error) {
			return copy(p, "abc"), readErr
		}}
		var dst bytes.Buffer
		n, err := Splice(testConn{write: dst.Write}, src, 3)
		if n != 3 || err != readErr || dst.String() != "abc" {
			t.Errorf("read error %v: got (%d, %v), sent %q", readErr, n, err, dst.String())
		}
	}
}

func TestSpliceBufferWriteError(t *testing.T) {
	for _, tt := range []struct {
		written  int
		writeErr error
		wantErr  error
	}{
		{0, io.ErrClosedPipe, io.ErrClosedPipe},
		{1, io.ErrClosedPipe, io.ErrClosedPipe},
		{0, nil, io.ErrShortWrite},
	} {
		src := bytes.NewBufferString("abc")
		dst := testConn{write: func(p []byte) (int, error) {
			return tt.written, tt.writeErr
		}}
		n, err := Splice(dst, testConn{read: src.Read}, 3)
		if n != int64(tt.written) || err != tt.wantErr {
			t.Errorf("got (%d, %v), want (%d, %v)", n, err, tt.written, tt.wantErr)
		}
	}
}

func TestBucket(t *testing.T) {
	if contexts(maxContexts/maxContextsPerBucket) < 0 {
		t.Error()
	}
	MaxIdleContextsPerBucket(maxIdleContexts)
	var ctxs = make([]*context, maxIdleContexts+1)
	for i := 0; i < len(ctxs); i++ {
		ctx, err := assignBucket(0).GetInstance().Get()
		if err != nil {
			t.Error(err)
		} else {
			ctx.alive = true
			ctxs[i] = ctx
		}
	}
	for i := 0; i < len(ctxs); i++ {
		ctx := ctxs[i]
		assignBucket(0).GetInstance().Free(ctx)
	}
	{
		ctx, err := assignBucket(0).GetInstance().Get()
		if err != nil {
			t.Error(err)
		} else {
			ctx.alive = true
			assignBucket(0).GetInstance().Free(ctx)
		}
	}
	time.Sleep(time.Second * 2)
	assignBucket(0).GetInstance().Release()
	assignBucket(0).GetInstance().Release()
	{
		ctx, err := assignBucket(0).GetInstance().Get()
		if err != nil {
			t.Error(err)
		} else {
			ctx.alive = true
			assignBucket(0).GetInstance().Free(ctx)
		}
	}
	time.Sleep(time.Second * 2)
}

func TestAssignPool(t *testing.T) {
	p := assignPool(1024)
	b := p.Get().([]byte)
	if len(b) < 1024 {
		t.Error(len(b))
	}
	assignPool(1024)
}
