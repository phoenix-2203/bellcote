#!/usr/bin/env node
// Bellcote MCP server: lets an AI agent read a person's Bellcote inbox and
// watches on Gno.land, and hand them one-approval links to set up alerts.
// It never holds keys. Anything that changes the chain comes back as a link
// for the person to open and approve in Adena.
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import * as bc from "./bellcote.js";

const net = z.enum(["mainnet", "testnet"]).optional().describe("Gno.land mainnet (default) or the Onyx testnet");
const text = (v) => ({ content: [{ type: "text", text: typeof v === "string" ? v : JSON.stringify(v, null, 2) }] });
const safe = (fn) => async (args) => {
  try { return text(await fn(args)); } catch (e) { return { isError: true, content: [{ type: "text", text: String(e.message || e) }] }; }
};

const server = new McpServer({ name: "bellcote", version: "0.1.0" });

server.registerTool("bellcote_inbox", {
  title: "Read a Bellcote inbox",
  description: "Notices realms have sent to a Gno.land address through Bellcote, newest first, with read state.",
  inputSchema: { address: z.string().describe("g1… address"), network: net },
}, safe(({ address, network }) => bc.inbox(address, network)));

server.registerTool("bellcote_account", {
  title: "Read a Bellcote account",
  description: "An address's watches, allowed sender realms and linked chats count, as the bell realm stores them.",
  inputSchema: { address: z.string().describe("g1… address"), network: net },
}, safe(({ address, network }) => bc.account(address, network)));

server.registerTool("bellcote_stats", {
  title: "Bellcote stats",
  description: "Totals from the bell realm: notices posted and read, active watches, sending realms, users.",
  inputSchema: { network: net },
}, safe(({ network }) => bc.stats(network)));

server.registerTool("bellcote_sender", {
  title: "A sending realm's record",
  description: "How a realm that sends Bellcote notices behaves: sent, read, refused, and how many users allow it.",
  inputSchema: { pkgPath: z.string().describe("gno.land/r/… path of the sending realm"), network: net },
}, safe(({ pkgPath, network }) => bc.sender(pkgPath, network)));

server.registerTool("bellcote_watch_link", {
  title: "Link to set up an alert",
  description: "A signing-page link that adds one watch: alert me when <pkg> emits <event>. With attr only, it matches events whose attr is the person's address. With attr and value, it follows one value (one campaign, one fact). The person opens it and approves once in Adena.",
  inputSchema: {
    pkg: z.string().describe("Realm or package path, e.g. gno.land/r/nym-coogift777/coo"),
    event: z.string().describe("Event type as emitted, e.g. Claimed"),
    attr: z.string().optional().describe("Field to match, e.g. recipient"),
    value: z.string().optional().describe("Fixed value for that field; leave out to match the person's address"),
    network: net,
  },
}, safe((a) => bc.watchLink(a)));

server.registerTool("bellcote_allow_link", {
  title: "Link to let a realm send notices",
  description: "A signing-page link that lets one realm send the person Bellcote notices. Nothing reaches them until they allow it.",
  inputSchema: { realm: z.string().describe("gno.land/r/… path"), network: net },
}, safe((a) => bc.allowLink(a)));

server.registerTool("bellcote_poke_link", {
  title: "Link to poke a friend",
  description: "A signing-page link that pokes a Gno.land address with a short message through the Poke demo app.",
  inputSchema: { to: z.string().describe("g1… address"), message: z.string().optional(), network: net },
}, safe((a) => bc.pokeLink(a)));

await server.connect(new StdioServerTransport());
