package rdp_test

import (
	"bytes"
	"context"
	"encoding/asn1"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/rdp"
)

// served is a browser's end of a desktop on vm, and what Serve ended with.
func served(t *testing.T, ctx context.Context, vm *fakevm.VM) (net.Conn, <-chan error) {
	t.Helper()
	here, there := net.Pipe()
	here.SetDeadline(time.Now().Add(10 * time.Second))
	t.Cleanup(func() { here.Close() })
	over := make(chan error, 1)
	go func() {
		over <- rdp.Serve(ctx, there, "10.7.20.15:3389", func(ctx context.Context) (net.Conn, error) { return vm.Dial(ctx, "tcp", "10.7.20.15:3389") })
	}()
	return here, over
}

func ended(t *testing.T, over <-chan error) error {
	t.Helper()
	select {
	case err := <-over:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("it did not end")
		return nil
	}
}

func TestADesktopIsOpenedAndCarriedBothWays(t *testing.T) {
	t.Parallel()
	vm := fakevm.New(t)
	c, over := served(t, t.Context(), vm)
	got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "192.0.2.1:22", ProxyAuth: "x", X224: fakevm.X224Ask})
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 3390 || got.Error.Code != 0 || got.ServerAddr != "10.7.20.15:3389" || len(got.X224) != 19 || len(got.CertChain) != 1 || !bytes.Equal(got.CertChain[0], vm.DesktopCert) {
		t.Fatalf("the answer: %+v", got)
	}
	// Much more than one read, so that nothing is lost or cut at a border.
	sent, back := bytes.Repeat([]byte("a line of the desktop\n"), 20_000), make([]byte, 22*20_000)
	go c.Write(sent)
	if _, err := io.ReadFull(c, back); err != nil || !bytes.Equal(sent, back) {
		t.Fatalf("what the VM said back: %v", err)
	}
	c.Close()
	if err := ended(t, over); err != nil {
		t.Fatalf("once the browser is gone: %v", err)
	}
}

func TestADesktopEndsWithItsRequest(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	c, over := served(t, ctx, fakevm.New(t))
	if _, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, X224: fakevm.X224Ask}); err != nil {
		t.Fatal(err)
	}
	cancel()
	ended(t, over)
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("the browser's end stayed open")
	}
}

func TestTheBrowserIsToldWhyThereIsNoDesktop(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		set  func(*fakevm.VM)
		code int
	}{
		"the VM is out of reach": {func(vm *fakevm.VM) { vm.Down = true }, 103},
		"the VM offers no TLS":   {func(vm *fakevm.VM) { vm.NoTLS = true }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			vm := fakevm.New(t)
			vm.Set(tc.set)
			c, over := served(t, t.Context(), vm)
			got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, X224: fakevm.X224Ask})
			if err != nil || got.Error.Code != tc.code || len(got.CertChain) != 0 {
				t.Fatalf("the answer: %+v %v", got, err)
			}
			if ended(t, over) == nil {
				t.Fatal("Serve says there was a desktop")
			}
		})
	}
}

// What is not the one message a client sends reaches no VM, and never makes Guildhall keep more of it than that message
// may have.
func TestOnlyAClientsMessageReachesTheVM(t *testing.T) {
	t.Parallel()
	der := func(d fakevm.Desktop) []byte {
		b, err := asn1.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, sent := range map[string][]byte{
		"another protocol":      []byte("GET / HTTP/1.1\r\n\r\n"),
		"another version":       der(fakevm.Desktop{Version: 3389, X224: fakevm.X224Ask}),
		"no connection request": der(fakevm.Desktop{Version: 3390}),
		"too long":              der(fakevm.Desktop{Version: 3390, ProxyAuth: strings.Repeat("x", 16<<10), X224: fakevm.X224Ask})[:64],
		"a length of 4 GB":      {0x30, 0x84, 0xff, 0xff, 0xff, 0xff},
		"a length without end":  {0x30, 0x80, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			vm := fakevm.New(t)
			c, over := served(t, t.Context(), vm)
			go c.Write(sent)
			if err := ended(t, over); err == nil {
				t.Fatal("it was taken")
			}
			if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Fatalf("the browser's end: %v", err)
			}
			vm.Set(func(vm *fakevm.VM) {
				if len(vm.Dialed) > 0 {
					t.Errorf("dialed %v", vm.Dialed)
				}
			})
		})
	}
}
