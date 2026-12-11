package chain

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeRPC(t *testing.T, deployed map[string]bool, calls *int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		data := strings.TrimPrefix(r.URL.Query().Get("data"), "0x")
		b, _ := hex.DecodeString(data)
		if deployed[string(b)] {
			fmt.Fprint(w, `{"result":{"response":{"ResponseBase":{"Error":null,"Data":"Z25vbW9kLnRvbWw="}}}}`)
			return
		}
		fmt.Fprint(w, `{"result":{"response":{"ResponseBase":{"Error":{"@type":"/vm.InvalidPkgPathError"},"Data":null}}}}`)
	}))
}

func TestExistsAsksOnceForADeployedPackage(t *testing.T) {
	calls := 0
	srv := fakeRPC(t, map[string]bool{"gno.land/r/a/app": true}, &calls)
	defer srv.Close()
	p := NewPackages(srv.URL)
	if !p.Exists("gno.land/r/a/app") || !p.Exists("gno.land/r/a/app") {
		t.Fatal("a deployed realm should exist")
	}
	if p.Exists("gno.land/r/a/missing") || p.Exists("gno.land/r/a/missing") {
		t.Fatal("a missing realm should not exist")
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (answers are cached)", calls)
	}
}

func TestExistsSaysYesWhenTheRPCIsDown(t *testing.T) {
	p := NewPackages("http://127.0.0.1:1")
	if !p.Exists("gno.land/r/a/app") {
		t.Error("an unreachable RPC should not hide apps")
	}
}
