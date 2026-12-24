package splice

import (
	"net"
	"os"
	"syscall"
	"testing"
)

func TestSpliceWriteError(t *testing.T) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fds[0]), "socket")
	defer f.Close()
	defer syscall.Close(fds[1])
	conn, err := net.FileConn(f)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := syscall.Write(fds[1], []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := conn.(*net.UnixConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if n, err := Splice(conn, conn, 0); n != 0 || err != nil {
		t.Errorf("zero length: got (%d, %v), want (0, nil)", n, err)
	}
	if n, err := Splice(conn, conn, 1); n != 0 || err != syscall.EPIPE {
		t.Errorf("got (%d, %v), want (0, %v)", n, err, syscall.EPIPE)
	}
}
