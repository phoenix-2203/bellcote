package indexer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestRangeParsesRealResponse(t *testing.T) {
	fixture, err := os.ReadFile("testdata/range_tallypact.json")
	if err != nil {
		t.Fatal(err)
	}
	var gotVars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req gqlRequest
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("bad request: %v", err)
		}
		if !strings.Contains(req.Query, "heightAndIndex: ASC") {
			t.Errorf("range must be ordered oldest first")
		}
		gotVars = req.Variables
		w.Write(fixture)
	}))
	defer srv.Close()

	c := New(srv.URL, "")
	txs, err := c.Range(context.Background(), 1616700, 1616800)
	if err != nil {
		t.Fatal(err)
	}
	if gotVars["from"].(float64) != 1616699 || gotVars["to"].(float64) != 1616801 {
		t.Errorf("range bounds should be inclusive, got %v", gotVars)
	}
	if len(txs) != 1 {
		t.Fatalf("want 1 tx, got %d", len(txs))
	}
	tx := txs[0]
	if tx.Height != 1616777 || len(tx.Events()) != 3 {
		t.Fatalf("unexpected tx: %+v", tx)
	}
	ev := tx.Events()[1]
	if !ev.IsGno() || ev.Type != "MilestoneApproved" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if v, _ := ev.Attr("recipient"); v != "g1trngzkusd962v9feuq83axgd09n48g0kvu0z5y" {
		t.Errorf("recipient attr = %q", v)
	}
	if tx.Events()[0].IsGno() {
		t.Error("TransferEvent must not count as a Gno event")
	}
}

func TestRangeSurfacesGraphQLErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"boom"}]}`))
	}))
	defer srv.Close()
	if _, err := New(srv.URL, "").Range(context.Background(), 1, 2); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("want boom error, got %v", err)
	}
}

// fakeWS speaks graphql-transport-ws like the Onyx indexer: ack, then a ping,
// then the captured "next" message, then complete.
func fakeWS(t *testing.T, sawPong chan<- bool) *httptest.Server {
	next, err := os.ReadFile("testdata/ws_next.json")
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"graphql-transport-ws"}})
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		defer conn.CloseNow()
		ctx := r.Context()
		read := func() wsMessage {
			_, b, err := conn.Read(ctx)
			if err != nil {
				return wsMessage{}
			}
			var m wsMessage
			json.Unmarshal(b, &m)
			return m
		}
		if m := read(); m.Type != "connection_init" {
			t.Errorf("first message = %q, want connection_init", m.Type)
		}
		conn.Write(ctx, websocket.MessageText, []byte(`{"type":"connection_ack"}`))
		sub := read()
		if sub.Type != "subscribe" || !strings.Contains(string(sub.Payload), "getTransactions") {
			t.Errorf("bad subscribe: %+v", sub)
		}
		conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`))
		if m := read(); m.Type == "pong" {
			sawPong <- true
		}
		conn.Write(ctx, websocket.MessageText, next)
		conn.Write(ctx, websocket.MessageText, []byte(`{"id":"bellcote","type":"complete"}`))
		time.Sleep(50 * time.Millisecond)
	}))
}

func TestSubscribeProtocol(t *testing.T) {
	sawPong := make(chan bool, 1)
	srv := fakeWS(t, sawPong)
	defer srv.Close()

	c := New("", "ws"+strings.TrimPrefix(srv.URL, "http"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var got []Tx
	err := c.Subscribe(ctx, func(tx Tx) error { got = append(got, tx); return nil })
	if err != ErrSubscriptionClosed {
		t.Fatalf("want ErrSubscriptionClosed, got %v", err)
	}
	select {
	case <-sawPong:
	default:
		t.Error("client did not answer the server ping")
	}
	if len(got) != 1 || got[0].Height != 1670661 {
		t.Fatalf("unexpected txs: %+v", got)
	}
}
