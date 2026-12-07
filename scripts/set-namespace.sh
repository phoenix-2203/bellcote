#!/usr/bin/env sh
# Rewrite the package namespace before deploying.
#
# Username namespaces are not live on Onyx yet, so Bellcote deploys under the
# deployer's address: gno.land/r/<g1-address>/bell/v0. Run this from the repo
# root with your address, then deploy. It works from whatever namespace the
# code currently uses.
#
#   ./scripts/set-namespace.sh g1yourwalletaddress
set -eu

if [ $# -ne 1 ]; then
  echo "usage: $0 <g1-address>" >&2
  exit 1
fi
case "$1" in
  g1*) ;;
  *) echo "expected a g1... address" >&2; exit 1 ;;
esac

new="$1"
# Current namespace, read from the bell realm's module path.
old=$(sed -n 's#^module = "gno.land/r/\([^/]*\)/bell/v0"#\1#p' realm/bell/v0/gnomod.toml)
if [ -z "$old" ]; then
  echo "could not read the current namespace from realm/bell/v0/gnomod.toml" >&2
  exit 1
fi
if [ "$old" = "$new" ]; then
  echo "Namespace is already gno.land/r/${new}/"
  exit 0
fi

grep -rl --include='*.gno' --include='*.toml' --include='*.md' "r/${old}/" realm README.md \
  | while read -r f; do
      sed -i.bak "s#r/${old}/#r/${new}/#g" "$f" && rm -f "$f.bak"
    done
echo "Namespace set to gno.land/r/${new}/ (was ${old})"
