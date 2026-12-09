# Browser tests

Playwright checks for the website (`docs/index.html`) and the signing page
(`docs/sign/`). The chain, indexer and Adena are mocked, so they run offline.

```sh
pip install playwright && playwright install chromium
(cd docs && python3 -m http.server 8766) &
python3 tests/browser/site_test.py   # Tower, Inbox, Builders on desktop and phone
python3 tests/browser/sign_test.py   # every signing action, Adena desktop and mobile
```
