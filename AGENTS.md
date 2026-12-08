# AGENTS.md

Notes for coding agents working on this repository. Everything here was measured against the live API, not inferred. Read it before touching signing, an action, or a response struct.

## Commands

```
make install-tools   # easyjson, goimports, golines, golangci-lint, gosec at the versions pinned in the Makefile
make generate        # regenerate *_easyjson.go; never edit those files by hand
make fmt             # gofmt + goimports + golines
make lint            # golangci-lint v2, must report 0 issues
make test            # unit tests, examples excluded
make verify-live     # sends every signed action, Info request and subscription to mainnet (network, no secrets)
make sweep-live      # decodes mainnet payloads of many accounts and lists dropped keys (network, slow)
```

CI runs exactly these targets and fails on any diff after `make fmt` or `make generate`. `go test ./...` fails in `./examples`: that package needs a real private key. Use `make test`.

If `go generate` fails because a stale `*_easyjson.go` no longer compiles, delete that generated file and run it again. A struct that holds a generic type (`Tuple2`) needs `//easyjson:skip`.

## Quality gate, mandatory for every pull request

`make test` and `make lint` passing is not enough. A pull request is reviewed only when its description carries the receipt of the three skills below, run on its head commit with a clean tree. This holds for people and for agents.

```
.claude/skills/hl-invariants/run.sh --check       # panics in library code, keys built by hand, subscriptions without a delivery test, golden rows with a hex input written by hand, README blocks that do not vet
.claude/skills/hl-tests-coverage/run.sh --check   # exported functions no unit test runs, Exchange actions without a golden row
.claude/skills/hl-tests-quality/run.sh --check    # breaks the code one line at a time and requires a test to fail (about ten minutes)
scripts/pr-receipt.sh                             # prints the receipt block, or says which receipt is missing
```

The order of work:

1. Commit everything. A receipt of a tree with uncommitted changes is refused.
2. Run the three skills. Each prints a report with one finding per line, exits 1 when it has findings, and writes `.claude/receipts/<sha>/<skill>.json`.
3. Fix every finding with its own commit, then go back to step 1. Never silence a check, delete a test or lower a check to get to zero. If a finding is wrong, fix the check in the skill and say so in the pull request.
4. Run `scripts/pr-receipt.sh` and paste its output, unchanged, at the end of the pull request description. It prints nothing to paste until the three receipts exist for `HEAD` with zero findings.
5. After any new commit the receipt is stale: repeat from step 1 and replace the block.

Never write the receipt block by hand. It is produced by the scripts from what they ran.

The reviewer runs `.claude/skills/hl-pr-intake/run.sh --check <pr>`, which reports a description without the receipt of the head commit, and `--prove <pr>`, which runs the tests of the pull request without its change. The receipt is the word of the author: the reviewer runs the skills again on the head commit before merging.

When a new class of bug ships, add a check for it to the matching skill.

## The two signing schemes

Every exchange action belongs to exactly one.

**L1 action.** The action is msgpack-encoded, hashed with nonce, vault and `expiresAfter`, and signed through a phantom `Agent` EIP-712 struct. The server rebuilds the msgpack from its own struct, so three things must match byte for byte: field order, field type (int vs float vs string), and whether an optional field is absent or present as nil.

**User-signed action.** Direct EIP-712 with primary type `HyperliquidTransaction:<Name>`. Field order comes from the type list, so the JSON order does not matter.

Rules that follow:

- An L1 action is a struct in `actions.go` with `msgpack` and `json` tags in the API's field order. Never a `map[string]any`: Go randomises map iteration, so a map with two or more keys produces a different hash on each run. Measured: 1245 correct hashes out of 2000 for a 4-key map; 0 of 50 for two nested 3-key maps. `TestNoMapL1Actions` fails the build if a map reaches `signL1Action`.
- Structs encode in declared order and are deterministic. The historical "non-deterministic signature" bugs in this repo were all maps.
- A wrong field type gives HTTP 422 `Failed to deserialize the JSON body`. A wrong order or a nil-vs-absent mismatch gives a response naming an address that is not yours.
- Amounts in user-signed actions go through `floatToWire`, never `fmt.Sprintf("%.6f")`. USD integers go through `floatToUsdInt` (rounds, errors if lossy).
- `usdClassTransfer`, `sendAsset` and `agentSendAsset` are posted with `vaultAddress: null` even when a vault is configured.
- Always sign through `e.signL1Action` / `e.signUserSignedAction` so an injected signer is honoured. Do not call `SignL1Action(e.privateKey, ...)` from a method.
- The server rebuilds an L1 action with every address and the cloid in lower case, so a method lower-cases them before signing. An upper or checksum case value gives a response naming an address that is not yours. User-signed actions and token ids are hashed as typed. `goldenOther` and `goldenCloid` carry no hex letters and cannot catch this: a golden row takes every address, token and cloid from `goldenInputs`, `TestGoldenHexCase` requires every L1 method to post the same bytes for both cases, and `TestLive` sends every row in lower and in upper case.
- Tagged-union actions (`spotDeploy`, `perpDeploy`, `CSignerAction`, `CValidatorAction`, `userOutcome`) carry `type` plus exactly one variant key. Some variants have a nil value (`"unjailSelf": null`) that must be encoded, not omitted.

## How to prove an action is right

Three layers, all required for a new or changed action.

1. **Vector from the Python SDK.** Add a case to `scripts/golden.py` (the SDK is pinned in `scripts/requirements-golden.txt`), run it to write `testdata/golden/<name>.json`, and add a row to `golden_test.go`. The row calls the Go method against a local server and compares the posted action and the signature with the vector. When the SDK has no method for the action, build the dict in the order the docs give and sign it with the SDK's `sign_l1_action`.
2. **Mainnet.** `TestLive` (build tag `live`) runs every golden row against mainnet with a key generated in the test. No funds are needed. The server answers `User or API Wallet 0x... does not exist` or `Must deposit before performing actions. User: 0x...`; when that address is the test key's address the server deserialised the action and recovered the right signer. A different address means the hash is wrong. HTTP 422 means the shape is wrong.
3. **`make verify-live` before review.**

What that check does not prove: that the action succeeds for a funded account. `multiSig` is rejected with `Invalid multi-sig outer signer` before the signature is checked, so only its vector proves the signature.

The same target runs three more tests against mainnet. `TestLiveInfo` calls every Info method and `TestLiveWsSubscriptions` opens every subscription; both fail when a method has no row. An Info row must answer with data, so each one asks for a public account that has it. A subscription that may stay silent says why. `TestLiveAccount` needs `HL_PRIVATE_KEY` (an API wallet) and `HL_WALLET_ADDRESS` (its account) and is skipped without them. It places post-only sells far above the market, queries, modifies and cancels them, and cancels only the orders it placed. It sends nothing that moves funds. It also sends actions the account cannot perform (sub-account, vault, validator, deploy, referrer) and requires mainnet to refuse each one. The success of an action that moves funds, and of every user-signed action, is not tested: the first would spend real money and the second needs the key of the account, not of an API wallet.

## Responses

- A failed action is `{"status":"err","response":"<message>"}`. `actionError` turns that into a Go error; every method in `exchange_others.go` calls it (or `actionResponse`) before unmarshalling. There is no `error` or `txHash` field in the API.
- New exchange methods return the raw `response` JSON via `actionResponse`. Success payloads cannot be observed without a funded account, so do not invent typed results.
- Every Info and websocket response struct has a captured payload in `testdata/live/` and a test that calls `assertKeysCovered`, which fails listing each JSON key the struct drops. Capture with `scripts/capture.py info '<body>' <out>` or `scripts/capture.py ws '<subscription>' <out> [seconds]`. Trim fixtures but keep every key path.
- A field with `omitempty` that the API sends as null or empty is lost on a round trip and fails that test. Drop the `omitempty`.
- An empty list from the API proves nothing about the struct. Find a public address that has data (users in `recentTrades`, child vaults of HLP `0xdfc24b077bc1425ad1dea75bcb6f8158e10df303`).
- One payload proves nothing about the fields only some rows carry. `liquidation` on fills, `reduceOnly` on open orders and the portfolio margin fields of spot balances were all missed with a fixture test that passed. Run `make sweep-live` after touching a response struct: `scripts/sweep.py` captures every Info request and user websocket channel for many accounts and `TestSweep` (build tag `sweep`) fails on each dropped key. Then add a row that carries the new key to the fixture, so the regular tests keep it.
- A new Info request or websocket channel needs a row in `sweepTargets` and a request in `scripts/sweep.py`.
- Exchange responses that carry data: `order` and `batchModify` (statuses), `cancel` and `cancelByCloid` (statuses), `twapOrder`, `twapCancel`, `createVault` and `createSubAccount` (`response.data` is the new address). Every other action answers `{"type":"default"}`.
- An order status is an object (`resting`, `filled`, `error`) or the bare string `waitingForFill` / `waitingForTrigger`, which TP/SL groupings return.
- The single `modify` action answers `{"type":"default"}` without the new oid. `ModifyOrder` sends `batchModify` for that reason, as the Python SDK does.

## Sources of truth, in order

1. The live server (mainnet).
2. The Python SDK at the pinned commit.
3. The docs at https://hyperliquid.gitbook.io/hyperliquid-docs. They lag: some documented endpoints are gone and some live fields are undocumented.

Removed server-side and deleted from this repo, do not re-add: `perpDexClassTransfer`, `userDexAbstraction` (exchange and info), `agentEnableDexAbstraction`, websocket `webData2`.

## Known traps

- Spot `activeAssetCtx` messages arrive on channel `activeSpotAssetCtx`.
- A websocket key is built by one `key*` function in `ws_utils.go`, called by both the subscription payload and the message. Never build a key by hand in a `Key()` method: `openOrders`, `twapStates` and `webData3` shipped with callbacks that never ran because the two sides differed.
- The server lower-cases the user address in every message, so `keyUser` lower-cases it too. `allMids` messages of a builder dex carry `dex`; the ones of the default dex do not. `notification`, `orderUpdates` and `user` messages carry no user.
- `userToMultiSigSigners` returns an object `{authorizedUsers, threshold}` or null, not a list.
- `perpAnnotation` returns null for coins of the default dex; use a builder-dex coin to see the fields.
- `vaultDetails` rejects `"user": ""` with 422; omit the key.
- `authorizeAqav2Role` rejects unknown roles at deserialisation; `technical` is accepted.
- `createVault` and `agentSendAsset` carry their nonce inside the action; it must equal the signing nonce.
- `sendToEvmWithData` posts `data` as a `0x` hex string and signs the raw bytes.
- Python `json.dumps` adds spaces, Go does not. For string fields that embed JSON (`convertToMultiSigUser.signers`) the server accepts both, but vectors must be generated with compact separators.
- `outcomeMetaUpdates` and `notification` could not be captured live; their fixtures end in `_docs.json` and come from the docs.
- The `user` websocket channel was seen with `fills`, `twapHistory` and `twapSliceFills`. `funding`, `liquidation` and `nonUserCancel` come from the docs. To capture the twap events, subscribe to an account whose `twapHistory` shows a running TWAP.
- Third-party SDKs are not a source of truth: the TypeScript SDK lists `deployerFeeScale` on `perpDexs`, which mainnet does not send, and misses `assetToFundingClamp`, which it does. It sends `activateOutcomeDeployer` with `isDeactivate`, which testnet rejects with 422; the docs give `activate: {venueName}` / `deactivate: null`. Use it to find requests, then prove each one on the live server.
- Requests the TypeScript SDK lists and this repo leaves out: `liquidatable` answers 422; `vaultSummaries`, `validatorL1Votes` and `userBorrowLendInterest` only answered `[]`; `gossipPriorityAuctionStatus` is node-operator data. The HIP-4 `outcomeDeploy` action is documented and not implemented.
- A spot pair can be named `BASE/QUOTE`. `Info.NameToCoin` maps it to the coin the API uses, as `name_to_coin` does in the Python SDK; the first pair with that name wins.

## Conventions

- One method per action on `Exchange`, one file per websocket subscription (`ws_sub_<name>.go`), response types in `types.go`.
- Write the failing test first and watch it fail for the right reason.
- One logical change per commit, conventional prefix (`fix:`, `feat:`, `test:`, `refactor:`, `chore:`, `docs:`, `ci:`), `!` for breaking changes.
