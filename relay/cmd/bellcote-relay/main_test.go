package main

import (
	"strings"
	"testing"
)

func TestMainnetSwitch(t *testing.T) {
	env := map[string]string{"NETWORK": "mainnet", "BELLCOTE_PKG": "gno.land/r/g1x/bell/v3", "STATE_FILE": "/data/bellcote-state.json"}
	c, err := loadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.ChainID != "gnoland-1" || c.RPC != "https://rpc.gno.land:443" || c.IndexerWS != "wss://indexer.gno.land/graphql/query" || c.GnowebURL != "https://gno.land" {
		t.Errorf("mainnet defaults: %+v", c)
	}
	if c.StateFile != "/data/bellcote-state-gnoland-1-v3.json" {
		t.Errorf("state file = %q, want a mainnet-only file", c.StateFile)
	}
	if c.SignURL != "https://phoenix-2203.github.io/bellcote/sign/?net=gnoland-1" {
		t.Errorf("sign URL = %q", c.SignURL)
	}
	env["NETWORK"] = "testnet"
	c, _ = loadConfig(func(k string) string { return env[k] })
	if c.ChainID != "onyx-1" || c.StateFile != "/data/bellcote-state-onyx-1-v3.json" || strings.Contains(c.SignURL, "net=") {
		t.Errorf("testnet on v3 gets its own state: %+v", c)
	}
	env["BELLCOTE_PKG"] = "gno.land/r/g1x/bell/v2"
	c, _ = loadConfig(func(k string) string { return env[k] })
	if c.StateFile != "/data/bellcote-state.json" {
		t.Errorf("Onyx on v2 must keep its original state file: %q", c.StateFile)
	}
	env["NETWORK"] = "moon"
	if _, err := loadConfig(func(k string) string { return env[k] }); err == nil {
		t.Error("an unknown NETWORK should be refused")
	}
}
