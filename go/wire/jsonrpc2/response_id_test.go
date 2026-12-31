package jsonrpc2

import (
	"encoding/json"
	"net"
	"net/rpc"
	"testing"
	"time"
)

func TestCodecUnmatchedResponsesDoNotCompleteFirstCall(t *testing.T) {
	conn, peer := net.Pipe()
	codec := newTestCodec(conn)
	client := rpc.NewClientWithCodec(codec)
	defer client.Close()
	defer peer.Close()
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	// net/rpc assigns sequence zero to the first call. Keep it outstanding
	// while a later call completes and the peer replays its response.
	dec, enc := json.NewDecoder(peer), json.NewEncoder(peer)
	send := func() (*rpc.Call, string) {
		t.Helper()
		call := client.Go("Transport.Prompt", &TestArgs{}, new(TestReply), nil)
		var request Payload
		if err := dec.Decode(&request); err != nil {
			t.Fatal(err)
		}
		return call, request.ID
	}
	reply := func(id, value string) {
		t.Helper()
		data, err := json.Marshal(TestReply{Echo: value})
		if err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(Payload{Version: JSONRPC2Version, ID: id, Result: data}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(call *rpc.Call, want string) {
		t.Helper()
		select {
		case result := <-call.Done:
			if result.Error != nil {
				t.Fatal(result.Error)
			}
			if got := result.Reply.(*TestReply).Echo; got != want {
				t.Fatalf("got reply %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no reply")
		}
	}

	first, firstID := send()
	second, secondID := send()
	reply(secondID, "second")
	check(second, "second")
	reply(secondID, "duplicate")
	reply("unrecognized-id", "unknown")
	reply(firstID, "first")
	check(first, "first")
}
