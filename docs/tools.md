# Tools

25 tools across read, discovery, admin, indexer, and write categories. All tools except `gno_connect` and `gno_profile_add` accept a `profile` parameter that selects which profile (chain) to target; when omitted, the server applies the default profile (discovered local node, else `testnet`).

Chain-returned bytes are untrusted: the inline-text read/indexer tools (including `gno_render`) wrap their output in an `<untrusted_content>` envelope, and `gno_read` delivers content as an MCP resource (see `docs/security.md` §4).

## Read-only (chain)

These tools require no config — the built-in `local`, `testnet` and `mainnet` profiles are available by default.

### `gno_render`

- **Args:** `realm` (required), `path?` (subpath), `profile?`
- **Returns:** rendered markdown from the realm's `Render()` function, wrapped in an `<untrusted_content>` envelope (realm markdown is the highest-injection-risk content in the system).
- Output is truncated at ~4 KB. When truncated, a hint points at the canonical gnoweb URL or suggests fetching a narrower subpath.
- On a chain running the inert code-submission policy, a package that was deployed but not yet enabled answers every read like a path never deployed; the tool then fails with `package_parked`, carrying the chain's reason and the recovery, instead of the chain's bare not-found.

### `gno_read`

- **Args:** `path` (required), `file?`, `symbols?[]`, `full?`, `profile?`
- **Returns:** package source at three depths, as an MCP resource (EmbeddedResource trust posture; not textually wrapped):
  - **Default (no `symbols`/`full`):** a structural **outline** — per-file txtar with exported signatures + docs, unexported signatures, imports, and byte counts; bodies elided. Server-rendered from the AST, with embedded envelope tags neutralized.
  - **`symbols` (e.g. `["Transfer", "Counter.Inc"]`):** the verbatim source of those declarations with docs, plus a best-effort `// deps:` header (same-package references and imports used; unresolved method calls are counted and flagged inline). Misses are reported with the available names.
  - **`full=true`:** raw source — one whole file (with `file`) or the whole package as txtar.
- Budget: whole-package raw (`full` without `file`) truncates at ~4 KB; everything else — the outline (bounded by construction: bodies elided), `symbols`, `full` + `file` — gets ~64 KB, a higher ceiling sized for real reads, not a bypass.
- The outline and dep headers are **navigation, not evidence**: names and docs are realm-authored claims. Audit-grade review reads whole files.
- On a chain running the inert code-submission policy, a package that was deployed but not yet enabled answers every read like a path never deployed; the tool then fails with `package_parked`, carrying the chain's reason and the recovery, instead of the chain's bare not-found.

### `gno_eval`

- **Args:** `path` (required), `expr` (required), `profile?`
- **Returns:** the typed result of evaluating a Gno expression within a package, wrapped in an `<untrusted_content>` envelope.
- On a chain running the inert code-submission policy, a package that was deployed but not yet enabled answers every read like a path never deployed; the tool then fails with `package_parked`, carrying the chain's reason and the recovery, instead of the chain's bare not-found.

### `gno_packages`

- **Args:** `path` (required — a prefix like `gno.land/r/demo/`, or `@namespace`), `limit?`, `profile?`
- **Returns:** newline-separated package paths deployed under the path (`vm/qpaths`, chain-native, no indexer required), wrapped in an `<untrusted_content>` envelope.

### `gno_account`

- **Args:** `address` (required — bech32 `g1…`), `profile?`
- **Returns:** balance, sequence (nonce), and account number for any address (`auth/accounts`), wrapped in an `<untrusted_content>` envelope plus structured fields. An address with no on-chain record reports `exists:false` — a normal answer (never funded or used), not an error.

### `gno_status`

- **Args:** `profile?`
- **Returns:** the profile's declared chain-id and RPC URL plus the node's live chain-id, latest block height, and block time (RPC `/status`). Flags a mismatch (`chain_id_mismatch: true`) when the node reports a different chain-id than the profile declares. If the node is unreachable, config info is still returned with a `height_error` instead of a tool failure.

### `gno_profile_list`

- **Args:** none
- **Returns:** the catalog of loaded profiles — per profile: name, chain-id, kind (`local` | `testnet` | `read-only`), a `sunset` flag (retiring testnet — still fully writable; prefer the current testnet for new work), and the configured endpoints (RPC, gnoweb, tx-indexer, faucet). Plain config, never dialed — use `gno_status` for liveness. This is how an agent maps a chain the user names ("on onyx", "on mainnet") to the profile to pass to other tools.

## Read-only (discovery)

### `gno_connect`

- **Args:** `gnoweb_url` (required), `name?` (suggested profile name, default derived from chain-id)
- **Returns:** both follow-up paths — `gno_profile_add` arguments for in-session use, and the exact `gnomcp profile add` command the user runs to persist the chain.
- Reads gnoconnect meta-tags from the gnoweb page at `gnoweb_url` and derives the `--rpc` and `--chain-id` arguments. **Never mutates config itself.**

## Admin

### `gno_profile_add`

- **Args:** `name` (required), then exactly one form: `rpc_url` + `chain_id` (explicit), or `gnoweb_url` (discovery). Optional: `tx_indexer_url`, `faucet_service_url`, `faucet_url`.
- **Returns:** confirmation plus the `gnomcp profile add` command to persist the profile.
- Adds a profile **in-memory only** — it disappears on restart and never touches `profiles.toml`. Init-time profiles cannot be overridden; re-adding a dynamically added name replaces it. Any format-safe chain-id is accepted; `dev` and known-testnet chain-ids (`test*`, `onyx-*`) are added read/write, everything else read-only. The node is dialed to confirm it reports the declared chain-id (gnoweb meta-tags are a hint, not truth; a non-loopback gnoweb advertising a loopback RPC is rejected). No `master-address` field: dynamic profiles support reads and agent-key writes only — sessions require a persisted profile. After a successful add the tool set is re-published (`tools/list_changed`), which can summon gated tools (faucet, indexer) mid-session.

## Read-only (indexer)

Both tools are only registered when at least one profile has a `tx-indexer-url` set.

### `gno_history`

- **Args:** `realm` (required), `profile?`
- **Returns:** full deploy and transaction log for a realm, wrapped in an `<untrusted_content>` envelope. A failed transaction is marked `status=failed` with the chain's error.

### `gno_activity`

- **Args:** `realm` (required), `since?`, `until?`, `profile?`
- **Returns:** MsgCall and MsgRun events for a realm, with optional RFC3339 time bounds, wrapped in an `<untrusted_content>` envelope. A failed call is marked `status=failed` with the chain's error.
- Time bounds are pending indexer support: the current tx-indexer schema exposes no block time on transactions, so passing `since`/`until` returns an error; without bounds the call returns the full MsgCall/MsgRun log.

## Write tools — agent identity or session

gnomcp signs writes with one of two identities, chosen per call via the `identity` arg (`"agent"` | `"session"`):

- **Agent identity (default on local and testnet).** Local profiles sign with the built-in **test1** key directly — no session needed. Testnet profiles sign with a key generated and persisted by `gno_key_generate`; run that once and fund the address before making writes.
- **Session (opt-in, WIP — use with caution).** The agent acts *as the user* through a chain-bound session; authorize one with `gno_session_propose` first. Pass `identity=session` to choose this path on any profile with a `master-address`. The session path is young and will be reworked — keep `allow_paths` tight and `spend_limit` low.

Every write result names the signer (`Signed by: agent test1 (g1…)` or `Signed by: session g1… on behalf of master g1…`) and the structured output carries `identity` + `signer_address`.

Registration: every allowed chain (local dev or testnet) has an agent key path, so `gno_call`, `gno_run`, `gno_addpkg`, `gno_cla_info`, `gno_cla_sign`, `gno_key_send`, `gno_key_address`, `gno_key_list`, `gno_key_generate`, and `gno_key_delete` always register. `gno_faucet_fund` appears when a testnet profile exists (including one added mid-session via `gno_profile_add`).

A profile can hold several named agent keys (up to `GNOMCP_AGENT_MAX_KEYS`, default 5), so the agent can fund secondary accounts and exercise realms involving multiple addresses. The write and key tools take an optional `key` arg (default `"default"`) selecting which key to act with; `gno_key_list` enumerates them. `key` applies to `identity=agent` only and is rejected with `identity=session`.

### `gno_session_propose`

- **Args:** `profile` (required), `allow_paths?[]`, `allow_run?`, `spend_limit?`, `expires_in?`, `master_address?`
- **Returns:** a paste-ready `gnokey maketx session create` command the user runs to authorize a chain-bound session.
- Generates an ephemeral ed25519 keypair locally. The user's `gnokey` signs the session; gnomcp never sees the user's key. At least one of `allow_paths` (non-empty) or `allow_run=true` must be requested.
- The chain counts each write's **full offered gas fee** against the session spend limit, so the proposal is fee-aware: gnomcp queries the live gas price first; a `spend_limit` (or profile default) below one write's fee is rejected with the minimum to use; when omitted, the limit defaults to ~10 writes at the live fee (clamped to the per-chain cap); the emitted command carries the live `--gas-fee`; and the result spells out the per-write cost math in the text AND as structured fields (`per_write_fee_ugnot`, `writes_budget`, `writes_budget_note`) so structured-output clients see it too. The math is priced at the floor gas limit — a light-write upper bound: writes heavy enough to right-size above the floor cost proportionally more, a write that stores new state also draws the storage deposit it locks from the limit, and every write is re-checked against the remaining limit before broadcast.
- On a writable profile with no configured `master-address`, pass `master_address` — the user's PUBLIC g1… address — so the session can act as them, with no `profiles.toml` edit. It is public data, never a private key or seed phrase; seed-phrase-shaped input is rejected without being echoed.

### `gno_session_revoke`

- **Args:** `profile` (required), `session_address` (required)
- **Returns:** a paste-ready `gnokey maketx session revoke` command the user runs to revoke a managed session. Use `gno_auth_status` to list session addresses. The command carries the live `--gas-fee`; if the gas-price query fails, it falls back to the floor with a note rather than blocking revocation.

### `gno_auth_status`

- **Args:** `profile?`
- **Returns:** narrative view of all gnomcp-managed sessions for a profile — address, scope, expiry, and live on-chain confirmation status.

### `gno_call`

- **Args:** `profile` (required), `realm` (required), `func` (required), `args?[]`, `send?`, `simulate?`, `identity?`, `key?`
- **Returns:** broadcast (or `simulate`) result, prefixed with the signing identity.
- Default identity: **agent** (test1 on local, generated key on testnet). Pass `identity=session` to act as the user instead.
- `send` attaches coins to the call (e.g. `"1000000ugnot"`) for payable functions that read `std.OriginSend()`; under a session, the chain enforces the session spend limit against it.
- A call into a parked package (deployed on an inert chain, not yet enabled) fails with `package_parked` rather than the chain's opaque internal error.

### `gno_run`

- **Args:** `profile` (required), `code` (required), `max_send?`, `simulate?`, `identity?`, `key?`
- **Returns:** broadcast (or `simulate`) result, prefixed with the signing identity.
- Default identity: **agent**; pass `identity=session` to act as the user.
- `max_send` caps the coins the script may send out of the signer's account (the agent's, or the session master's): set it to the exact amount the script transfers, e.g. `"5ugnot"`. From gno v1.8.0 a run without it can send none: a banker transfer out of the caller fails with `run sends more coins than its max send allows`. A chain before v1.8.0 has no such cap and refuses a tx that sets it. Under `identity=session`, the full `max_send` counts against the session spend limit. A malformed amount fails with `invalid_max_send` before anything is signed.
- A chain may accept `MsgRun` only from the addresses in its `run_submitters` param (onyx does). gnomcp reads the param first and refuses a caller not on the list — the agent key, or a session's master — with `run_not_allowed`, before anything is signed.

### `gno_addpkg`

- **Args:** `profile` (required), `deploy_path` (required), `files[]` (required — each `{name, body}`), `simulate?`, `key?`
- **Returns:** deploy (or `simulate`) result, prefixed with the signing identity.
- Deploys a package/realm via `vm/MsgAddPackage`, signed by the agent key (local: test1, testnet: generated key). A `gnomod.toml` is generated automatically if omitted.
- `deploy_path` accepts a full package path, or a **short name** (no `/`) that expands to the agent's own-address namespace `gno.land/r/<agent-address>/<name>` — always authorized, no registration, gnoweb-safe (no hyphens). A short name cannot be combined with a caller-supplied `gnomod.toml` (its module line cannot be rewritten); pass the full path in that case.
- Every broadcast deploy reports `package_status`, and the deployed code is callable only when it is `live`. A simulation reports none.
- The tool reads the chain's code-submission policy before signing. On a chain running `inert` (onyx), the deploy parks until the chain's package approver enables it, so after the broadcast the tool polls `vm/qpkgmeta_json` for up to 30s and reports one of:
  - `live` — enabled; the result reads as an ordinary success, with the gnoweb link when the profile has a gnoweb host.
  - `inert` — still parked: the headline says PARKED, the chain's reason arrives in an `<untrusted_content kind="package_reason">` envelope (raw in `package_reason`), and the text carries the recovery. No gnoweb link.
  - `redeploy_parked` — a redeploy parked over a live private realm: reads and calls still reach the previous version, and the result says so.
  - `unknown` — the chain reported the package as neither live nor parked, or never answered; never reported as live.
  The result also carries `code_submission_policy`, which describes the chain, not the package. For `inert`, `redeploy_parked` and `unknown`, `next_steps` repeats the recovery the text carries, for clients that hand the model the structured content alone. Any other chain parks nothing: no status is polled, and a deploy that lands reports `live`.
- A simulation on an inert chain does not type-check the code (the chain parks without checking it); the result says so, in the text and in `next_steps`.

### `gno_cla_info`

- **Args:** `profile` (required)
- **Returns:** the chain's CLA state from `gno.land/r/sys/cla` — whether enforcement is enabled, the current required hash, and the agreement document URL (a disabled chain returns `enabled=false`: nothing to sign). Read-only; signs nothing.
- The read-side companion of `gno_cla_sign`: the URL is meant for **the user** to review before the agreement is signed on their behalf. The inline document URL is realm-authored and arrives inside the untrusted envelope.

### `gno_cla_sign`

- **Args:** `profile` (required), `hash` (required — from `gno_cla_info`), `key?`
- **Returns:** the broadcast result of `gno.land/r/sys/cla.Sign(hash)`, signed by the agent key, with the signing identity named.
- Use when a deploy fails with `cla_unsigned` (the error's hint walks the flow) and **after the user has seen and confirmed the agreement URL** from `gno_cla_info`. Does not fetch the hash and does not sign as the user/session.

### `gno_key_address`

- **Args:** `profile?`, `key?`
- **Returns:** the agent's own account address for a local or testnet profile — read-only, no transaction. Use it to fund or inspect the agent account. Local returns test1; testnet returns the address of the named key (default `"default"`). Does NOT enumerate keys — use `gno_key_list`.

### `gno_key_list`

- **Args:** `profile?`
- **Returns:** the profile's agent keys as an array of `{name, address}` (read-only). Use it to rediscover keys generated in earlier sessions before selecting one with the `key` arg. Local profiles report a single `"default"` (test1); an empty list means none generated yet. A key whose file is unreadable is flagged rather than hidden.

### `gno_key_generate`

- **Args:** `profile` (required — testnet profiles only), `key?`
- **Returns:** the generated bech32 g1… address for a testnet agent key. Persists the key under `key` (default `"default"`). Purely additive: refuses to overwrite an existing name, and refuses past the per-profile cap (`GNOMCP_AGENT_MAX_KEYS`). To replace a key, `gno_key_delete` it first, then generate again.

### `gno_key_delete`

- **Args:** `profile` (required — testnet only), `key` (required), `sweep_to?`, `force?`
- **Returns:** confirmation naming the deleted address (with `swept_ugnot`/`swept_to` when funds were recovered, or `abandoned_balance_ugnot` when a funded key was force-deleted). **Irreversible** — any ugnot left on the address becomes unreachable. The `key` arg is required (no default), so a key can't be deleted by omission. Use to free a slot at the cap, or to replace a key (delete, then `gno_key_generate`).
- Refuses by default if the key still holds ugnot (`key_has_funds`). To remove a funded key safely, pass **`sweep_to=<another key name>`** — it atomically moves the full live balance (minus the gas fee) to that key, then deletes, so nothing is stranded by stale bookkeeping (a balance at or below the gas fee is left behind). Pass `force=true` instead to delete and permanently abandon the funds.

### `gno_key_send`

- **Args:** `profile` (required — testnet only), `to` (required — destination key name), `amount` (required — ugnot, whole number), `from?` (source key name, default `"default"`)
- **Returns:** the from/to addresses, the amount, and the tx hash. Transfers ugnot **between two of the agent's own keys** in the same profile (`bank.MsgSend`). `to`/`from` are key NAMES, not addresses — there is no path to an arbitrary external address. Use to seed a secondary key from the main funded key. Does NOT call realm functions (use `gno_call` with `send=`).

### `gno_faucet_fund`

- **Args:** `profile?` (testnet only), `key?`
- **Returns:** the outcome of requesting a testnet grant for the named agent key — an automatic service grant (tx hash), a faucet link, or manual instructions, depending on the profile's faucet config. Use after `gno_key_generate` when the agent account is unfunded. On a faucet `500`, `502` or `504`, or no answer before the client timeout, the tool polls the balance for up to 60s, since the grant may have landed. A funded key is reported funded. Otherwise the error tells the agent to read the balance with `gno_account` before calling again.
