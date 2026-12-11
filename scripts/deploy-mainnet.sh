#!/usr/bin/env bash
# Deploys Bellcote to Gno.land mainnet. Same as: NETWORK=mainnet scripts/deploy.sh
NETWORK=mainnet exec "$(dirname "$0")/deploy.sh" "$@"
