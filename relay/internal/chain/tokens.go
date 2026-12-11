package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Tokens finds how many decimals a GRC20 token has, so a payment alert can
// say "102 HUSD" instead of "102,000,000 base units". Every token built on
// gno.land/p/nt/grc20 announces itself with a NewToken event that carries
// its decimals, so one indexer query answers for any token. A found answer
// never changes and is kept for good; a miss is asked again after Recheck.
type Tokens struct {
	Indexer string // GraphQL endpoint over HTTP
	HTTP    *http.Client
	Recheck time.Duration

	mu      sync.Mutex
	known   map[string]int
	checked map[string]time.Time
}

// NewTokens returns a lookup against the indexer at url.
func NewTokens(url string) *Tokens {
	return &Tokens{Indexer: url, HTTP: &http.Client{Timeout: 5 * time.Second}, Recheck: 10 * time.Minute,
		known: map[string]int{}, checked: map[string]time.Time{}}
}

// Decimals returns the decimals of the token whose ID is id (the token
// attribute of its Transfer events), and false if it can't be found now.
func (t *Tokens) Decimals(id string) (int, bool) {
	if id == "" {
		return 0, false
	}
	t.mu.Lock()
	if d, ok := t.known[id]; ok {
		t.mu.Unlock()
		return d, true
	}
	if at, ok := t.checked[id]; ok && time.Since(at) < t.Recheck {
		t.mu.Unlock()
		return 0, false
	}
	t.mu.Unlock()

	d, ok, err := t.query(id)
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil && ok {
		t.known[id] = d
		return d, true
	}
	t.checked[id] = time.Now()
	return 0, false
}

const tokenQuery = `query($id: String!) { getTransactions(where: {success: {eq: true}, response: {events: {GnoEvent: {type: {eq: "NewToken"}, pkg_path: {eq: "gno.land/p/nt/grc20/v0"}, attrs: {key: {eq: "token"}, value: {eq: $id}}}}}}) { response { events { ... on GnoEvent { type pkg_path attrs { key value } } } } } }`

func (t *Tokens) query(id string) (int, bool, error) {
	body, _ := json.Marshal(map[string]any{"query": tokenQuery, "variables": map[string]string{"id": id}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Indexer, bytes.NewReader(body))
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("indexer: %s", resp.Status)
	}
	var out struct {
		Data struct {
			Txs []struct {
				Response struct {
					Events []struct {
						Type    string `json:"type"`
						PkgPath string `json:"pkg_path"`
						Attrs   []struct{ Key, Value string }
					} `json:"events"`
				} `json:"response"`
			} `json:"getTransactions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, false, err
	}
	for _, tx := range out.Data.Txs {
		for _, ev := range tx.Response.Events {
			if ev.Type != "NewToken" || ev.PkgPath != "gno.land/p/nt/grc20/v0" {
				continue
			}
			var tok, dec string
			for _, a := range ev.Attrs {
				switch a.Key {
				case "token":
					tok = a.Value
				case "decimals":
					dec = a.Value
				}
			}
			if tok != id {
				continue
			}
			d, err := strconv.Atoi(dec)
			if err != nil || d < 0 || d > 36 {
				return 0, false, nil
			}
			return d, true, nil
		}
	}
	return 0, false, nil
}
