package hyperliquid

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

const (
	goldenDir      = "testdata/golden"
	goldenKey      = "0123456789012345678901234567890123456789012345678901234567890123"
	goldenAgentKey = "0000000000000000000000000000000000000000000000000000000000000002"
	goldenNonce    = int64(1700000000000)
	goldenOther    = "0x1111111111111111111111111111111111111111"
	goldenMixed    = "0xAbCdEf1111111111111111111111111111111111"
	goldenToken    = "USDC:0x6d1e7cde53ba9467b783cb7c530ce054"
	goldenCloid    = "0x00000000000000000000000000000001"
)

type goldenType struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type goldenFile struct {
	Kind         string          `json:"kind"`
	Action       json.RawMessage `json:"action"`
	Nonce        int64           `json:"nonce"`
	VaultAddress *string         `json:"vaultAddress"`
	ExpiresAfter *int64          `json:"expiresAfter"`
	IsMainnet    bool            `json:"isMainnet"`
	PrimaryType  string          `json:"primaryType"`
	Types        []goldenType    `json:"types"`
	Signature    SignatureResult `json:"signature"`
}

type goldenSigned struct {
	action    any
	signature SignatureResult
}

// goldenRow holds the exchange method call that sends the action (call). When
// the method signs with the raw private key and bypasses the injected signers,
// or generates its own key, the golden test builds the wire action the way the
// method does instead (direct). Actions that carry their own nonce use direct
// because the nonce of a call cannot be fixed. The live test looks for live in
// the response instead of the signer address when the server rejects the action
// before it recovers the signer. Rows without call sign without sending and are
// not part of the live test.
type goldenRow struct {
	name string
	skip string
	live string
	// mainnet is set for the rows whose vector was signed for mainnet.
	mainnet bool
	call    func(ctx context.Context, ex *Exchange) error
	direct  func(pk *ecdsa.PrivateKey) (goldenSigned, error)
}

// goldenSigner signs every action with goldenNonce so that the signature is
// comparable with the vector, and records the user-signed typed data.
type goldenSigner struct {
	pk          *ecdsa.PrivateKey
	calls       int
	vault       string
	primaryType string
	types       []apitypes.Type
}

func newGoldenSigner(pk *ecdsa.PrivateKey) *goldenSigner {
	return &goldenSigner{pk: pk}
}

func (s *goldenSigner) SignL1Action(
	_ context.Context,
	action any,
	vaultAddress string,
	_ int64,
	expiresAfter *int64,
	isMainnet bool,
) (SignatureResult, error) {
	s.calls++
	s.vault = vaultAddress
	return SignL1Action(s.pk, action, vaultAddress, goldenNonce, expiresAfter, isMainnet)
}

func (s *goldenSigner) SignUserSignedAction(
	_ context.Context,
	action map[string]any,
	payloadTypes []apitypes.Type,
	primaryType string,
	isMainnet bool,
) (SignatureResult, error) {
	s.calls++
	s.primaryType = primaryType
	s.types = payloadTypes
	for _, key := range []string{"nonce", "time"} {
		if _, ok := action[key]; ok {
			action[key] = big.NewInt(goldenNonce)
		}
	}
	return SignUserSignedAction(s.pk, action, payloadTypes, primaryType, isMainnet)
}

type goldenFixture struct {
	exchange *Exchange
	signer   *goldenSigner
	body     map[string]json.RawMessage
}

func newTestGoldenFixture(t *testing.T, pk *ecdsa.PrivateKey) *goldenFixture {
	t.Helper()
	return newTestGoldenVaultFixture(t, pk, "")
}

func newTestGoldenVaultFixture(t *testing.T, pk *ecdsa.PrivateKey, vault string) *goldenFixture {
	t.Helper()
	fixture := &goldenFixture{signer: newGoldenSigner(pk)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &fixture.body))
		w.Header().Set("Content-Type", "application/json")
		_, err = w.Write([]byte(`{"status":"ok","response":{"type":"default"}}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	meta := &Meta{Universe: []AssetInfo{{Name: "BTC", SzDecimals: 5}, {Name: "ETH", SzDecimals: 4}}}
	exchange, err := NewExchange(
		context.Background(), pk, server.URL, meta, vault, "", &SpotMeta{}, nil,
		ExchangeOptL1Signer(fixture.signer),
		ExchangeOptUserSignedSigner(fixture.signer),
	)
	require.NoError(t, err)
	fixture.exchange = exchange
	return fixture
}

func newTestGoldenKey(t *testing.T, hexKey string) *ecdsa.PrivateKey {
	t.Helper()
	pk, err := crypto.HexToECDSA(hexKey)
	require.NoError(t, err)
	return pk
}

func loadTestGoldenFiles(t *testing.T) map[string]goldenFile {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(goldenDir, "*.json"))
	require.NoError(t, err)
	files := make(map[string]goldenFile, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var file goldenFile
		require.NoError(t, json.Unmarshal(raw, &file))
		files[strings.TrimSuffix(filepath.Base(path), ".json")] = file
	}
	return files
}

func signGoldenAgent(pk *ecdsa.PrivateKey, name *string) (goldenSigned, error) {
	agent, err := crypto.HexToECDSA(goldenAgentKey)
	if err != nil {
		return goldenSigned{}, err
	}
	agentAddress := crypto.PubkeyToAddress(agent.PublicKey).Hex()
	agentName := ""
	if name != nil {
		agentName = *name
	}
	sig, err := SignAgent(pk, agentAddress, agentName, goldenNonce, false)
	action := ApproveAgentAction{
		Type:             "approveAgent",
		SignatureChainId: "0x66eee",
		HyperliquidChain: "Testnet",
		AgentAddress:     agentAddress,
		AgentName:        name,
		Nonce:            goldenNonce,
	}
	return goldenSigned{action: action, signature: sig}, err
}

type goldenNoop struct {
	Type string `json:"type" msgpack:"type"`
}

func signGoldenMainnetNoop(pk *ecdsa.PrivateKey) (goldenSigned, error) {
	action := goldenNoop{Type: "noop"}
	sig, err := SignL1Action(pk, action, "", goldenNonce, nil, true)
	return goldenSigned{action: action, signature: sig}, err
}

func signGoldenMultiSigL1Payload(pk *ecdsa.PrivateKey) (goldenSigned, error) {
	action := goldenNoop{Type: "noop"}
	sig, err := SignMultiSigL1ActionPayload(
		pk,
		action,
		"",
		goldenNonce,
		nil,
		goldenOther,
		goldenMixed,
		false,
	)
	return goldenSigned{action: action, signature: sig}, err
}

func signGoldenMultiSigUserSignedPayload(pk *ecdsa.PrivateKey) (goldenSigned, error) {
	action := map[string]any{
		"type":        "usdSend",
		"destination": goldenOther,
		"amount":      "1.5",
		"time":        big.NewInt(goldenNonce),
	}
	payloadTypes := []apitypes.Type{
		{Name: "hyperliquidChain", Type: "string"},
		{Name: "destination", Type: "string"},
		{Name: "amount", Type: "string"},
		{Name: "time", Type: "uint64"},
	}
	sig, err := SignMultiSigUserSignedActionPayload(
		pk, action, payloadTypes, "HyperliquidTransaction:UsdSend", goldenOther, goldenMixed, false,
	)
	return goldenSigned{action: action, signature: sig}, err
}

func signGoldenCreateVault(pk *ecdsa.PrivateKey) (goldenSigned, error) {
	action := CreateVaultAction{
		Type:        "createVault",
		Name:        "vault",
		Description: "description",
		InitialUsd:  1000000,
		Nonce:       goldenNonce,
	}
	sig, err := SignL1Action(pk, action, "", goldenNonce, nil, false)
	return goldenSigned{action: action, signature: sig}, err
}

func signGoldenAgentSendAsset(pk *ecdsa.PrivateKey) (goldenSigned, error) {
	action := AgentSendAssetAction{
		Type:           "agentSendAsset",
		Destination:    goldenOther,
		SourceDex:      "",
		DestinationDex: "spot",
		Token:          goldenToken,
		Amount:         "1.5",
		FromSubAccount: "",
		Nonce:          goldenNonce,
	}
	sig, err := SignL1Action(pk, action, "", goldenNonce, nil, false)
	return goldenSigned{action: action, signature: sig}, err
}

func goldenLimitOrder() CreateOrderRequest {
	return CreateOrderRequest{
		Coin:      "BTC",
		IsBuy:     true,
		Price:     50000,
		Size:      0.001,
		OrderType: OrderType{Limit: &LimitOrderType{Tif: TifGtc}},
	}
}

func goldenTriggerOrder(tpsl Tpsl, triggerPx float64) CreateOrderRequest {
	order := goldenLimitOrder()
	order.IsBuy = false
	order.ReduceOnly = true
	order.OrderType = OrderType{
		Trigger: &TriggerOrderType{TriggerPx: triggerPx, IsMarket: true, Tpsl: tpsl},
	}
	return order
}

// goldenInputs holds every hex value the rows pass to the exchange methods, so
// that the live test can send the same rows with the hex in upper case.
type goldenInputs struct {
	user  string
	other string
	token string
	cloid string
}

func newTestGoldenInputs(user string) goldenInputs {
	return goldenInputs{user: user, other: goldenOther, token: goldenToken, cloid: goldenCloid}
}

// The inputs of the vectors carry no hex letters. These do: the server
// lower-cases some values before it hashes the action, so a value that the
// method signs as typed is only caught when its upper case form is sent.
func newTestGoldenHexCases() map[string]goldenInputs {
	lower := goldenInputs{
		user:  "0xabcdefabcdefabcdefabcdefabcdefabcdefabcd",
		other: "0xabcdefabcdefabcdefabcdefabcdefabcdefabcd",
		token: goldenToken,
		cloid: "0x00000000000000000000000000abcdef",
	}
	upper := goldenInputs{
		user:  upperHex(lower.user),
		other: upperHex(lower.other),
		token: upperHex(lower.token),
		cloid: upperHex(lower.cloid),
	}
	return map[string]goldenInputs{"lower": lower, "upper": upper}
}

func upperHex(value string) string {
	prefix, digits, _ := strings.Cut(value, "0x")
	return prefix + "0x" + strings.ToUpper(digits)
}

func goldenRows(in goldenInputs) []goldenRow {
	cloid := in.cloid
	oid := int64(123)
	scheduleTime := int64(4102444800000)
	oiCap := 1000000
	maxGas := 1000000
	nSeededLevels := 3
	activationPx := 50000.0
	outcomeAmount := 1.5
	bot := "bot"
	nodeIp := "1.2.3.4"
	validatorName := "val"
	validatorDescription := "desc"
	disableDelegations := true
	commissionBps := 500
	validatorSigner := in.other
	assetRequest2 := AssetRequest2{
		Coin: "test:X", SzDecimals: 2, OraclePx: "10.0", MarginTableID: 10, MarginMode: "strictIsolated",
	}
	cloidOrder := goldenLimitOrder()
	cloidOrder.ClientOrderID = &cloid
	triggerOrder := goldenLimitOrder()
	triggerOrder.IsBuy = false
	triggerOrder.ReduceOnly = true
	triggerOrder.OrderType = OrderType{
		Trigger: &TriggerOrderType{TriggerPx: 49000, IsMarket: true, Tpsl: StopLoss},
	}
	modify := ModifyOrderRequest{Oid: &oid, Order: goldenLimitOrder()}

	return []goldenRow{
		{name: "order_limit", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Order(ctx, goldenLimitOrder(), nil)
			return err
		}},
		{name: "order_cloid_builder", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Order(ctx, cloidOrder, &BuilderInfo{Builder: in.other, Fee: 10})
			return err
		}},
		{name: "order_trigger", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Order(ctx, triggerOrder, nil)
			return err
		}},
		{name: "order_normalTpsl", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkOrders(
				ctx,
				[]CreateOrderRequest{
					goldenLimitOrder(), goldenTriggerOrder(TakeProfit, 55000), goldenTriggerOrder(StopLoss, 49000),
				},
				nil,
				NewOrderGroupingNormalTpsl(),
			)
			return err
		}},
		{name: "order_positionTpsl", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkOrders(
				ctx,
				[]CreateOrderRequest{
					goldenTriggerOrder(TakeProfit, 55000),
					goldenTriggerOrder(StopLoss, 49000),
				},
				nil,
				NewOrderGroupingPositionTpsl(),
			)
			return err
		}},
		{name: "order_priority", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkOrders(
				ctx,
				[]CreateOrderRequest{goldenLimitOrder()},
				nil,
				NewOrderGroupingPriority(1),
			)
			return err
		}},
		{name: "batch_modify", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkModifyOrders(ctx, []ModifyOrderRequest{modify})
			return err
		}},
		{name: "cancel", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Cancel(ctx, "BTC", oid)
			return err
		}},
		{name: "cancel_by_cloid", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CancelByCloid(ctx, "BTC", in.cloid)
			return err
		}},
		{name: "bulk_cancel", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkCancel(ctx, []CancelOrderRequest{
				{Coin: "BTC", OrderID: oid},
				{Coin: "ETH", OrderID: oid + 1},
			})
			return err
		}},
		{name: "bulk_cancel_by_cloid", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BulkCancelByCloids(ctx, []CancelOrderRequestByCloid{
				{Coin: "BTC", Cloid: in.cloid},
				{Coin: "ETH", Cloid: in.cloid},
			})
			return err
		}},
		{name: "schedule_cancel", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.ScheduleCancel(ctx, &scheduleTime)
			return err
		}},
		{name: "update_leverage", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UpdateLeverage(ctx, 5, "BTC", true)
			return err
		}},
		{name: "set_referrer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SetReferrer(ctx, "ABC")
			return err
		}},
		{name: "create_sub_account", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CreateSubAccount(ctx, "sub1")
			return err
		}},
		{name: "usd_class_transfer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UsdClassTransfer(ctx, 1.5, true)
			return err
		}},
		{name: "sub_account_transfer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SubAccountTransfer(ctx, in.other, true, 1000000)
			return err
		}},
		{name: "sub_account_spot_transfer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SubAccountSpotTransfer(ctx, in.other, true, in.token, 1.5)
			return err
		}},
		{name: "vault_transfer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.VaultUsdTransfer(ctx, in.other, true, 1000000)
			return err
		}},
		{name: "vault_modify", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.VaultModify(ctx, in.other, true, false)
			return err
		}},
		{name: "vault_distribute", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.VaultDistribute(ctx, in.other, 1000000)
			return err
		}},
		{name: "usd_send", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UsdTransfer(ctx, 1.5, in.other)
			return err
		}},
		{name: "spot_send", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotTransfer(ctx, 1.5, in.other, in.token)
			return err
		}},
		{name: "evm_user_modify", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UseBigBlocks(ctx, true)
			return err
		}},
		{name: "token_delegate", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TokenDelegate(ctx, in.other, 100000000, false)
			return err
		}},
		{name: "withdraw3", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.WithdrawFromBridge(ctx, 1.5, in.other)
			return err
		}},
		{name: "approve_agent_named", call: func(ctx context.Context, ex *Exchange) error {
			_, _, err := ex.ApproveAgent(ctx, &bot)
			return err
		}, direct: func(pk *ecdsa.PrivateKey) (goldenSigned, error) {
			return signGoldenAgent(pk, &bot)
		}},
		{name: "approve_agent_unnamed", call: func(ctx context.Context, ex *Exchange) error {
			_, _, err := ex.ApproveAgent(ctx, nil)
			return err
		}, direct: func(pk *ecdsa.PrivateKey) (goldenSigned, error) {
			return signGoldenAgent(pk, nil)
		}},
		{name: "approve_builder_fee", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.ApproveBuilderFee(ctx, in.other, "0.001%")
			return err
		}},
		{name: "convert_to_multi_sig_user", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.ConvertToMultiSigUser(ctx, []string{in.other}, 1)
			return err
		}},
		{name: "perp_deploy_register_asset", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeployRegisterAsset(ctx, "test", &maxGas, AssetRequest{
				Coin: "test:X", SzDecimals: 2, OraclePx: "10.0", MarginTableID: 10,
			}, nil)
			return err
		}},
		{name: "perp_deploy_register_asset2", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeployRegisterAsset2(ctx, "test", &maxGas, assetRequest2, nil)
			return err
		}},
		{name: "perp_deploy_halt_trading", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeployHaltTrading(ctx, "test:X", true)
			return err
		}},
		{name: "perp_deploy_set_oracle", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeploySetOracle(
				ctx, "test",
				map[string]string{"test:X": "10.0"},
				[]map[string]string{{"test:X": "10.0"}},
				map[string]string{"test:X": "10.0"},
			)
			return err
		}},
		{
			name: "perp_deploy_set_fee_recipient",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetFeeRecipient(ctx, "test", in.other)
				return err
			},
		},
		{name: "perp_deploy_disable_dex", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeployDisableDex(ctx, "test")
			return err
		}},
		{
			name: "perp_deploy_set_sub_deployers_empty",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetSubDeployers(ctx, "test", nil)
				return err
			},
		},
		{
			name: "perp_deploy_set_sub_deployers",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetSubDeployers(
					ctx,
					"test",
					[]SubDeployer{{Variant: "setOracle", User: in.other, Allowed: true}},
				)
				return err
			},
		},
		{
			name: "perp_deploy_set_funding_multipliers",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetFundingMultipliers(
					ctx,
					map[string]string{"test:X": "1.0"},
				)
				return err
			},
		},
		{
			name: "perp_deploy_set_funding_interest_rates",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetFundingInterestRates(
					ctx,
					map[string]string{"test:X": "0.0001"},
				)
				return err
			},
		},
		{
			name: "perp_deploy_set_funding_clamps",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetFundingClamps(ctx, map[string]string{"test:X": "0.01"})
				return err
			},
		},
		{
			name: "perp_deploy_insert_margin_table",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeployInsertMarginTable(ctx, "test", PerpDeployMarginTable{
					Description: "table",
					MarginTiers: []PerpDeployMarginTier{{LowerBound: 0, MaxLeverage: 10}},
				})
				return err
			},
		},
		{
			name: "perp_deploy_set_margin_table_ids",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetMarginTableIds(ctx, map[string]int{"test:X": 10})
				return err
			},
		},
		{
			name: "perp_deploy_set_open_interest_caps",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetOpenInterestCaps(ctx, map[string]*int{"test:X": &oiCap})
				return err
			},
		},
		{
			name: "perp_deploy_set_open_interest_caps_nil",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetOpenInterestCaps(ctx, map[string]*int{"test:X": nil})
				return err
			},
		},
		{name: "perp_deploy_set_margin_modes", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.PerpDeploySetMarginModes(
				ctx,
				map[string]string{"test:X": "strictIsolated"},
			)
			return err
		}},
		{
			name: "perp_deploy_set_deployer_fees",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetDeployerFees(ctx, map[string]PerpDeployDeployerFee{
					"test:X": {Scale: "1.0", GrowthMode: true},
				})
				return err
			},
		},
		{
			name: "perp_deploy_set_perp_annotation",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.PerpDeploySetPerpAnnotation(
					ctx,
					"test:X",
					"category",
					"description",
					nil,
					nil,
				)
				return err
			},
		},
		{name: "user_set_abstraction", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserSetAbstraction(ctx, in.user, "unifiedAccount")
			return err
		}},
		{name: "send_asset", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SendAsset(ctx, in.other, "", "spot", in.token, 1.5)
			return err
		}},
		{name: "reserve_request_weight", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Reserve(ctx, 1)
			return err
		}},
		{name: "twap_order", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TwapOrder(
				ctx,
				TwapOrderRequest{Coin: "BTC", IsBuy: true, Size: 0.1, Minutes: 30},
			)
			return err
		}},
		{name: "twap_cancel", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TwapCancel(ctx, "BTC", 77738308)
			return err
		}},
		{name: "spotDeploy_registerToken2", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployRegisterToken(ctx, "TKN", 2, 8, 1000000, "Token")
			return err
		}},
		{name: "spotDeploy_userGenesis", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployUserGenesis(
				ctx,
				1,
				[][2]string{{in.other, "100"}},
				[]SpotDeployExistingTokenWei{{Token: 0, Wei: "50"}},
			)
			return err
		}},
		{
			name: "spotDeploy_userGenesis_mixedCase",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployUserGenesis(ctx, 1, [][2]string{{goldenMixed, "100"}}, nil)
				return err
			},
		},
		{
			name: "spotDeploy_enableFreezePrivilege",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployEnableFreezePrivilege(ctx, 1)
				return err
			},
		},
		{name: "spotDeploy_freezeUser", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployFreezeUser(ctx, 1, in.other, true)
			return err
		}},
		{
			name: "spotDeploy_revokeFreezePrivilege",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployRevokeFreezePrivilege(ctx, 1)
				return err
			},
		},
		{name: "spotDeploy_genesis", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployGenesis(ctx, 1, "1000000", false)
			return err
		}},
		{
			name: "spotDeploy_genesis_noHyperliquidity",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployGenesis(ctx, 1, "1000000", true)
				return err
			},
		},
		{name: "spotDeploy_registerSpot", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployRegisterSpot(ctx, 1, 0)
			return err
		}},
		{
			name: "spotDeploy_registerHyperliquidity",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployRegisterHyperliquidity(ctx, 0, 1.5, 0.5, 10, nil)
				return err
			},
		},
		{
			name: "spotDeploy_registerHyperliquidity_nSeededLevels",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeployRegisterHyperliquidity(ctx, 0, 1.5, 0.5, 10, &nSeededLevels)
				return err
			},
		},
		{
			name: "spotDeploy_setDeployerTradingFeeShare",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.SpotDeploySetDeployerTradingFeeShare(ctx, 1, "50%")
				return err
			},
		},
		{name: "spotDeploy_enableQuoteToken", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotDeployEnableQuoteToken(ctx, 1)
			return err
		}},
		{name: "cSigner_unjailSelf", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CSignerUnjailSelf(ctx)
			return err
		}},
		{name: "cSigner_jailSelf", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CSignerJailSelf(ctx)
			return err
		}},
		{name: "cValidator_register", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CValidatorRegister(
				ctx,
				"1.2.3.4",
				"val",
				"desc",
				false,
				500,
				in.other,
				true,
				100000000,
			)
			return err
		}},
		{name: "cValidator_changeProfile_nil", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CValidatorChangeProfile(ctx, nil, nil, nil, false, nil, nil, nil)
			return err
		}},
		{name: "cValidator_changeProfile_set", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CValidatorChangeProfile(
				ctx,
				&nodeIp,
				&validatorName,
				&validatorDescription,
				true,
				&disableDelegations,
				&commissionBps,
				&validatorSigner,
			)
			return err
		}},
		{name: "cValidator_unregister", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CValidatorUnregister(ctx)
			return err
		}},
		{name: "updateIsolatedMargin_add", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UpdateIsolatedMargin(ctx, 1.5, "BTC")
			return err
		}},
		{name: "updateIsolatedMargin_remove", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UpdateIsolatedMargin(ctx, -1.5, "BTC")
			return err
		}},
		{name: "createVault", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CreateVault(ctx, "vault", "description", 1000000)
			return err
		}, direct: signGoldenCreateVault},
		{name: "sendToEvmWithData", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SendToEVMWithData(
				ctx,
				in.token,
				"1.5",
				"spot",
				in.other,
				"hex",
				1337,
				100000,
				"0xdeadbeef",
			)
			return err
		}},
		{name: "multiSig", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.MultiSig(
				ctx,
				in.other,
				goldenNoop{Type: "noop"},
				[]SignatureResult{{R: "0x01", S: "0x02", V: 27}},
				goldenNonce,
			)
			return err
		}, live: "Invalid multi-sig outer signer"},
		{name: "noop_mainnet", direct: signGoldenMainnetNoop, mainnet: true},
		{name: "multiSig_l1ActionPayload", direct: signGoldenMultiSigL1Payload},
		{name: "multiSig_userSignedActionPayload", direct: signGoldenMultiSigUserSignedPayload},
		{name: "borrowLend", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.BorrowLend(ctx, 1.5, "supply", 0)
			return err
		}},
		{name: "trailingStop_pct", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TrailingStop(
				ctx,
				"BTC",
				true,
				0.001,
				false,
				TrailingStopRetracement{Pct: "1.5"},
				nil,
			)
			return err
		}},
		{name: "trailingStop_px", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TrailingStop(
				ctx,
				"BTC",
				false,
				0.001,
				true,
				TrailingStopRetracement{Px: "500"},
				&activationPx,
			)
			return err
		}},
		{name: "topUpIsolatedOnlyMargin", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.TopUpIsolatedOnlyMargin(ctx, "BTC", 5)
			return err
		}},
		{name: "noop", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Noop(ctx, goldenNonce)
			return err
		}},
		{name: "agentSetAbstraction", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.AgentSetAbstraction(ctx, "u")
			return err
		}},
		{name: "gossipPriorityBid", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.GossipPriorityBid(ctx, 1, "1.2.3.4", 1000000)
			return err
		}},
		{name: "agentSendAsset", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.AgentSendAsset(ctx, in.other, "", "spot", in.token, 1.5)
			return err
		}, direct: signGoldenAgentSendAsset},
		{name: "cDeposit", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CDeposit(ctx, 100000000)
			return err
		}},
		{name: "cWithdraw", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CWithdraw(ctx, 100000000)
			return err
		}},
		{name: "cDeposit2", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.CDeposit2(ctx, 100000000)
			return err
		}},
		{name: "claimRewards", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.ClaimRewards(ctx)
			return err
		}},
		{name: "hip3LiquidatorTransfer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.Hip3LiquidatorTransfer(ctx, "xyz", 1000000, true)
			return err
		}},
		{name: "userOutcome_splitOutcome", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserOutcomeSplit(ctx, 1, 1.5)
			return err
		}},
		{name: "userOutcome_mergeOutcome", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserOutcomeMerge(ctx, 1, &outcomeAmount)
			return err
		}},
		{
			name: "userOutcome_mergeOutcome_nilAmount",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.UserOutcomeMerge(ctx, 1, nil)
				return err
			},
		},
		{name: "userOutcome_mergeQuestion", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserOutcomeMergeQuestion(ctx, 1, &outcomeAmount)
			return err
		}},
		{
			name: "userOutcome_mergeQuestion_nilAmount",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.UserOutcomeMergeQuestion(ctx, 1, nil)
				return err
			},
		},
		{name: "userOutcome_negateOutcome", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserOutcomeNegate(ctx, 1, 2, 1.5)
			return err
		}},
		{name: "authorizeAqav2Role", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.AuthorizeAqav2Role(ctx, 1, "technical")
			return err
		}},
		{name: "validatorL1Stream", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.ValidatorL1Stream(ctx, "0.04")
			return err
		}},
		{
			name: "activateOutcomeDeployer_activate",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.ActivateOutcomeDeployer(ctx, "ab")
				return err
			},
		},
		{
			name: "activateOutcomeDeployer_deactivate",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.DeactivateOutcomeDeployer(ctx)
				return err
			},
		},
		{name: "finalizeEvmContract_create", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.FinalizeEvmContractCreate(ctx, 1, 3)
			return err
		}},
		{
			name: "finalizeEvmContract_firstStorageSlot",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.FinalizeEvmContractFirstStorageSlot(ctx, 1)
				return err
			},
		},
		{
			name: "finalizeEvmContract_customStorageSlot",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.FinalizeEvmContractCustomStorageSlot(ctx, 1)
				return err
			},
		},
		{name: "registerReferrer", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.RegisterReferrer(ctx, "ABC")
			return err
		}},
		{name: "setDisplayName", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SetDisplayName(ctx, "gopher")
			return err
		}},
		{name: "spotUser_toggleSpotDusting", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SpotUserToggleSpotDusting(ctx, true)
			return err
		}},
		{name: "subAccountModify", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.SubAccountModify(ctx, in.other, "sub2")
			return err
		}},
		{name: "linkStakingUser", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.LinkStakingUser(ctx, in.other, false)
			return err
		}},
		{
			name: "stakingLinkDisableTradingUser",
			call: func(ctx context.Context, ex *Exchange) error {
				_, err := ex.StakingLinkDisableTradingUser(ctx, in.other)
				return err
			},
		},
		{name: "userPortfolioMargin", call: func(ctx context.Context, ex *Exchange) error {
			_, err := ex.UserPortfolioMargin(ctx, in.other, true)
			return err
		}},
	}
}

func TestGolden(t *testing.T) {
	pk := newTestGoldenKey(t, goldenKey)
	userAddress := strings.ToLower(crypto.PubkeyToAddress(pk.PublicKey).Hex())
	files := loadTestGoldenFiles(t)
	rows := make(map[string]goldenRow)
	for _, row := range goldenRows(newTestGoldenInputs(userAddress)) {
		rows[row.name] = row
	}

	for name := range files {
		_, ok := rows[name]
		require.True(t, ok, "vector file %s has no row", name)
	}
	for name := range rows {
		_, ok := files[name]
		require.True(t, ok, "row %s has no vector file", name)
	}

	for name, row := range rows {
		file := files[name]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if row.skip != "" {
				t.Skip("known: " + row.skip)
			}

			require.Nil(t, file.VaultAddress)
			require.Nil(t, file.ExpiresAfter)
			require.Equal(t, row.mainnet, file.IsMainnet)
			require.Equal(t, goldenNonce, file.Nonce)

			var action json.RawMessage
			var signature SignatureResult
			if row.direct != nil {
				signed, err := row.direct(pk)
				require.NoError(t, err)
				action, err = json.Marshal(signed.action)
				require.NoError(t, err)
				signature = signed.signature
			} else {
				fixture := newTestGoldenFixture(t, pk)
				callErr := row.call(context.Background(), fixture.exchange)
				t.Logf("method result: %v", callErr)
				require.Equal(t, 1, fixture.signer.calls)
				require.NotNil(t, fixture.body, "method did not post")
				action = fixture.body["action"]
				require.NoError(t, json.Unmarshal(fixture.body["signature"], &signature))
				if file.Kind == "user" {
					require.Equal(t, file.PrimaryType, fixture.signer.primaryType)
					require.Equal(t, toGoldenTypes(fixture.signer.types), file.Types)
				}
			}

			require.JSONEq(t, string(file.Action), string(action))
			require.Equal(t, file.Signature, signature)
		})
	}
}

func TestGoldenReserveRequestWeightOmitsDestination(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		t.Parallel()
		files := loadTestGoldenFiles(t)

		var action map[string]any
		require.NoError(t, json.Unmarshal(files["reserve_request_weight"].Action, &action))

		require.NotContains(t, action, "destination")
	})

	t.Run("msgpack", func(t *testing.T) {
		t.Parallel()

		data, err := msgpack.Marshal(
			ReserveRequestWeightAction{Type: "reserveRequestWeight", Weight: 1},
		)
		require.NoError(t, err)

		var action map[string]any
		require.NoError(t, msgpack.Unmarshal(data, &action))
		require.NotContains(t, action, "destination")
	})
}

func toGoldenTypes(types []apitypes.Type) []goldenType {
	out := make([]goldenType, len(types))
	for i, typ := range types {
		out[i] = goldenType{Name: typ.Name, Type: typ.Type}
	}
	return out
}

// The server rebuilds an L1 action with its hex values in lower case and
// recovers the signer from that, so a method must sign and post the same bytes
// whatever the case of its inputs. User-signed actions and the token id are
// hashed as typed: the live test sends those in upper case too and they pass.
// The rows with direct carry a nonce of their own and differ on every call.
func TestGoldenHexCase(t *testing.T) {
	pk := newTestGoldenKey(t, goldenKey)
	files := loadTestGoldenFiles(t)
	cases := newTestGoldenHexCases()
	upperInputs := cases["upper"]
	upperInputs.token = cases["lower"].token
	upper := goldenRows(upperInputs)

	for i, row := range goldenRows(cases["lower"]) {
		if row.call == nil || row.direct != nil || files[row.name].Kind != "l1" {
			continue
		}
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			lowerFixture := newTestGoldenFixture(t, pk)
			upperFixture := newTestGoldenFixture(t, pk)

			lowerErr := row.call(context.Background(), lowerFixture.exchange)
			upperErr := upper[i].call(context.Background(), upperFixture.exchange)

			require.Equal(t, lowerErr, upperErr)
			require.NotNil(t, lowerFixture.body, "method did not post")
			require.JSONEq(
				t,
				string(lowerFixture.body["action"]),
				string(upperFixture.body["action"]),
			)
			require.JSONEq(
				t,
				string(lowerFixture.body["signature"]),
				string(upperFixture.body["signature"]),
			)
		})
	}
}

// The server hashes an L1 action with the vaultAddress of the body, so with a
// vault configured a method must post the vault it signed for, or null when it
// signed for none. Otherwise the server recovers an address that is not ours.
func TestGoldenVaultPostedAsSigned(t *testing.T) {
	pk := newTestGoldenKey(t, goldenKey)
	files := loadTestGoldenFiles(t)
	userAddress := strings.ToLower(crypto.PubkeyToAddress(pk.PublicKey).Hex())

	for _, row := range goldenRows(newTestGoldenInputs(userAddress)) {
		if row.call == nil || row.direct != nil || files[row.name].Kind != "l1" {
			continue
		}
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			fixture := newTestGoldenVaultFixture(t, pk, goldenOther)

			callErr := row.call(context.Background(), fixture.exchange)
			t.Logf("method result: %v", callErr)
			require.NotNil(t, fixture.body, "method did not post")

			var posted *string
			require.NoError(t, json.Unmarshal(fixture.body["vaultAddress"], &posted))
			if fixture.signer.vault == "" {
				require.Nil(t, posted, "signed without a vault but posted one")
			} else {
				require.NotNil(t, posted, "signed for a vault but posted none")
				require.Equal(t, fixture.signer.vault, *posted)
			}
		})
	}
}
