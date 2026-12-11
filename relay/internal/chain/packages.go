// Package chain answers small questions about the chain over its RPC.
package chain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Packages reports whether a package or realm is deployed, so the bots only
// offer apps that exist on the chain they serve. A deployed package stays
// deployed, so a yes is kept for good; a no is asked again after Recheck.
type Packages struct {
	RPC     string
	HTTP    *http.Client
	Recheck time.Duration

	mu      sync.Mutex
	found   map[string]bool
	checked map[string]time.Time
}

// NewPackages returns a checker for the chain behind rpc.
func NewPackages(rpc string) *Packages {
	return &Packages{RPC: rpc, HTTP: &http.Client{Timeout: 5 * time.Second}, Recheck: 10 * time.Minute,
		found: map[string]bool{}, checked: map[string]time.Time{}}
}

// Exists says whether path is deployed. When the RPC can't be reached it
// answers true, so an outage never empties the catalog.
func (p *Packages) Exists(path string) bool {
	p.mu.Lock()
	if p.found[path] {
		p.mu.Unlock()
		return true
	}
	if t, ok := p.checked[path]; ok && time.Since(t) < p.Recheck {
		p.mu.Unlock()
		return false
	}
	p.mu.Unlock()

	ok, err := p.query(path)
	if err != nil {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if ok {
		p.found[path] = true
	} else {
		p.checked[path] = time.Now()
	}
	return ok
}

func (p *Packages) query(path string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := fmt.Sprintf(`%s/abci_query?path="vm/qfile"&data=0x%s`, p.RPC, hex.EncodeToString([]byte(path)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("rpc: %s", resp.Status)
	}
	var out struct {
		Result struct {
			Response struct {
				ResponseBase struct {
					Error json.RawMessage `json:"Error"`
					Data  string          `json:"Data"`
				} `json:"ResponseBase"`
			} `json:"response"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, err
	}
	rb := out.Result.Response.ResponseBase
	return (len(rb.Error) == 0 || string(rb.Error) == "null") && rb.Data != "", nil
}
