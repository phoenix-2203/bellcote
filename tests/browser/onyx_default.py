# The site's default network is mainnet now. These checks use Onyx data, so
# every page they open gets docs/config.js with live = "onyx-1". A link that
# names ?net= still picks its own chain, as on the real site.
import os
from playwright.sync_api import Browser, BrowserContext

CFG = os.path.join(os.path.dirname(__file__), "..", "..", "docs", "config.js")

def _serve(route):
    body = open(CFG).read().replace('const live = "gnoland-1"', 'const live = "onyx-1"')
    route.fulfill(body=body, content_type="application/javascript")

_ctx, _page = Browser.new_context, Browser.new_page

def _new_context(self, *a, **k):
    c = _ctx(self, *a, **k); c.route("**/config.js", _serve); return c

def _new_page(self, *a, **k):
    p = _page(self, *a, **k); p.route("**/config.js", _serve); return p

Browser.new_context, Browser.new_page = _new_context, _new_page
