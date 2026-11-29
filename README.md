# go-hyperliquid

[![Go Reference](https://pkg.go.dev/badge/github.com/sonirico/go-hyperliquid.svg)](https://pkg.go.dev/github.com/sonirico/go-hyperliquid)
[![Go Report Card](https://goreportcard.com/badge/github.com/sonirico/go-hyperliquid)](https://goreportcard.com/report/github.com/sonirico/go-hyperliquid)
[![CI](https://github.com/sonirico/go-hyperliquid/actions/workflows/ci.yml/badge.svg)](https://github.com/sonirico/go-hyperliquid/actions/workflows/ci.yml)
[![Coverage Status](https://coveralls.io/repos/github/sonirico/go-hyperliquid/badge.svg?branch=main)](https://coveralls.io/github/sonirico/go-hyperliquid?branch=main)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/github/go-mod/go-version/sonirico/go-hyperliquid)](https://go.dev/)

Unofficial Go client for the Hyperliquid exchange API. This implementation follows the same philosophy and patterns as the official Python SDK.

## Installation

```bash
go get github.com/sonirico/go-hyperliquid
```

## Features

This Go SDK provides **full feature parity** with the official Python SDK, including:

### Trading Features

- **Order Management**: Limit orders, market orders, trigger orders, order modifications
- **Position Management**: Leverage updates, isolated margin, position closing
- **Bulk Operations**: Bulk orders, bulk cancellations, bulk modifications
- **Advanced Trading**: Market open/close with slippage protection, scheduled cancellations
- **TWAP Orders**: Place and cancel TWAP orders
- **Builder Support**: Order routing through builders with fee structures
- **Order Grouping**: `na`, `normalTpsl`, `positionTpsl` and priority grouping through `OrderGrouping`
- **Trailing Stops**: `TrailingStop`, `TopUpIsolatedOnlyMargin`

### Account Management

- **Referral System**: Set referral codes, track referral state
- **Sub-Accounts**: Create and manage sub-accounts, transfer funds, `SubAccountModify`
- **Profile**: `RegisterReferrer`, `SetDisplayName`, `UserPortfolioMargin`, `SpotUserToggleSpotDusting`
- **Staking Link**: `LinkStakingUser`, `StakingLinkDisableTradingUser`
- **Multi-Signature**: Convert to multi-sig, execute multi-sig actions
- **Vault Operations**: Vault deposits, withdrawals, and transfers

### Asset Management

- **USD Transfers**: Cross-chain USD transfers, spot transfers
- **Class Transfers**: USD class transfers (perp ↔ spot)
- **Bridge Operations**: Withdraw from bridge with fee management
- **Token Delegation**: Stake tokens with validators, `CDeposit`, `CWithdraw`, `CDeposit2`, `ClaimRewards`
- **Asset Sends**: `SendAsset`, `AgentSendAsset`, `Hip3LiquidatorTransfer`
- **Spot Trading**: Full spot market support; a pair is named by its coin (`@107`) or as `HYPE/USDC`

### Advanced Features

- **Agent Approval**: Approve trading agents with permissions
- **Builder Fee Management**: Approve and manage builder fees
- **Big Blocks**: Enable/disable big block usage
- **Account Abstraction**: `UserSetAbstraction`, `AgentSetAbstraction`
- **Outcome Markets**: `UserOutcomeSplit`, `UserOutcomeMerge`, `UserOutcomeMergeQuestion`, `UserOutcomeNegate`, `AuthorizeAqav2Role`
- **Misc Actions**: `Noop`, `GossipPriorityBid`

### Deployment Features (Advanced)

- **Spot Deployment**: Token registration, genesis, freeze privileges, `SpotDeployEnableQuoteToken`
- **Perp Deployment**: Asset registration, oracle management, `PerpDeploySetFeeRecipient`, `PerpDeployDisableDex`, `PerpDeploySetSubDeployers`, `PerpDeploySetFundingMultipliers`, `PerpDeploySetFundingInterestRates`, `PerpDeploySetFundingClamps`, `PerpDeployInsertMarginTable`, `PerpDeploySetMarginTableIds`, `PerpDeploySetOpenInterestCaps`, `PerpDeploySetMarginModes`, `PerpDeploySetDeployerFees`, `PerpDeploySetPerpAnnotation`
- **Hyperliquidity**: Register hyperliquidity assets
- **EVM Contracts**: `FinalizeEvmContractCreate`, `FinalizeEvmContractFirstStorageSlot`, `FinalizeEvmContractCustomStorageSlot`
- **Outcome Deployer**: `ActivateOutcomeDeployer`, `DeactivateOutcomeDeployer`

### Consensus Layer (Validators)

- **Validator Operations**: Register, unregister, profile management
- **Signer Operations**: Jail/unjail self, inner actions
- **Consensus Actions**: Full consensus layer interaction, `ValidatorL1Stream`

### WebSocket Features

- **Market Data**: Real-time L2 book, trades, candles, mid prices
- **User Events**: Order updates, fills, funding, ledger updates, `UserEvents`, `UserFundings`, `UserNonFundingLedgerUpdates`, `UserTwapSliceFills`, `UserTwapHistory`
- **Account Streams**: `SpotState`, `AllDexsClearinghouseState`, `ActiveAssetData`, `OutcomeMetaUpdates`
- **Advanced Streams**: BBO, active asset context, web data v3, `L2`, `Pac`, `Sac`, `AssetCtxs`, `SpotAssetCtxs`, `UserHistoricalOrders`
- **Post Requests**: `WebsocketClient.Post` sends `info` and `action` requests over the websocket

### Info Queries

- **Staking and TWAP**: `DelegatorHistory`, `UserTwapSliceFills`, `UserTwapSliceFillsByTime`, `TwapHistory`, `ValidatorSummaries`
- **Market and Exchange**: `RecentTrades`, `ExchangeStatus`, `MaxMarketOrderNtls`, `UsdcRouting`, `GossipRootIps`
- **Users**: `QuerySubAccounts2`, `LeadingVaults`, `LegalCheck`, `PreTransferCheck`, `IsVip`
- **Spot and Borrow/Lend**: `SpotDeployState`, `SpotPairDeployAuctionStatus`, `BorrowLendReserveState`
- **Outcomes**: `OutcomeDeployerLimits`, `OutcomeTemplates`, `SettledOutcome`
- **Perps**: `PerpAnnotation`, `PerpCategories`, `PerpConciseAnnotations`, `PerpsAtOpenInterestCap`

### Breaking changes

Signatures and types changed to match the API wire format:

- `BulkOrders` takes a trailing `grouping OrderGrouping`; pass `NewOrderGroupingNA()` for the previous behavior
- `SpotDeployUserGenesis`, `SpotDeployEnableFreezePrivilege`, `SpotDeployFreezeUser`, `SpotDeployRevokeFreezePrivilege`, `SpotDeployGenesis`, `SpotDeployRegisterSpot`, `SpotDeployRegisterHyperliquidity` and `SpotDeploySetDeployerTradingFeeShare` take the same fields as the API (token index, wire strings) instead of maps and addresses
- `CValidatorRegister` and `CValidatorChangeProfile` take typed parameters instead of a `map[string]any`
- `CSignerInner` is removed; `CSignerJailSelf` and `CSignerUnjailSelf` use `CSignerAction`
- `MultiSig` takes `multiSigUser`, `action any`, `signatures []SignatureResult` and `nonce`
- `Info.QueryUserToMultiSigSigners` returns `*MultiSigSigner` (fields `AuthorizedUsers`, `Threshold`) instead of a slice
- `SubAccount` has the fields `Name`, `SubAccountUser`, `Master`, `ClearinghouseState`, `SpotState`
- `ReferralState` has the fields of the API response
- The websocket `OpenOrders` message carries `[]FrontendOpenOrder` instead of `[]WsBasicOrder`
- The `webData2` websocket subscription and the `WebData2` types are removed; use `WebData3`
- `PerpDexClassTransfer`, `SignPerpDexClassTransferAction`, `UserDexAbstraction` and `QueryUserDexAbstractionState` are removed; use `UserSetAbstraction`
- `SignTokenDelegateAction`, `SignApproveBuilderFee`, `SignConvertToMultiSigUserAction` and `SignMultiSigAction` take the fields the API signs (see their signatures)
- `ModifyOrder` sends a `batchModify` with one entry and returns the status of the new order; `ModifyAction` has no `Type` field
- `OrderStatus.Waiting` holds `waitingForFill` or `waitingForTrigger` for orders that have no oid yet
- `CreateSubAccountResponse.Data` is the address of the new sub-account, a string
- The order, cancel and modify action structs have no `Dex` field; the `Grouping` string type is replaced by `OrderGrouping`; `UpdateIsolatedMarginAction.Ntli` is an `int64`

## Usage

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/ethereum/go-ethereum/crypto"
    hyperliquid "github.com/sonirico/go-hyperliquid"
)

func main() {
    // For trading, create an Exchange with your private key
    privateKey, _ := crypto.HexToECDSA("your-private-key")
    exchange := hyperliquid.NewExchange(
        context.Background(),
        privateKey,
        hyperliquid.MainnetAPIURL,
        nil,    // Meta will be fetched automatically
        "vault-address",
        "account-address",
        nil,    // SpotMeta will be fetched automatically
        nil,    // PerpDexs will be fetched automatically
    )

    // Place a limit order
    order := hyperliquid.CreateOrderRequest{
        Coin:  "BTC",
        IsBuy: true,
        Size:  0.1,
        Price: 40000.0,
        OrderType: hyperliquid.OrderType{
            Limit: &hyperliquid.LimitOrderType{
                Tif: hyperliquid.TifGtc,
            },
        },
    }

    resp, err := exchange.Order(context.Background(), order, nil)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Order: %+v\n", resp)

    // Subscribe to WebSocket updates
    ws := hyperliquid.NewWebsocketClient(hyperliquid.MainnetAPIURL)
    if err := ws.Connect(context.Background()); err != nil {
        log.Fatal(err)
    }
    defer ws.Close()

    // Subscribe to BTC trades
    _, err = ws.Trades(hyperliquid.TradesSubscriptionParams{
        Coin: "BTC",
    }, func(trades []hyperliquid.Trade, err error) {
        fmt.Printf("Trades: %+v %v\n", trades, err)
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## Documentation

For detailed API documentation, please refer to:

- [Official Hyperliquid API docs](https://hyperliquid.xyz/docs)
- [Go package documentation](https://pkg.go.dev/github.com/sonirico/go-hyperliquid)

### Examples

Check the `examples/` directory for more usage examples:

- WebSocket subscriptions
- Order management
- Position handling
- Market data retrieval

## Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

### Contributors

Thanks to all the people who have contributed to this project! 🎉

<!-- readme: contributors -start -->
<table>
	<tbody>
		<tr>
            <td align="center">
                <a href="https://github.com/sonirico">
                    <img src="https://avatars.githubusercontent.com/u/9306588?v=4" width="100;" alt="sonirico"/>
                    <br />
                    <sub><b>Marquitos</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/terwey">
                    <img src="https://avatars.githubusercontent.com/u/1596124?v=4" width="100;" alt="terwey"/>
                    <br />
                    <sub><b>Yorick Terweijden</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/standrd">
                    <img src="https://avatars.githubusercontent.com/u/13077016?v=4" width="100;" alt="standrd"/>
                    <br />
                    <sub><b>Stan</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/hail100">
                    <img src="https://avatars.githubusercontent.com/u/7278395?v=4" width="100;" alt="hail100"/>
                    <br />
                    <sub><b>hail100</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/prasiman">
                    <img src="https://avatars.githubusercontent.com/u/8805410?v=4" width="100;" alt="prasiman"/>
                    <br />
                    <sub><b>Prasetyo Iman Nugroho</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/cryptokvc">
                    <img src="https://avatars.githubusercontent.com/u/84129150?v=4" width="100;" alt="cryptokvc"/>
                    <br />
                    <sub><b>CryptoKVC</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/Saundr21">
                    <img src="https://avatars.githubusercontent.com/u/144389161?v=4" width="100;" alt="Saundr21"/>
                    <br />
                    <sub><b>Saunder</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/coder-ishan">
                    <img src="https://avatars.githubusercontent.com/u/59679369?v=4" width="100;" alt="coder-ishan"/>
                    <br />
                    <sub><b>Ishan Singh</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/KILLY000">
                    <img src="https://avatars.githubusercontent.com/u/138504730?v=4" width="100;" alt="KILLY000"/>
                    <br />
                    <sub><b>Vernon Stokes</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/pucedoteth">
                    <img src="https://avatars.githubusercontent.com/u/119044801?v=4" width="100;" alt="pucedoteth"/>
                    <br />
                    <sub><b>monem</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/wvydev">
                    <img src="https://avatars.githubusercontent.com/u/356821562?v=4" width="100;" alt="wvydev"/>
                    <br />
                    <sub><b>wvydev</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/Debuggedd">
                    <img src="https://avatars.githubusercontent.com/u/16706921?v=4" width="100;" alt="Debuggedd"/>
                    <br />
                    <sub><b>Alex</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/ivaaaan">
                    <img src="https://avatars.githubusercontent.com/u/10375456?v=4" width="100;" alt="ivaaaan"/>
                    <br />
                    <sub><b>Ivan</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/takinanton">
                    <img src="https://avatars.githubusercontent.com/u/191816639?v=4" width="100;" alt="takinanton"/>
                    <br />
                    <sub><b>Anton</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/boyi">
                    <img src="https://avatars.githubusercontent.com/u/1566932?v=4" width="100;" alt="boyi"/>
                    <br />
                    <sub><b>boyi</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/MarcSky">
                    <img src="https://avatars.githubusercontent.com/u/4164003?v=4" width="100;" alt="MarcSky"/>
                    <br />
                    <sub><b>Levan</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/andrew-malikov">
                    <img src="https://avatars.githubusercontent.com/u/35894527?v=4" width="100;" alt="andrew-malikov"/>
                    <br />
                    <sub><b>Andrew Malikov</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/freeeverett">
                    <img src="https://avatars.githubusercontent.com/u/54989739?v=4" width="100;" alt="freeeverett"/>
                    <br />
                    <sub><b>Everett</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/Iamsohungrynow">
                    <img src="https://avatars.githubusercontent.com/u/261225237?v=4" width="100;" alt="Iamsohungrynow"/>
                    <br />
                    <sub><b>Martina</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/07Vaishnavi-Singh">
                    <img src="https://avatars.githubusercontent.com/u/100015197?v=4" width="100;" alt="07Vaishnavi-Singh"/>
                    <br />
                    <sub><b>Vaiz_07</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/chiliec">
                    <img src="https://avatars.githubusercontent.com/u/982358?v=4" width="100;" alt="chiliec"/>
                    <br />
                    <sub><b>Vladimir Babin</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/aaltergot">
                    <img src="https://avatars.githubusercontent.com/u/12907019?v=4" width="100;" alt="aaltergot"/>
                    <br />
                    <sub><b>Alexander Altergot</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/corverroos">
                    <img src="https://avatars.githubusercontent.com/u/29249923?v=4" width="100;" alt="corverroos"/>
                    <br />
                    <sub><b>corver</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/daatsuka">
                    <img src="https://avatars.githubusercontent.com/u/92530585?v=4" width="100;" alt="daatsuka"/>
                    <br />
                    <sub><b>daatsuka</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/feeeei">
                    <img src="https://avatars.githubusercontent.com/u/8032930?v=4" width="100;" alt="feeeei"/>
                    <br />
                    <sub><b>feeeei</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/tpkeeper">
                    <img src="https://avatars.githubusercontent.com/u/7260146?v=4" width="100;" alt="tpkeeper"/>
                    <br />
                    <sub><b>tpkeeper</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/vyomshm">
                    <img src="https://avatars.githubusercontent.com/u/20184946?v=4" width="100;" alt="vyomshm"/>
                    <br />
                    <sub><b>Vyom</b></sub>
                </a>
            </td>
		</tr>
	<tbody>
</table>
<!-- readme: contributors -end -->

### Quick Start for Contributors

```bash
# Clone the repository
git clone https://github.com/sonirico/go-hyperliquid.git
cd go-hyperliquid

# Install dependencies and tools
make deps install-tools

# Run all checks
make ci-full

# Run tests (excluding examples)
make ci-test
```

## Roadmap

### ✅ Completed Features

- [x] Complete WebSocket API implementation
- [x] REST API client
- [x] All trading operations (orders, positions, leverage)
- [x] Market data (L2 book, trades, candles, all mids)
- [x] User account management
- [x] Referral system implementation
- [x] Sub-account management
- [x] Vault operations
- [x] USD and spot transfers
- [x] Bridge operations
- [x] Agent approval system
- [x] Builder fee management
- [x] Multi-signature support
- [x] Token delegation/staking
- [x] Spot deployment features
- [x] Perp deployment features
- [x] Consensus layer (validator operations)
- [x] Full feature parity with Python SDK

### 🚀 Future Enhancements

- [ ] Enhanced documentation with more examples
- [ ] Performance optimizations
- [ ] Additional testing and edge case coverage
- [ ] Rate limiting and retry mechanisms
- [ ] Monitoring and observability features
- [x] Order management
- [x] User account operations
- [ ] Advanced order types
- [ ] Historical data API
- [ ] Rate limiting improvements
- [ ] Connection pooling

## License

MIT License

Copyright (c) 2025

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
