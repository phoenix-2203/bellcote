# Bellcote v2 on chain

Every successful call to `bell/v2` and `questdemo/v2` on Onyx (onyx-1), read back from the public indexer by `scripts/proof-report.py`. Storage figures are the chain's own storage-deposit events, not estimates: a positive number is a deposit, a negative one a refund.

| Block | Call | Caller | Events | Storage | Tx |
|---|---|---|---|---|---|
| 1752477 | `bell.LinkChannel(f1e70be5a70e…)` | g1qzj82w…r9x04 | ChannelLinkRequested | +2247 B (224700 ugnot) | `4b82975c65b4c2b0…` |
| 1753235 | `bell.Allow(questdemo/v2)` | g1vnnne2…a2cp5 | SenderAllowed | +7035 B (703500 ugnot) | `bd02f043e73c5245…` |
| 1753244 | `questdemo.PostQuest(Design the Bellcote demo poster)` | g1vnnne2…a2cp5 | – | +2131 B (213100 ugnot) | `4cab8cc6db59f4fd…` |
| 1753282 | `bell.LinkChannel(f3dc8ad61860…)` | g1vnnne2…a2cp5 | ChannelLinkRequested | +118 B (11800 ugnot) | `8407d179aaeaf2ab…` |
| 1753305 | `bell.LinkChannel(18798d6ae449…)` | g1vnnne2…a2cp5 | ChannelLinkRequested | – | `0669cf2aab980979…` |
| 1753312 | `questdemo.Claim(1)` | g1xh3nhs…8d6al | Notice | +595 B (59500 ugnot)<br>+122 B (12200 ugnot) | `d5f25da464a91182…` |

Full hashes (hex), in the same order:

- 1752477 `4b82975c65b4c2b01bfd4dc906af2421349cf342f3ab8c0bd2dec05f484e7186` LinkChannel
- 1753235 `bd02f043e73c5245b7164d37e8f834b87290424e0ec5fb29b168dc14b03d8559` Allow
- 1753244 `4cab8cc6db59f4fdb8895a424750b86c3306f6c29a5ca3dc13b36038539fa042` PostQuest
- 1753282 `8407d179aaeaf2ab38ad786422bedb1915495ca5f347b08df5b7202691fc8029` LinkChannel
- 1753305 `0669cf2aab9809790dab8d1de03d65e20620aa6caf12e40bb4862b0a24fcc41c` LinkChannel
- 1753312 `d5f25da464a911826e5c4e8fd9a07af7af05fb789f386fd990c21706cf68b538` Claim
