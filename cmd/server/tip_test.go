package server

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/bsv-blockchain/arcade/chaintracks"
)

const testTip = `data: {"version":1,"previousHash":"0000000000000000000000000000000000000000000000000000000000000000","merkleRoot":"4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b","time":1231006505,"bits":486604799,"nonce":2083236893,"height":7,"hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"}` + "\n\n"

// The server must pick up a tip even if the chaintracks server starts after it,
// and again after the stream drops.
func TestKeepSubscribedRecoversTip(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Reserve an address, then free it so the first connections are refused.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()

	client := chaintracks.NewClient("http://" + addr)
	tips := keepSubscribed(ctx, 5*time.Millisecond, 20*time.Millisecond, client.SubscribeTip)
	time.Sleep(50 * time.Millisecond)
	if client.GetTip(ctx) != nil {
		t.Fatal("got a tip before the server started")
	}

	listener, err = net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("address was reused: %v", err)
	}
	// Every response sends one tip and then ends, dropping the stream.
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(testTip))
	})}
	go func() { _ = srv.Serve(listener) }()
	defer srv.Close()

	for i := 0; i < 3; i++ {
		select {
		case tip, ok := <-tips:
			if !ok || tip == nil || tip.Height != 7 {
				t.Fatalf("connection %d: unexpected tip %v, open=%v", i, tip, ok)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("connection %d: no tip", i)
		}
	}
	if client.GetTip(ctx) == nil {
		t.Fatal("GetTip is still nil")
	}
}
