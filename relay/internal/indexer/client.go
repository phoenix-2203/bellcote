// Package indexer reads transactions from a Gno tx-indexer over GraphQL:
// ranges over HTTP for catch-up, and a live websocket subscription.
package indexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// Attr is one key/value attribute of a Gno event.
type Attr struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Event is one event in a transaction response. Only Gno events (emitted by
// realms with chain.Emit) carry Type, PkgPath and Attrs.
type Event struct {
	Typename string `json:"__typename"`
	Type     string `json:"type"`
	PkgPath  string `json:"pkg_path"`
	Attrs    []Attr `json:"attrs"`
}

// IsGno reports whether the event was emitted by a realm.
func (e Event) IsGno() bool { return e.Typename == "GnoEvent" }

// Attr returns the value of attribute key, if present.
func (e Event) Attr(key string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Key == key {
			return a.Value, true
		}
	}
	return "", false
}

// Tx is a successful transaction and its events.
type Tx struct {
	Hash     string `json:"hash"`
	Index    int    `json:"index"`
	Height   int64  `json:"block_height"`
	Response struct {
		Events []Event `json:"events"`
	} `json:"response"`
}

// Events returns the transaction's events.
func (t Tx) Events() []Event { return t.Response.Events }

// txSelection is the GraphQL selection used everywhere, so live and catch-up
// transactions have the same shape.
const txSelection = `hash index block_height response { events { __typename ... on GnoEvent { type pkg_path attrs { key value } } } }`

// Client talks to one indexer.
type Client struct {
	HTTPURL string // e.g. https://indexer.onyx.testnets.gno.land/graphql/query
	WSURL   string // e.g. wss://indexer.onyx.testnets.gno.land/graphql/query
	HTTP    *http.Client
}

// New returns a client with a sensible HTTP timeout.
func New(httpURL, wsURL string) *Client {
	return &Client{HTTPURL: httpURL, WSURL: wsURL, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Message string `json:"message"`
}

func (c *Client) do(ctx context.Context, query string, vars map[string]any, out any) error {
	body, err := json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.HTTPURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("indexer: HTTP %d", resp.StatusCode)
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []gqlError      `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("indexer: decode: %w", err)
	}
	if len(envelope.Errors) > 0 {
		return fmt.Errorf("indexer: %s", envelope.Errors[0].Message)
	}
	return json.Unmarshal(envelope.Data, out)
}

// Head returns the latest indexed block height.
func (c *Client) Head(ctx context.Context) (int64, error) {
	var out struct {
		LatestBlockHeight int64 `json:"latestBlockHeight"`
	}
	if err := c.do(ctx, `{ latestBlockHeight }`, nil, &out); err != nil {
		return 0, err
	}
	return out.LatestBlockHeight, nil
}

// Range returns successful transactions with from <= height <= to, oldest first.
func (c *Client) Range(ctx context.Context, from, to int64) ([]Tx, error) {
	query := `query ($from: Int!, $to: Int!) {
  getTransactions(
    where: { block_height: { gt: $from, lt: $to }, success: { eq: true } }
    order: { heightAndIndex: ASC }
  ) { ` + txSelection + ` }
}`
	var out struct {
		GetTransactions []Tx `json:"getTransactions"`
	}
	// gt/lt are exclusive; widen by one on each side.
	if err := c.do(ctx, query, map[string]any{"from": from - 1, "to": to + 1}, &out); err != nil {
		return nil, err
	}
	return out.GetTransactions, nil
}

// wsMessage is a graphql-transport-ws protocol message.
type wsMessage struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ErrSubscriptionClosed means the server ended the subscription.
var ErrSubscriptionClosed = errors.New("indexer: subscription closed by server")

// Subscribe streams new successful transactions to fn until ctx ends or the
// connection fails. It speaks the graphql-transport-ws protocol and answers
// server pings. Callers reconnect, after catching up with Range.
func (c *Client) Subscribe(ctx context.Context, fn func(Tx) error) error {
	conn, _, err := websocket.Dial(ctx, c.WSURL, &websocket.DialOptions{
		Subprotocols: []string{"graphql-transport-ws"},
	})
	if err != nil {
		return fmt.Errorf("indexer: dial: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)

	send := func(m wsMessage) error {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		return conn.Write(ctx, websocket.MessageText, b)
	}

	if err := send(wsMessage{Type: "connection_init", Payload: json.RawMessage(`{}`)}); err != nil {
		return err
	}
	subscribed := false
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return fmt.Errorf("indexer: read: %w", err)
		}
		var m wsMessage
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("indexer: bad message: %w", err)
		}
		switch m.Type {
		case "connection_ack":
			if subscribed {
				continue
			}
			payload, _ := json.Marshal(gqlRequest{Query: `subscription { getTransactions(where: { success: { eq: true } }) { ` + txSelection + ` } }`})
			if err := send(wsMessage{ID: "bellcote", Type: "subscribe", Payload: payload}); err != nil {
				return err
			}
			subscribed = true
		case "ping":
			if err := send(wsMessage{Type: "pong"}); err != nil {
				return err
			}
		case "next":
			var p struct {
				Data struct {
					GetTransactions Tx `json:"getTransactions"`
				} `json:"data"`
				Errors []gqlError `json:"errors"`
			}
			if err := json.Unmarshal(m.Payload, &p); err != nil {
				return fmt.Errorf("indexer: bad payload: %w", err)
			}
			if len(p.Errors) > 0 {
				return fmt.Errorf("indexer: %s", p.Errors[0].Message)
			}
			if err := fn(p.Data.GetTransactions); err != nil {
				return err
			}
		case "error":
			return fmt.Errorf("indexer: subscription error: %s", string(m.Payload))
		case "complete":
			return ErrSubscriptionClosed
		}
	}
}
