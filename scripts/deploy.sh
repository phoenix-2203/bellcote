#!/usr/bin/env bash
# Deploys Bellcote's realms with the key that owns the namespace.
#
#   NETWORK     testnet (Onyx, onyx-1) or mainnet (gnoland-1). Default: mainnet
#   VERSION     the realm version to deploy, e.g. v4. Default: v4
#   OWNER_KEY   the gnokey key that owns the namespace. Default: bellcote
#   QUESTDEMO   1 to also deploy the example quest board. Default: 1
#
# The Gnome Tavern rules want the same key and the same code on both chains,
# so deploy the same VERSION to testnet and mainnet. Paths are permanent.
set -u

NETWORK=${NETWORK:-mainnet}
VERSION=${VERSION:-v4}
OWNER_KEY=${OWNER_KEY:-bellcote}
QUESTDEMO=${QUESTDEMO:-1}
case "$NETWORK" in
  mainnet) RPC=https://rpc.gno.land:443; CHAIN=gnoland-1; WEB=https://gno.land; FEE_BELL=120000ugnot; FEE_Q=30000ugnot ;;
  testnet) RPC=https://rpc.onyx.testnets.gno.land:443; CHAIN=onyx-1; WEB=https://onyx.testnets.gno.land; FEE_BELL=200000ugnot; FEE_Q=40000ugnot ;;
  *) echo "NETWORK must be testnet or mainnet"; exit 1 ;;
esac
cd "$(dirname "$0")/.."
[ -d "realm/bell/$VERSION" ] || { echo "No realm/bell/$VERSION in this repo."; exit 1; }

addr=$(gnokey list | awk -v k="$OWNER_KEY" '$2==k {for(i=1;i<=NF;i++) if($i ~ /^g1/){gsub(/[^a-z0-9]/,"",$i); print $i}}' | head -1)
if [ -z "$addr" ]; then echo "No key named $OWNER_KEY. Set OWNER_KEY."; exit 1; fi
NS=gno.land/r/$addr
echo "Deploying bell/$VERSION as $addr ($OWNER_KEY) to $CHAIN"

# The realms are written for this namespace.
want="gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"
if [ "$NS" != "$want" ]; then
  echo "This key's namespace is $NS, but the code is written for $want."
  echo "Run scripts/set-namespace.sh first, or use the key that deployed on testnet."
  exit 1
fi

# Balance: about 7 GNOT of storage for bell, 1.5 for questdemo, plus fees.
need=7500000; [ "$QUESTDEMO" = 1 ] && need=9500000
# The RPC sometimes drops requests, so ask a few times before believing it.
bal=""
for try in 1 2 3 4 5; do
  out=$(gnokey query "auth/accounts/$addr" -remote "$RPC" 2>&1)
  if grep -q '"coins"' <<<"$out"; then
    bal=$(grep -o '"coins": *"[0-9]*ugnot"' <<<"$out" | grep -o '[0-9]*' | head -1)
    bal=${bal:-0}
    break
  fi
  if grep -q '^data: null' <<<"$out"; then bal=0; break; fi   # account has never received GNOT
  echo "Couldn't reach $RPC (try $try of 5), retrying..."
  sleep 4
done
if [ -z "$bal" ]; then
  echo "The $CHAIN RPC isn't answering, so the balance is unknown. Nothing was deployed. Try again in a few minutes."
  exit 1
fi
printf 'Balance: %s GNOT (need about %s)\n' "$(awk "BEGIN{print $bal/1000000}")" "$(awk "BEGIN{print $need/1000000}")"
if [ "$bal" -lt "$need" ]; then
  echo "Not enough GNOT on $CHAIN yet. Send some to $addr."
  exit 1
fi

# deploy <dir> <gas-wanted> <fee> sets DEPLOY_HEIGHT, or stops the script.
# It runs in this shell (not in $(...)), so a failure really stops here.
DEPLOY_HEIGHT=""
deploy() {
  local dir=$1 path="$NS/$1" out
  DEPLOY_HEIGHT=""
  if gnokey query vm/qfile -data "$path" -remote "$RPC" 2>/dev/null | grep -q "gnomod.toml\|\.gno"; then
    echo "== $path is already on $CHAIN, skipping"; return 0
  fi
  echo; echo "== Deploying $path"
  out=$(gnokey maketx addpkg -pkgpath "$path" -pkgdir "realm/$dir" \
        -gas-fee "$3" -gas-wanted "$2" -chainid "$CHAIN" -remote "$RPC" "$OWNER_KEY" 2>&1 | tee /dev/tty)
  if grep -q "OK!" <<<"$out"; then
    DEPLOY_HEIGHT=$(grep -o 'HEIGHT: *[0-9]*' <<<"$out" | grep -o '[0-9]*' | head -1)
    return 0
  fi
  if grep -q "deadline exceeded\|unable to send request\|connection refused" <<<"$out"; then
    echo
    echo "The $CHAIN RPC didn't answer. The transaction may or may not have gone through."
    echo "Wait a minute, then run this script again: it skips anything already deployed."
  else
    echo
    echo "Deploy of $path failed."
  fi
  echo "Stopped before anything else was deployed."
  exit 1
}

deploy "bell/$VERSION" 100000000 "$FEE_BELL"
h_bell=$DEPLOY_HEIGHT
if [ "$QUESTDEMO" = 1 ]; then deploy "questdemo/$VERSION" 20000000 "$FEE_Q"; fi

echo
echo "Done. bell/$VERSION is on $CHAIN: $WEB/r/$addr/bell/$VERSION"
echo "Deploy height: ${h_bell:-see above}"
echo
if [ "$NETWORK" = mainnet ]; then
  echo "Add these two lines at the top of your DoraHacks build's Details:"
  echo "   Mainnet deployment link: $WEB/r/$addr/bell/$VERSION"
  echo "   Mainnet realm or package path: $NS/bell/$VERSION"
  echo
fi
echo "On the server, point the relay at it:"
echo "   cd /root/bellcote/relay && git pull"
echo "   sed -i 's#^BELLCOTE_PKG=.*#BELLCOTE_PKG=$NS/bell/$VERSION#' .env"
echo "   grep -q '^NETWORK=' .env && sed -i 's/^NETWORK=.*/NETWORK=$NETWORK/' .env || echo NETWORK=$NETWORK >> .env"
echo "   grep -q '^START_HEIGHT=' .env && sed -i 's/^START_HEIGHT=.*/START_HEIGHT=${h_bell:-HEIGHT}/' .env || echo START_HEIGHT=${h_bell:-HEIGHT} >> .env"
echo "   docker compose up -d --build && docker compose logs --tail 20"
echo
echo "Then tell Claude the deploy height (${h_bell:-see above}) to switch the site."
