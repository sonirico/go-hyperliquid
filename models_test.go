package hyperliquid

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestL2Book_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		book     L2Book
		expected string
	}{
		{
			name: "empty_book",
			book: L2Book{
				Coin:   "BTC",
				Levels: [][]Level{},
				Time:   1234567890,
			},
			expected: `{"coin":"BTC","levels":[],"time":1234567890}`,
		},
		{
			name: "book_with_levels",
			book: L2Book{
				Coin: "ETH",
				Levels: [][]Level{
					{
						{N: 1, Px: 3000.0, Sz: 1.5},
						{N: 2, Px: 3001.0, Sz: 2.0},
					},
					{
						{N: 1, Px: 2999.0, Sz: 0.8},
					},
				},
				Time: 1234567891,
			},
			expected: `{"coin":"ETH","levels":[[{"n":1,"px":"3000","sz":"1.5"},{"n":2,"px":"3001","sz":"2"}],[{"n":1,"px":"2999","sz":"0.8"}]],"time":1234567891}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.book)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled L2Book
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.book, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestLevel_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		level    Level
		expected string
	}{
		{
			name: "integer_values",
			level: Level{
				N:  1,
				Px: 50000.0,
				Sz: 1.0,
			},
			expected: `{"n":1,"px":"50000","sz":"1"}`,
		},
		{
			name: "decimal_values",
			level: Level{
				N:  5,
				Px: 3000.5,
				Sz: 0.123456,
			},
			expected: `{"n":5,"px":"3000.5","sz":"0.123456"}`,
		},
		{
			name: "zero_values",
			level: Level{
				N:  0,
				Px: 0.0,
				Sz: 0.0,
			},
			expected: `{"n":0,"px":"0","sz":"0"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.level)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled Level
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.level, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestPosition_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		pos      Position
		expected string
	}{
		{
			name: "long_position",
			pos: Position{
				Coin:           "BTC",
				EntryPx:        stringPtr("50000.0"),
				Leverage:       Leverage{Type: "cross", Value: 10},
				LiquidationPx:  stringPtr("45000.0"),
				MarginUsed:     "5000.0",
				PositionValue:  "50000.0",
				ReturnOnEquity: "0.05",
				Szi:            "1.0",
				UnrealizedPnl:  "2500.0",
				CumFunding: &CumFunding{
					AllTime:     "0.03621",
					SinceChange: "-0.001129",
					SinceOpen:   "-0.001129",
				},
			},
			expected: `{"coin":"BTC","entryPx":"50000.0","leverage":{"type":"cross","value":10},"liquidationPx":"45000.0","marginUsed":"5000.0","positionValue":"50000.0","returnOnEquity":"0.05","szi":"1.0","unrealizedPnl":"2500.0","cumFunding":{"allTime":"0.03621","sinceOpen":"-0.001129","sinceChange":"-0.001129"},"maxLeverage":0}`,
		},
		{
			name: "no_position",
			pos: Position{
				Coin:           "ETH",
				EntryPx:        nil,
				Leverage:       Leverage{Type: "isolated", Value: 5, RawUsd: stringPtr("1000.0")},
				LiquidationPx:  nil,
				MarginUsed:     "0.0",
				PositionValue:  "0.0",
				ReturnOnEquity: "0.0",
				Szi:            "0.0",
				UnrealizedPnl:  "0.0",
			},
			expected: `{"coin":"ETH","entryPx":null,"leverage":{"type":"isolated","value":5,"rawUsd":"1000.0"},"liquidationPx":null,"marginUsed":"0.0","positionValue":"0.0","returnOnEquity":"0.0","szi":"0.0","unrealizedPnl":"0.0","maxLeverage":0}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.pos)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled Position
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.pos, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestLeverage_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		leverage Leverage
		expected string
	}{
		{
			name: "cross_leverage",
			leverage: Leverage{
				Type:  "cross",
				Value: 10,
			},
			expected: `{"type":"cross","value":10}`,
		},
		{
			name: "isolated_leverage_with_rawusd",
			leverage: Leverage{
				Type:   "isolated",
				Value:  5,
				RawUsd: stringPtr("1000.0"),
			},
			expected: `{"type":"isolated","value":5,"rawUsd":"1000.0"}`,
		},
		{
			name: "isolated_leverage_without_rawusd",
			leverage: Leverage{
				Type:   "isolated",
				Value:  20,
				RawUsd: nil,
			},
			expected: `{"type":"isolated","value":20}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.leverage)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled Leverage
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.leverage, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestUserState_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		state    UserState
		expected string
	}{
		{
			name: "user_state_with_positions",
			state: UserState{
				AssetPositions: []AssetPosition{
					{
						Position: Position{
							Coin:           "BTC",
							EntryPx:        stringPtr("50000.0"),
							Leverage:       Leverage{Type: "cross", Value: 10},
							LiquidationPx:  stringPtr("45000.0"),
							MarginUsed:     "5000.0",
							PositionValue:  "50000.0",
							ReturnOnEquity: "0.05",
							Szi:            "1.0",
							UnrealizedPnl:  "2500.0",
						},
						Type: "oneWay",
					},
				},
				CrossMarginSummary: MarginSummary{
					AccountValue:    "100000.0",
					TotalMarginUsed: "5000.0",
					TotalNtlPos:     "50000.0",
					TotalRawUsd:     "100000.0",
				},
				MarginSummary: MarginSummary{
					AccountValue:    "100000.0",
					TotalMarginUsed: "5000.0",
					TotalNtlPos:     "50000.0",
					TotalRawUsd:     "100000.0",
				},
				Withdrawable: "95000.0",
			},
			expected: `{"assetPositions":[{"position":{"coin":"BTC","entryPx":"50000.0","leverage":{"type":"cross","value":10},"liquidationPx":"45000.0","marginUsed":"5000.0","positionValue":"50000.0","returnOnEquity":"0.05","szi":"1.0","unrealizedPnl":"2500.0","maxLeverage":0},"type":"oneWay"}],"crossMarginSummary":{"accountValue":"100000.0","totalMarginUsed":"5000.0","totalNtlPos":"50000.0","totalRawUsd":"100000.0"},"marginSummary":{"accountValue":"100000.0","totalMarginUsed":"5000.0","totalNtlPos":"50000.0","totalRawUsd":"100000.0"},"withdrawable":"95000.0","time":0,"crossMaintenanceMarginUsed":""}`,
		},
		{
			name: "empty_user_state",
			state: UserState{
				AssetPositions: []AssetPosition{},
				CrossMarginSummary: MarginSummary{
					AccountValue:    "0.0",
					TotalMarginUsed: "0.0",
					TotalNtlPos:     "0.0",
					TotalRawUsd:     "0.0",
				},
				MarginSummary: MarginSummary{
					AccountValue:    "0.0",
					TotalMarginUsed: "0.0",
					TotalNtlPos:     "0.0",
					TotalRawUsd:     "0.0",
				},
				Withdrawable: "0.0",
			},
			expected: `{"assetPositions":[],"crossMarginSummary":{"accountValue":"0.0","totalMarginUsed":"0.0","totalNtlPos":"0.0","totalRawUsd":"0.0"},"marginSummary":{"accountValue":"0.0","totalMarginUsed":"0.0","totalNtlPos":"0.0","totalRawUsd":"0.0"},"withdrawable":"0.0","time":0,"crossMaintenanceMarginUsed":""}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.state)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled UserState
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.state, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestOpenOrder_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		order    OpenOrder
		expected string
	}{
		{
			name: "buy_order",
			order: OpenOrder{
				Coin:      "BTC",
				LimitPx:   49500.0,
				Oid:       12345,
				Side:      "B",
				Size:      0.5,
				Timestamp: 1234567890,
			},
			expected: `{"coin":"BTC","limitPx":"49500","oid":12345,"origSz":"0","side":"B","sz":"0.5","timestamp":1234567890}`,
		},
		{
			name: "sell_order",
			order: OpenOrder{
				Coin:      "ETH",
				LimitPx:   3100.0,
				Oid:       67890,
				Side:      "A",
				Size:      2.0,
				Timestamp: 1234567891,
			},
			expected: `{"coin":"ETH","limitPx":"3100","oid":67890,"origSz":"0","side":"A","sz":"2","timestamp":1234567891}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test marshaling
			jsonData, err := json.Marshal(tt.order)
			require.NoError(t, err, "marshaling should not fail")
			assert.JSONEq(t, tt.expected, string(jsonData), "marshaled JSON should match expected")

			// Test round-trip
			var unmarshaled OpenOrder
			err = json.Unmarshal(jsonData, &unmarshaled)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.order, unmarshaled, "round-trip should preserve data")
		})
	}
}

func TestLevel_UnmarshalJSON_StringToFloat(t *testing.T) {
	// Test that px and sz fields can be unmarshaled from string values
	jsonData := `{"n":1,"px":"50000.123","sz":"1.456789"}`

	var level Level
	err := json.Unmarshal([]byte(jsonData), &level)
	require.NoError(t, err, "unmarshaling should not fail")

	assert.Equal(t, 1, level.N)
	assert.Equal(t, 50000.123, level.Px)
	assert.Equal(t, 1.456789, level.Sz)
}

func TestLedgerDelta_UnmarshalJSON(t *testing.T) {
	int64Ptr := func(i int64) *int64 { return &i }
	boolPtr := func(b bool) *bool { return &b }

	tests := []struct {
		name     string
		jsonData string
		expected LedgerDelta
	}{
		{
			name:     "deposit",
			jsonData: `{"type":"deposit","usdc":"1000.0"}`,
			expected: LedgerDelta{Type: "deposit", USDC: "1000.0"},
		},
		{
			name:     "withdraw",
			jsonData: `{"type":"withdraw","usdc":"500.0","nonce":1681923833000,"fee":"1.0"}`,
			expected: LedgerDelta{
				Type:  "withdraw",
				USDC:  "500.0",
				Fee:   "1.0",
				Nonce: int64Ptr(1681923833000),
			},
		},
		{
			// toPerp:true, not false: with a plain bool a broken json tag would
			// still yield false and the test would pass regardless
			name:     "accountClassTransfer_to_perp",
			jsonData: `{"type":"accountClassTransfer","usdc":"12.0","toPerp":true}`,
			expected: LedgerDelta{
				Type:   "accountClassTransfer",
				USDC:   "12.0",
				ToPerp: boolPtr(true),
			},
		},
		{
			name:     "accountClassTransfer_to_spot",
			jsonData: `{"type":"accountClassTransfer","usdc":"12.0","toPerp":false}`,
			expected: LedgerDelta{
				Type:   "accountClassTransfer",
				USDC:   "12.0",
				ToPerp: boolPtr(false),
			},
		},
		{
			name:     "deposit_has_no_toPerp",
			jsonData: `{"type":"deposit","usdc":"5.0"}`,
			expected: LedgerDelta{Type: "deposit", USDC: "5.0", ToPerp: nil},
		},
		{
			name:     "spotTransfer_null_nonce",
			jsonData: `{"type":"spotTransfer","token":"PURR","amount":"10.5","usdcValue":"10.5","user":"0x2ba553d9f990a3b66b03b2dc0d030dfc1c061036","destination":"0xaaa0c2769cb990f4f37db951a9e48de2385c2733","fee":"1.0","nativeTokenFee":"0.0","nonce":null,"feeToken":"USDC"}`,
			expected: LedgerDelta{
				Type:           "spotTransfer",
				Token:          "PURR",
				Amount:         "10.5",
				UsdcValue:      "10.5",
				User:           "0x2ba553d9f990a3b66b03b2dc0d030dfc1c061036",
				Destination:    "0xaaa0c2769cb990f4f37db951a9e48de2385c2733",
				Fee:            "1.0",
				NativeTokenFee: "0.0",
				FeeToken:       stringPtr("USDC"),
				Nonce:          nil,
			},
		},
		{
			name:     "send_empty_dex_is_a_value",
			jsonData: `{"type":"send","user":"0xaaa","destination":"0xbbb","sourceDex":"","destinationDex":"spot","token":"USDC","amount":"10.0","usdcValue":"10.0","fee":"0.0","nativeTokenFee":"0.0","nonce":1700000000000,"feeToken":""}`,
			expected: LedgerDelta{
				Type:           "send",
				User:           "0xaaa",
				Destination:    "0xbbb",
				SourceDex:      "",
				DestinationDex: "spot",
				Token:          "USDC",
				Amount:         "10.0",
				UsdcValue:      "10.0",
				Fee:            "0.0",
				NativeTokenFee: "0.0",
				Nonce:          int64Ptr(1700000000000),
				FeeToken:       stringPtr(""),
			},
		},
		{
			name:     "deposit_dex_keys_absent",
			jsonData: `{"type":"deposit","usdc":"1.0"}`,
			expected: LedgerDelta{
				Type: "deposit", USDC: "1.0",
				SourceDex: "", DestinationDex: "", FeeToken: nil,
			},
		},
		{
			name:     "rewardsClaim_empty_token",
			jsonData: `{"type":"rewardsClaim","amount":"280.109527","token":""}`,
			expected: LedgerDelta{
				Type:   "rewardsClaim",
				Amount: "280.109527",
				Token:  "",
			},
		},
		{
			name:     "liquidation",
			jsonData: `{"type":"liquidation","liquidatedNtlPos":"12345.6","accountValue":"-10.5","leverageType":"Cross","liquidatedPositions":[{"coin":"BTC","szi":"-1.0"},{"coin":"ETH","szi":"25.0"}]}`,
			expected: LedgerDelta{
				Type:             "liquidation",
				LiquidatedNtlPos: "12345.6",
				AccountValue:     "-10.5",
				LeverageType:     "Cross",
				LiquidatedPositions: []LiquidatedPosition{
					{Coin: "BTC", Szi: "-1.0"},
					{Coin: "ETH", Szi: "25.0"},
				},
			},
		},
		{
			// captured from mainnet, tx 0x2412fe68258fc2be258c042d3a7e0f020565004dc082e190c7dba9bae4839ca8
			name:     "liquidation_mainnet_capture",
			jsonData: `{"type":"liquidation","liquidatedNtlPos":"145.503","accountValue":"0.330377","leverageType":"Cross","liquidatedPositions":[{"coin":"WIF","szi":"-510.0"}]}`,
			expected: LedgerDelta{
				Type:                "liquidation",
				LiquidatedNtlPos:    "145.503",
				AccountValue:        "0.330377",
				LeverageType:        "Cross",
				LiquidatedPositions: []LiquidatedPosition{{Coin: "WIF", Szi: "-510.0"}},
			},
		},
		{
			name:     "vaultWithdraw",
			jsonData: `{"type":"vaultWithdraw","vault":"0xa15099a30bbf2e68942d6f4c43d70d04faeab0a0","user":"0x2ba553d9f990a3b66b03b2dc0d030dfc1c061036","requestedUsd":"100.0","commission":"1.0","closingCost":"0.5","basis":"98.0","netWithdrawnUsd":"98.5"}`,
			expected: LedgerDelta{
				Type:            "vaultWithdraw",
				Vault:           "0xa15099a30bbf2e68942d6f4c43d70d04faeab0a0",
				User:            "0x2ba553d9f990a3b66b03b2dc0d030dfc1c061036",
				RequestedUsd:    "100.0",
				Commission:      "1.0",
				ClosingCost:     "0.5",
				Basis:           "98.0",
				NetWithdrawnUsd: "98.5",
			},
		},
		{
			name:     "borrowLend",
			jsonData: `{"type":"borrowLend","token":"USDC","operation":"borrow","amount":"250.0","interestAmount":"0.13"}`,
			expected: LedgerDelta{
				Type:           "borrowLend",
				Token:          "USDC",
				Operation:      "borrow",
				Amount:         "250.0",
				InterestAmount: "0.13",
			},
		},
		{
			name:     "cStakingTransfer",
			jsonData: `{"type":"cStakingTransfer","token":"HYPE","amount":"5.0","isDeposit":true}`,
			expected: LedgerDelta{
				Type:      "cStakingTransfer",
				Token:     "HYPE",
				Amount:    "5.0",
				IsDeposit: boolPtr(true),
			},
		},
		{
			name:     "activateDexAbstraction",
			jsonData: `{"type":"activateDexAbstraction","dex":"test","token":"USDC","amount":"1.0"}`,
			expected: LedgerDelta{
				Type:   "activateDexAbstraction",
				Dex:    "test",
				Token:  "USDC",
				Amount: "1.0",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var delta LedgerDelta
			err := json.Unmarshal([]byte(tt.jsonData), &delta)
			require.NoError(t, err, "unmarshaling should not fail")
			assert.Equal(t, tt.expected, delta, "decoded delta should match expected")
		})
	}
}

func TestReferralState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "referral")

		assertKeysCovered(t, raw, &ReferralState{})
	})
}

func TestVaultDetails_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "vaultDetails")

		assertKeysCovered(t, raw, &VaultDetails{})
	})
}

func TestFill_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "userFills")

		assertKeysCovered(t, raw, &[]Fill{})
	})
}

func TestUserState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "clearinghouseState")

		assertKeysCovered(t, raw, &UserState{})
	})
}

func TestSpotUserState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "spotClearinghouseState")

		assertKeysCovered(t, raw, &SpotUserState{})
	})
}

func TestUserFees_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "userFees")

		assertKeysCovered(t, raw, &UserFees{})
	})

	t.Run("reads the escrow of each token and the account value of a trial", func(t *testing.T) {
		raw := `{
			"feeSchedule":{"tiers":{
				"vip":[{"ntlCutoff":"5000000.0","trialMinAccountValue":"1000.0"}],
				"mm":[{"makerFractionCutoff":"0.005","trialMinAccountValue":"300000.0"}]
			}},
			"tokenToFeeTrialEscrow":[[0,"12.5"],[150,"3.0"]]
		}`

		var fees UserFees
		require.NoError(t, json.Unmarshal([]byte(raw), &fees))

		require.Equal(t, []Tuple2[int, string]{
			{First: 0, Second: "12.5"},
			{First: 150, Second: "3.0"},
		}, fees.TokenToFeeTrialEscrow)
		require.Equal(t, "1000.0", fees.FeeSchedule.Tiers.VIP[0].TrialMinAccountValue)
		require.Equal(t, "300000.0", fees.FeeSchedule.Tiers.MM[0].TrialMinAccountValue)
	})
}

func TestMetaUniverse_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response universe entries", func(t *testing.T) {
		var metas []struct {
			Universe json.RawMessage `json:"universe"`
		}
		require.NoError(t, json.Unmarshal(newTestLiveFixture(t, "allPerpMetas"), &metas))
		universes := make([]json.RawMessage, len(metas))
		for i, meta := range metas {
			universes[i] = meta.Universe
		}
		raw, err := json.Marshal(universes)
		require.NoError(t, err)

		assertKeysCovered(t, raw, &[][]AssetInfo{})
	})
}

func TestSpotMeta_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "spotMeta")

		assertKeysCovered(t, raw, &SpotMeta{})
	})
}

func TestSpotAssetCtx_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response ctx rows", func(t *testing.T) {
		var response []json.RawMessage
		require.NoError(t, json.Unmarshal(newTestLiveFixture(t, "spotMetaAndAssetCtxs"), &response))
		require.Len(t, response, 2)

		assertKeysCovered(t, response[1], &[]SpotAssetCtx{})
	})
}

func TestOutcomeMeta_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "outcomeMeta")

		assertKeysCovered(t, raw, &OutcomeMeta{})
	})
}

func TestOpenOrder_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "openOrders")

		assertKeysCovered(t, raw, &[]OpenOrder{})
	})
}

func TestFrontendOpenOrder_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "frontendOpenOrders")

		assertKeysCovered(t, raw, &[]FrontendOpenOrder{})
	})
}

func TestStakingDelegation_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "delegations")

		assertKeysCovered(t, raw, &[]StakingDelegation{})
	})
}

func TestStakingReward_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "delegatorRewards")

		assertKeysCovered(t, raw, &[]StakingReward{})
	})
}

func TestSubAccount_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "subAccounts")

		assertKeysCovered(t, raw, &[]SubAccount{})
	})
}

func TestExtraAgents_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "extraAgents")

		assertKeysCovered(t, raw, &[]ExtraAgents{})
	})
}

func TestBorrowLendUserState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "borrowLendUserState")

		assertKeysCovered(t, raw, &BorrowLendUserState{})
	})
}

func TestOrderQueryResult_Cloid_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "orderStatusCloid")

		assertKeysCovered(t, raw, &OrderQueryResult{})
	})
}

func TestMultiSigSigner_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "userToMultiSigSigners")

		assertKeysCovered(t, raw, &MultiSigSigner{})
	})
}

func TestDelegatorHistoryEntry_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "delegatorHistory")

		assertKeysCovered(t, raw, &[]DelegatorHistoryEntry{})
	})
}

func TestSpotDeployState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "spotDeployState")

		assertKeysCovered(t, raw, &SpotDeployState{})
	})
}

func TestTwapSliceFill_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "userTwapSliceFills")

		assertKeysCovered(t, raw, &[]TwapSliceFill{})
	})
}

func TestBorrowLendReserveState_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "borrowLendReserveState")

		assertKeysCovered(t, raw, &BorrowLendReserveState{})
	})
}

func TestOutcomeDeployerLimits_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "outcomeDeployerLimits")

		assertKeysCovered(t, raw, &OutcomeDeployerLimits{})
	})
}

func TestOutcomeTemplate_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "outcomeTemplates")

		assertKeysCovered(t, raw, &[]OutcomeTemplate{})
	})
}

func TestPerpAnnotation_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "perpAnnotation")

		assertKeysCovered(t, raw, &PerpAnnotation{})
	})
}

func TestPerpCategories_UnmarshalJSON(t *testing.T) {
	t.Run("decodes coin and category pairs", func(t *testing.T) {
		raw := newTestLiveFixture(t, "perpCategories")

		var got []Tuple2[string, string]
		require.NoError(t, json.Unmarshal(raw, &got))

		require.Len(t, got, 20)
		require.Equal(t, Tuple2[string, string]{First: "flx:BTC", Second: "crypto"}, got[0])
	})
}

func TestPerpConciseAnnotation_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "perpConciseAnnotations")

		assertKeysCovered(t, raw, &[]Tuple2[string, PerpConciseAnnotation]{})
	})
}

func TestSettledOutcome_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "settledOutcome")

		assertKeysCovered(t, raw, &SettledOutcome{})
	})
}

func TestSpotPairDeployAuctionStatus_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "spotPairDeployAuctionStatus")

		assertKeysCovered(t, raw, &PerpDeployAuctionStatus{})
	})
}

func TestUserFundingHistory_UnmarshalJSON(t *testing.T) {
	// captured from mainnet userFunding, 2026-11-28
	jsonData := `{"time":1795802400039,"hash":"0x0000000000000000000000000000000000000000000000000000000000000000","delta":{"type":"funding","coin":"BTC","usdc":"0.018294","szi":"-0.08169","fundingRate":"0.0000037383","nSamples":null}}`

	var funding UserFundingHistory
	err := json.Unmarshal([]byte(jsonData), &funding)
	require.NoError(t, err, "unmarshaling should not fail")

	assert.Equal(t, int64(1795802400039), funding.Time)
	assert.Equal(t, Delta{
		Type:        "funding",
		Coin:        "BTC",
		USDC:        "0.018294",
		Size:        "-0.08169",
		FundingRate: "0.0000037383",
	}, funding.Delta)

	assertKeysCovered(t, []byte(jsonData), &UserFundingHistory{})
}

func TestSpotUserState_PortfolioMargin_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "spotClearinghouseState_portfolioMargin")

		assertKeysCovered(t, raw, &SpotUserState{})
	})
}

func TestPerpDex_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "perpDexs")

		assertKeysCovered(t, raw, &[]*PerpDex{})
	})
}

func TestTokenDetail_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response", func(t *testing.T) {
		raw := newTestLiveFixture(t, "tokenDetails")

		assertKeysCovered(t, raw, &TokenDetail{})
	})
}

func TestAssetCtx_UnmarshalJSON(t *testing.T) {
	t.Run("covers every key of the API response ctx rows", func(t *testing.T) {
		var response []json.RawMessage
		require.NoError(t, json.Unmarshal(newTestLiveFixture(t, "metaAndAssetCtxs"), &response))
		require.Len(t, response, 2)

		assertKeysCovered(t, response[1], &[]AssetCtx{})
	})
}

func TestInfoResponses_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		fixture string
		target  any
	}{
		{"recentTrades", &[]Trade{}},
		{"twapHistory", &[]WsTwapHistory{}},
		{"userTwapSliceFillsByTime", &[]TwapSliceFill{}},
		{"subAccounts2", &[]SubAccount2{}},
		{"validatorSummaries", &[]ValidatorSummary{}},
		{"leadingVaults", &[]LeadingVault{}},
		{"legalCheck", &LegalCheck{}},
		{"preTransferCheck", &PreTransferCheck{}},
		{"exchangeStatus", &ExchangeStatus{}},
		{"maxMarketOrderNtls", &[]Tuple2[int, string]{}},
		{"usdcRouting", &UsdcRouting{}},
		{"gossipRootIps", &[]string{}},
	}
	for _, tc := range tests {
		t.Run(tc.fixture+" covers every key of the API response", func(t *testing.T) {
			raw := newTestLiveFixture(t, tc.fixture)

			assertKeysCovered(t, raw, tc.target)
		})
	}
}
