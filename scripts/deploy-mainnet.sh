#!/usr/bin/env bash
# Deploys Bellcote to Gno.land mainnet (gnoland-1) with the same key that
# deployed it on the Onyx testnet, as the Gnome Tavern rules require.
#
#   OWNER_KEY   the gnokey key that deployed on testnet (default: bellcote)
#   QUESTDEMO   1 to also deploy the example quest board (default: 1)
#
# Paths are permanent on mainnet. They match testnet exactly:
#   gno.land/r/<your address>/bell/v2 and .../questdemo/v2
set -u

OWNER_KEY=${OWNER_KEY:-bellcote}
QUESTDEMO=${QUESTDEMO:-1}
RPC=https://rpc.gno.land:443
CHAIN=gnoland-1
cd "$(dirname "$0")/.."

addr=$(gnokey list | awk -v k="$OWNER_KEY" '$2==k {for(i=1;i<=NF;i++) if($i ~ /^g1/){gsub(/[^a-z0-9]/,"",$i); print $i}}' | head -1)
if [ -z "$addr" ]; then echo "No key named $OWNER_KEY. Set OWNER_KEY."; exit 1; fi
NS=gno.land/r/$addr
echo "Deploying as $addr ($OWNER_KEY) to $CHAIN"

# The realms are written for this namespace.
want="gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"
if [ "$NS" != "$want" ]; then
  echo "This key's namespace is $NS, but the code is written for $want."
  echo "Run scripts/set-namespace.sh first, or use the key that deployed on testnet."
  exit 1
fi

# Balance: about 6.5 GNOT of storage for bell, 1.5 for questdemo, plus fees.
need=7000000; [ "$QUESTDEMO" = 1 ] && need=9000000
bal=$(gnokey query "auth/accounts/$addr" -remote "$RPC" 2>/dev/null | grep -o '"coins": *"[0-9]*ugnot"' | grep -o '[0-9]*' | head -1)
bal=${bal:-0}
printf 'Balance: %s GNOT (need about %s)\n' "$(awk "BEGIN{print $bal/1000000}")" "$(awk "BEGIN{print $need/1000000}")"
if [ "$bal" -lt "$need" ]; then
  echo "Not enough GNOT on mainnet yet. Wait for the hackathon's GNOT, or send some to $addr."
  exit 1
fi

deploy() { # deploy <dir> <gas-wanted> <fee>
  local dir=$1 path="$NS/$1"
  if gnokey query vm/qfile -data "$path" -remote "$RPC" 2>/dev/null | grep -q "gnomod.toml\|\.gno"; then
    echo "== $path is already on mainnet, skipping" >&2; return 0
  fi
  echo >&2; echo "== Deploying $path" >&2
  local out
  out=$(gnokey maketx addpkg -pkgpath "$path" -pkgdir "realm/$dir" \
        -gas-fee "$3" -gas-wanted "$2" -chainid "$CHAIN" -remote "$RPC" "$OWNER_KEY" 2>&1 | tee /dev/tty)
  if ! grep -q "OK!" <<<"$out"; then echo "Deploy of $path failed. Nothing else was changed." >&2; exit 1; fi
  grep -o 'HEIGHT: *[0-9]*' <<<"$out" | grep -o '[0-9]*' | head -1
}

h_bell=$(deploy bell/v2 100000000 120000ugnot | tail -1)
[ "$QUESTDEMO" = 1 ] && deploy questdemo/v2 20000000 30000ugnot >/dev/null

echo
echo "Done. Bellcote is on mainnet."
echo
echo "1. Add these two lines at the top of your DoraHacks build's Details:"
echo "   Mainnet deployment link: https://gno.land/r/$addr/bell/v2"
echo "   Mainnet realm or package path: $NS/bell/v2"
echo
echo "2. On the server, switch the relay to mainnet:"
echo "   cd /root/bellcote/relay && git pull"
echo "   grep -q '^NETWORK=' .env && sed -i 's/^NETWORK=.*/NETWORK=mainnet/' .env || echo NETWORK=mainnet >> .env"
echo "   sed -i 's/^START_HEIGHT=.*/START_HEIGHT=${h_bell:-<the HEIGHT printed above>}/' .env"
echo "   docker compose up -d --build && docker compose logs --tail 20"
echo
echo "3. Tell Claude the deploy height (${h_bell:-see above}) to switch the site to mainnet."
