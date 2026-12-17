// Reading Bellcote's realm, and building the links people sign. No keys, no
// writes: anything that changes the chain is a link the person opens and
// approves in Adena.
import { createHash } from "node:crypto";

export const NETWORKS = {
  mainnet: { id: "gnoland-1", rpc: "https://rpc.gno.land:443", web: "https://gno.land" },
  testnet: { id: "onyx-1", rpc: "https://rpc.onyx.testnets.gno.land:443", web: "https://onyx.testnets.gno.land" },
};
export const REALM = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4";
export const SIGN = "https://bellcote.vercel.app/sign/";

export const isAddress = (s) => /^g1[0-9a-z]{38}$/.test(String(s));
export const isPath = (s) => /^gno\.land\/[rp]\/[a-z0-9_.\/-]+$/.test(String(s)) && !/\/\.{1,2}(\/|$)/.test(s) && !String(s).includes("//");
const isWord = (s) => /^[A-Za-z0-9_]{1,64}$/.test(String(s));

export function network(name) {
  const n = NETWORKS[name || "mainnet"];
  if (!n) throw new Error("network must be mainnet or testnet");
  return n;
}

// qeval runs a read-only call on the bell realm through the node's RPC.
export async function qeval(expr, net = "mainnet", fetchFn = fetch) {
  const data = Buffer.from(REALM + "." + expr).toString("base64");
  const r = await fetchFn(network(net).rpc, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "abci_query", params: { path: "vm/qeval", data } }),
    signal: AbortSignal.timeout(15000),
  });
  const j = await r.json();
  const res = j && j.result && j.result.response && j.result.response.ResponseBase;
  if (!res || res.Error) throw new Error((res && res.Log) || "the chain didn't answer");
  return Buffer.from(res.Data || "", "base64").toString("utf8");
}

// unquote turns qeval's `("…" string)` into the JSON it carries.
export function unquote(out) {
  const m = String(out).match(/^\("([\s\S]*)" string\)/);
  if (!m) throw new Error("unexpected answer from the realm");
  return JSON.parse(JSON.parse('"' + m[1] + '"'));
}

export const stats = (net, f) => qeval("StatsJSON()", net, f).then(unquote);
export function inbox(address, net, f) {
  if (!isAddress(address)) throw new Error("address must be a g1… address");
  return qeval(`InboxJSON("${address}")`, net, f).then(unquote);
}
export function account(address, net, f) {
  if (!isAddress(address)) throw new Error("address must be a g1… address");
  return qeval(`AccountJSON("${address}")`, net, f).then(unquote);
}
export function sender(pkgPath, net, f) {
  if (!isPath(pkgPath)) throw new Error("pkgPath must be a path like gno.land/r/…");
  return qeval(`SenderJSON("${pkgPath}")`, net, f).then(unquote);
}

// watchFilter is the same rule as the signing page and the relay: a field on
// its own matches the watcher's address; field:value follows one value, and a
// value that won't fit (over 64 characters in all, or a "/") is stored as the
// first 32 hex digits of its SHA-256.
export function watchFilter(attr, value) {
  if (!attr) return "";
  if (!isWord(attr)) throw new Error("attr must be letters, digits and _");
  if (!value) return attr;
  const plain = attr + ":" + value;
  if (plain.length <= 64 && /^[A-Za-z0-9_.:-]+$/.test(value)) return plain;
  return attr + ":" + createHash("sha256").update(value).digest("hex").slice(0, 32);
}

function link(action, params, net) {
  const q = new URLSearchParams();
  if (net === "testnet") q.set("net", "onyx-1");
  q.set("action", action);
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== "") q.set(k, v);
  return SIGN + "?" + q.toString();
}

export function watchLink({ pkg, event, attr, value, network: net }) {
  if (!isPath(pkg)) throw new Error("pkg must be a path like gno.land/r/…");
  if (!isWord(event)) throw new Error("event must be letters, digits and _");
  watchFilter(attr, value); // validates
  return { link: link("watch", { pkg, event, attr, value }, net), stores: watchFilter(attr, value) };
}
export function allowLink({ realm, network: net }) {
  if (!/^gno\.land\/r\//.test(String(realm)) || !isPath(realm)) throw new Error("realm must be a path like gno.land/r/…");
  return { link: link("allow", { realm }, net) };
}
export function pokeLink({ to, message, network: net }) {
  if (!isAddress(to)) throw new Error("to must be a g1… address");
  const msg = String(message || "").trim();
  if (msg.length > 100 || /[\u0000-\u001f\u007f]/.test(msg)) throw new Error("message must be one line of up to 100 characters");
  return { link: link("poke", { to, msg }, net) };
}
