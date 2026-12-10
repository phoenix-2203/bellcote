#!/usr/bin/env bash
# Runs every bell/v2 feature once on Onyx, so each one has a real
# transaction behind it. Afterwards, scripts/proof-report.py reads the
# transactions back from the indexer and writes PROOF.md.
#
#   OWNER_KEY  the key that owns the inbox (default: bellcote)
#   OTHER_KEY  a second key that claims the quest and sends the payment (default: tester)
#
# gnokey asks for each key's password on every step. Nothing is stored.
set -u

OWNER_KEY=${OWNER_KEY:-bellcote}
OTHER_KEY=${OTHER_KEY:-tester}
NS=gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5
BELL=$NS/bell/v2
QUEST=$NS/questdemo/v2
TOKEN=gno.land/r/gnoland/wugnot
RPC=https://rpc.onyx.testnets.gno.land:443
GAS=(-gas-fee 40000ugnot -gas-wanted 20000000 -chainid onyx-1 -remote "$RPC")
LOG=prove-v2.log

owner=$(gnokey list | awk -v k="$OWNER_KEY" '$2==k {for(i=1;i<=NF;i++) if($i ~ /^g1/){gsub(/[^a-z0-9]/,"",$i); print $i}}' | head -1)
if [ -z "$owner" ]; then echo "No key named $OWNER_KEY. Set OWNER_KEY."; exit 1; fi
echo "Inbox owner: $owner ($OWNER_KEY)"
if ! curl -s -m 10 -o /dev/null "$RPC/status"; then
  echo "The Onyx RPC isn't answering. Try again later."; exit 1
fi
: > "$LOG"

step() { # step "label" key gnokey-args...
  local label=$1 key=$2; shift 2
  echo; echo "== $label"
  local out
  out=$(gnokey maketx "$@" "${GAS[@]}" "$key" 2>&1 | tee /dev/tty)
  if grep -q "OK!" <<<"$out"; then
    echo "$label|$(grep -o 'TX HASH: *[^ ]*' <<<"$out" | awk '{print $3}')" >> "$LOG"
  else
    echo "   (failed, carrying on)"
    echo "$label|FAILED" >> "$LOG"
  fi
}

step "Mark notice 1 read"            "$OWNER_KEY" call -pkgpath "$BELL"  -func Ack -args 1
step "Watch wugnot payments to me"   "$OWNER_KEY" call -pkgpath "$BELL"  -func AddWatch -args gno.land/p/nt/grc20/v0 -args Transfer -args to
step "Post quest 2"                  "$OWNER_KEY" call -pkgpath "$QUEST" -func PostQuest -args "Record the Bellcote demo"
step "Claim quest 2 (notice 2)"      "$OTHER_KEY" call -pkgpath "$QUEST" -func Claim -args 2
step "Mark all read"                 "$OWNER_KEY" call -pkgpath "$BELL"  -func AckAll
step "Dismiss notice 1 (refund)"     "$OWNER_KEY" call -pkgpath "$BELL"  -func Dismiss -args 1
step "Clear read notices (refund)"   "$OWNER_KEY" call -pkgpath "$BELL"  -func ClearRead
step "Wrap 1000ugnot as wugnot"      "$OTHER_KEY" call -pkgpath "$TOKEN" -func Deposit -send 1000ugnot
step "Pay the owner 1000 wugnot"     "$OTHER_KEY" call -pkgpath "$TOKEN" -func Transfer -args "$owner" -args 1000

echo; echo "Done. Hashes are in $LOG:"; cat "$LOG"
echo "Discord should have rung twice: quest 2 claimed, and the wugnot payment."
