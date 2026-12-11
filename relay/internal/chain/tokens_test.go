package chain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTokenDecimalsFromNewToken(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in struct{ Variables map[string]string }
		json.NewDecoder(r.Body).Decode(&in)
		if in.Variables["id"] != "gno.land/r/x/husd.HUSD.0000000" {
			w.Write([]byte(`{"data":{"getTransactions":null}}`))
			return
		}
		// The real shape from the Onyx indexer.
		w.Write([]byte(`{"data":{"getTransactions":[{"response":{"events":[{"type":"NewToken","pkg_path":"gno.land/p/nt/grc20/v0","attrs":[{"key":"token","value":"gno.land/r/x/husd.HUSD.0000000"},{"key":"name","value":"Hearth USD"},{"key":"symbol","value":"HUSD"},{"key":"decimals","value":"6"}]},{}]}}]}}`))
	}))
	defer srv.Close()
	tk := NewTokens(srv.URL)
	if d, ok := tk.Decimals("gno.land/r/x/husd.HUSD.0000000"); !ok || d != 6 {
		t.Fatalf("got %d %v", d, ok)
	}
	tk.Decimals("gno.land/r/x/husd.HUSD.0000000")
	if _, ok := tk.Decimals("gno.land/r/x/none.NO.0000000"); ok {
		t.Fatal("unknown token should miss")
	}
	tk.Decimals("gno.land/r/x/none.NO.0000000")
	if n := calls.Load(); n != 2 {
		t.Errorf("answers should be cached, got %d calls", n)
	}
}

func TestTokenDecimalsIndexerDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(502) }))
	defer srv.Close()
	if _, ok := NewTokens(srv.URL).Decimals("a.B.0"); ok {
		t.Fatal("an outage should miss, not guess")
	}
}
