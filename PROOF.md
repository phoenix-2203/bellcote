# Bellcote v2 on chain

Every successful call to `bell/v2` and `questdemo/v2` on Onyx (onyx-1), read back from the public indexer by `scripts/proof-report.py`. Storage figures are the chain's own storage-deposit events, not estimates: a positive number is a deposit, a negative one a refund.

**Whose wallets these are.** Every address in this file belongs to the Bellcote builder, used to test:

| Address | What it is |
| --- | --- |
| `g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5` | The deployer key (`bellcote`): owns the realms, posts quests |
| `g1xh3nhsgp2w5cm6y5hddqwjkhqme3sqdny8d6al` | A second test key (`tester`): claims quests and sends test payments |
| `g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04` | The builder's Adena browser wallet: tests linking with one approval |

None of them is an outside user. Use by other people is counted separately.

What the rows show, as of 10 Dec 2026:

- A realm (`questdemo/v2`) posted two notices through `bell/v2`. The first notice to a user cost 595 bytes, the second 228 bytes.
- `Ack`, `AckAll`, `Dismiss` and `ClearRead` all ran. Dismissing a notice refunded 233 bytes, and clearing the read one refunded 197 bytes.
- A watch on the shared package `gno.land/p/nt/grc20/v0` caught a real wugnot payment (`Transfer`) to the watcher, which the relay turned into an alert.

| Block | Call | Caller | Events | Storage | Tx |
|---|---|---|---|---|---|
| 1752477 | `bell.LinkChannel(f1e70be5a70e…)` | g1qzj82w…r9x04 | ChannelLinkRequested | +2247 B (224700 ugnot) | `4b82975c65b4c2b0…` |
| 1753235 | `bell.Allow(questdemo/v2)` | g1vnnne2…a2cp5 | SenderAllowed | +7035 B (703500 ugnot) | `bd02f043e73c5245…` |
| 1753244 | `questdemo.PostQuest(Design the Bellcote demo poster)` | g1vnnne2…a2cp5 | – | +2131 B (213100 ugnot) | `4cab8cc6db59f4fd…` |
| 1753282 | `bell.LinkChannel(f3dc8ad61860…)` | g1vnnne2…a2cp5 | ChannelLinkRequested | +118 B (11800 ugnot) | `8407d179aaeaf2ab…` |
| 1753305 | `bell.LinkChannel(18798d6ae449…)` | g1vnnne2…a2cp5 | ChannelLinkRequested | – | `0669cf2aab980979…` |
| 1753312 | `questdemo.Claim(1)` | g1xh3nhs…8d6al | Notice | +595 B (59500 ugnot)<br>+122 B (12200 ugnot) | `d5f25da464a91182…` |
| 1753951 | `bell.Ack(1)` | g1vnnne2…a2cp5 | NoticeRead | +10 B (1000 ugnot) | `ff040f0750dfe62a…` |
| 1753955 | `bell.AddWatch(gno.land/p/nt/grc20/v0, Transfer, to)` | g1vnnne2…a2cp5 | WatchAdded | +1004 B (100400 ugnot) | `a0b83dbef52543f4…` |
| 1753958 | `questdemo.PostQuest(Record the Bellcote demo)` | g1vnnne2…a2cp5 | – | +3069 B (306900 ugnot) | `a669a8e45bef63be…` |
| 1753964 | `questdemo.Claim(2)` | g1xh3nhs…8d6al | Notice | +228 B (22800 ugnot)<br>+94 B (9400 ugnot) | `efc9628b1397ccef…` |
| 1753968 | `bell.AckAll()` | g1vnnne2…a2cp5 | NoticeRead | +5 B (500 ugnot) | `a7cf46ed02566665…` |
| 1753976 | `bell.Dismiss(1)` | g1vnnne2…a2cp5 | NoticeDismissed | −233 B (refund 23300 ugnot) | `ea18a1f68bba2869…` |
| 1753980 | `bell.ClearRead()` | g1vnnne2…a2cp5 | NoticesCleared | −197 B (refund 19700 ugnot) | `2e6328ea08bd7cd0…` |
| 1753986 | `wugnot.Transfer(g1vnnne2…a2cp5, 1000)` | g1xh3nhs…8d6al | Transfer | −6 B (refund 600 ugnot) | `38c4fe4beed2f578…` |

Full hashes (hex), in the same order:

- 1752477 `4b82975c65b4c2b01bfd4dc906af2421349cf342f3ab8c0bd2dec05f484e7186` LinkChannel
- 1753235 `bd02f043e73c5245b7164d37e8f834b87290424e0ec5fb29b168dc14b03d8559` Allow
- 1753244 `4cab8cc6db59f4fdb8895a424750b86c3306f6c29a5ca3dc13b36038539fa042` PostQuest
- 1753282 `8407d179aaeaf2ab38ad786422bedb1915495ca5f347b08df5b7202691fc8029` LinkChannel
- 1753305 `0669cf2aab9809790dab8d1de03d65e20620aa6caf12e40bb4862b0a24fcc41c` LinkChannel
- 1753312 `d5f25da464a911826e5c4e8fd9a07af7af05fb789f386fd990c21706cf68b538` Claim
- 1753951 `ff040f0750dfe62a0432efaa4dbebe37a5c2bd2a3537aaa905f50e323d6abc30` Ack
- 1753955 `a0b83dbef52543f4c0a36ca25cf90e649824f3855d81177049cae046becd107c` AddWatch
- 1753958 `a669a8e45bef63be59cd0410cd67d024c696b05bd0cce7d0729a0a26e31d86c0` PostQuest
- 1753964 `efc9628b1397ccefe0c626f8aa3e61a64861f278c234dd522ae77a4964d7a739` Claim
- 1753968 `a7cf46ed02566665d18167946e5e147f3c7e14f4539fbd87c291274ee0f6b628` AckAll
- 1753976 `ea18a1f68bba2869d0befb3d540057b4f7087664db2247e9072c3e5dd53d3765` Dismiss
- 1753980 `2e6328ea08bd7cd0c4e665cb4776a0833f63b87cbf31ea7ee6d7a3e02216d22a` ClearRead
- 1753986 `38c4fe4beed2f5782cbdd5538cec986070c650054776b135179a1fb90ef1c724` Transfer
