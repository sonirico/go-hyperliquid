package hyperliquid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// newInfoTestServer serves a single /info request: it records the request body
// and answers with response.
func newInfoTestServer(t *testing.T, response string) (*Info, *map[string]any) {
	t.Helper()

	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/info", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)

	// Pass empty metadata so NewInfo doesn't query meta and spotMeta first.
	info, err := NewInfo(context.TODO(), server.URL, true, &Meta{}, &SpotMeta{}, nil)
	require.NoError(t, err)
	return info, &got
}

func TestUserRateLimit(t *testing.T) {
	info, req := newInfoTestServer(
		t,
		`{"cumVlm":"2854574.593578","nRequestsUsed":2890,"nRequestsCap":2864574,"nRequestsSurplus":0}`,
	)

	res, err := info.UserRateLimit(context.TODO(), "0x0000000000000000000000000000000000000001")
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"type": "userRateLimit",
		"user": "0x0000000000000000000000000000000000000001",
	}, *req)
	require.Equal(t, &UserRateLimit{
		CumVlm:           "2854574.593578",
		NRequestsUsed:    2890,
		NRequestsCap:     2864574,
		NRequestsSurplus: 0,
	}, res)
}

func TestUserRole(t *testing.T) {
	const user = "0x0000000000000000000000000000000000000001"

	tests := []struct {
		name     string
		response string
		want     UserRole
	}{
		{"user", `{"role":"user"}`, UserRole{Role: UserRoleUser}},
		{"missing", `{"role":"missing"}`, UserRole{Role: UserRoleMissing}},
		{"vault", `{"role":"vault"}`, UserRole{Role: UserRoleVault}},
		{
			"agent",
			`{"role":"agent","data":{"user":"0x0000000000000000000000000000000000000002"}}`,
			UserRole{
				Role: UserRoleAgent,
				Data: &UserRoleData{User: "0x0000000000000000000000000000000000000002"},
			},
		},
		{
			"subAccount",
			`{"role":"subAccount","data":{"master":"0x0000000000000000000000000000000000000003"}}`,
			UserRole{
				Role: UserRoleSubAccount,
				Data: &UserRoleData{Master: "0x0000000000000000000000000000000000000003"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, req := newInfoTestServer(t, tt.response)

			res, err := info.UserRole(context.TODO(), user)
			require.NoError(t, err)
			require.Equal(t, map[string]any{"type": "userRole", "user": user}, *req)
			require.Equal(t, &tt.want, res)
		})
	}
}

func TestMaxBuilderFee(t *testing.T) {
	info, req := newInfoTestServer(t, `1`)

	res, err := info.MaxBuilderFee(
		context.TODO(),
		"0x0000000000000000000000000000000000000001",
		"0x0000000000000000000000000000000000000002",
	)
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"type":    "maxBuilderFee",
		"user":    "0x0000000000000000000000000000000000000001",
		"builder": "0x0000000000000000000000000000000000000002",
	}, *req)
	require.Equal(t, 1, res)
}

func TestPredictedFundings(t *testing.T) {
	info, req := newInfoTestServer(t, `[
		["AVAX", [
			["BinPerp", {"fundingRate": "0.0001", "nextFundingTime": 1733961600000, "fundingIntervalHours": 8}],
			["HlPerp", {"fundingRate": "0.0000125", "nextFundingTime": 1733958000000, "fundingIntervalHours": 1}],
			["BybitPerp", null]
		]],
		["BTC", [
			["HlPerp", {"fundingRate": "0.00001", "nextFundingTime": 1733958000000}]
		]]
	]`)

	res, err := info.PredictedFundings(context.TODO())
	require.NoError(t, err)
	require.Equal(t, map[string]any{"type": "predictedFundings"}, *req)

	eight, one := 8, 1
	require.Equal(t, []CoinPredictedFundings{
		{
			Coin: "AVAX",
			Venues: []VenuePredictedFunding{
				{Venue: "BinPerp", Funding: &PredictedFunding{
					FundingRate: "0.0001", NextFundingTime: 1733961600000, FundingIntervalHours: &eight,
				}},
				{Venue: "HlPerp", Funding: &PredictedFunding{
					FundingRate: "0.0000125", NextFundingTime: 1733958000000, FundingIntervalHours: &one,
				}},
				{Venue: "BybitPerp", Funding: nil},
			},
		},
		{
			Coin: "BTC",
			Venues: []VenuePredictedFunding{
				{Venue: "HlPerp", Funding: &PredictedFunding{
					FundingRate: "0.00001", NextFundingTime: 1733958000000,
				}},
			},
		},
	}, res)
}

func TestPredictedFundings_InvalidResponse(t *testing.T) {
	info, _ := newInfoTestServer(t, `[["AVAX"]]`)

	_, err := info.PredictedFundings(context.TODO())
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to unmarshal predicted fundings")
}

func TestQueryVaultDetails_OmitsEmptyUser(t *testing.T) {
	const vault = "0xdfc24b077bc1425ad1dea75bcb6f8158e10df303"

	info, req := newInfoTestServer(t, `{}`)

	_, err := info.QueryVaultDetails(context.TODO(), vault, "")
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type":         "vaultDetails",
		"vaultAddress": vault,
	}, *req)
}

func TestInfo_DelegatorHistory(t *testing.T) {
	const user = "0x000000000056f99d36b6f2e0c51fd41496bbacb8"

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "delegatorHistory")))

	history, err := info.DelegatorHistory(context.TODO(), user)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "delegatorHistory",
		"user": user,
	}, *req)
	require.Len(t, history, 20)
}

func TestInfo_SpotDeployState(t *testing.T) {
	const user = "0x1feb03de56381d4408701b3a6ec4c0c292b5da4f"

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "spotDeployState")))

	state, err := info.SpotDeployState(context.TODO(), user)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "spotDeployState",
		"user": user,
	}, *req)
	require.Len(t, state.States, 1)
}

func TestInfo_UserTwapSliceFills(t *testing.T) {
	const user = "0xdcea581d9d582a0053261bbab53604066f293c74"

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "userTwapSliceFills")))

	fills, err := info.UserTwapSliceFills(context.TODO(), user)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "userTwapSliceFills",
		"user": user,
	}, *req)
	require.Len(t, fills, 20)
}

func TestInfo_BorrowLendReserveState(t *testing.T) {
	const token = 0

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "borrowLendReserveState")))

	state, err := info.BorrowLendReserveState(context.TODO(), token)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type":  "borrowLendReserveState",
		"token": float64(token),
	}, *req)
	require.Equal(t, "1.0", state.OraclePx)
}

func TestInfo_OutcomeDeployerLimits(t *testing.T) {
	const venue = "skew"

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "outcomeDeployerLimits")))

	limits, err := info.OutcomeDeployerLimits(context.TODO(), venue)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type":  "outcomeDeployerLimits",
		"venue": venue,
	}, *req)
	require.Equal(t, 968, limits.NDailyOutcomesRemaining)
}

func TestInfo_OutcomeTemplates(t *testing.T) {
	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "outcomeTemplates")))

	templates, err := info.OutcomeTemplates(context.TODO())
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "outcomeTemplates",
	}, *req)
	require.Len(t, templates, 10)
}

func TestInfo_PerpAnnotation(t *testing.T) {
	const coin = "io:AAPL"

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "perpAnnotation")))

	annotation, err := info.PerpAnnotation(context.TODO(), coin)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "perpAnnotation",
		"coin": coin,
	}, *req)
	require.Equal(t, "stocks", annotation.Category)
}

func TestInfo_PerpAnnotation_Null(t *testing.T) {
	info, _ := newInfoTestServer(t, "null")

	annotation, err := info.PerpAnnotation(context.TODO(), "BTC")
	require.NoError(t, err)

	require.Nil(t, annotation)
}

func TestInfo_PerpCategories(t *testing.T) {
	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "perpCategories")))

	categories, err := info.PerpCategories(context.TODO())
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "perpCategories",
	}, *req)
	require.Len(t, categories, 20)
}

func TestInfo_PerpConciseAnnotations(t *testing.T) {
	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "perpConciseAnnotations")))

	annotations, err := info.PerpConciseAnnotations(context.TODO())
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "perpConciseAnnotations",
	}, *req)
	require.Len(t, annotations, 20)
}

func TestInfo_PerpsAtOpenInterestCap(t *testing.T) {
	t.Run("sends only the type without a dex", func(t *testing.T) {
		info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "perpsAtOpenInterestCap")))

		coins, err := info.PerpsAtOpenInterestCap(context.TODO())
		require.NoError(t, err)

		require.Equal(t, map[string]any{"type": "perpsAtOpenInterestCap"}, *req)
		require.Equal(t, "ACE", coins[0])
		require.Len(t, coins, 9)
	})

	t.Run("sends the dex when given", func(t *testing.T) {
		info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "perpsAtOpenInterestCap")))

		_, err := info.PerpsAtOpenInterestCap(context.TODO(), "flx")
		require.NoError(t, err)

		require.Equal(t, map[string]any{
			"type": "perpsAtOpenInterestCap",
			"dex":  "flx",
		}, *req)
	})
}

func TestInfo_SettledOutcome(t *testing.T) {
	const outcome = 0

	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "settledOutcome")))

	settled, err := info.SettledOutcome(context.TODO(), outcome)
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type":    "settledOutcome",
		"outcome": float64(outcome),
	}, *req)
	require.Equal(t, "price:78212.4", settled.Details)
}

func TestInfo_SpotPairDeployAuctionStatus(t *testing.T) {
	info, req := newInfoTestServer(t, string(newTestLiveFixture(t, "spotPairDeployAuctionStatus")))

	status, err := info.SpotPairDeployAuctionStatus(context.TODO())
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"type": "spotPairDeployAuctionStatus",
	}, *req)
	require.Equal(t, "500.0", status.StartGas)
}

func TestInfoRequests(t *testing.T) {
	const (
		user   = "0x0000000000000000000000000000000000000001"
		source = "0x0000000000000000000000000000000000000002"
	)
	endTime := int64(20)

	tests := []struct {
		name     string
		response string
		call     func(info *Info) (any, error)
		request  map[string]any
		want     any
	}{
		{
			name:     "recentTrades",
			response: `[{"coin":"BTC","side":"B","px":"1","sz":"2","time":3,"hash":"0x0","tid":4,"users":["0xa","0xb"]}]`,
			call:     func(info *Info) (any, error) { return info.RecentTrades(context.TODO(), "BTC") },
			request:  map[string]any{"type": "recentTrades", "coin": "BTC"},
			want: []Trade{
				{
					Coin:  "BTC",
					Side:  "B",
					Px:    "1",
					Sz:    "2",
					Time:  3,
					Hash:  "0x0",
					Tid:   4,
					Users: []string{"0xa", "0xb"},
				},
			},
		},
		{
			name:     "twapHistory",
			response: `[{"time":1,"state":{"coin":"ETH"},"status":{"status":"activated"},"twapId":7}]`,
			call:     func(info *Info) (any, error) { return info.TwapHistory(context.TODO(), user) },
			request:  map[string]any{"type": "twapHistory", "user": user},
			want: []WsTwapHistory{
				{
					Time:   1,
					State:  TwapState{Coin: "ETH"},
					Status: WsTwapStatus{Status: "activated"},
					TwapId: 7,
				},
			},
		},
		{
			name:     "userTwapSliceFillsByTime",
			response: `[{"fill":{"coin":"ETH"},"twapId":7}]`,
			call: func(info *Info) (any, error) {
				return info.UserTwapSliceFillsByTime(context.TODO(), user, 10, &endTime)
			},
			request: map[string]any{
				"type": "userTwapSliceFillsByTime", "user": user, "startTime": float64(10), "endTime": float64(20),
			},
			want: []TwapSliceFill{{Fill: Fill{Coin: "ETH"}, TwapId: 7}},
		},
		{
			name:     "subAccounts2",
			response: `[{"name":"a","subAccountUser":"0xa","master":"0xb","dexToClearinghouseState":[["",{"withdrawable":"1"}]],"spotState":{"balances":[]},"abstraction":"unifiedAccount"}]`,
			call:     func(info *Info) (any, error) { return info.QuerySubAccounts2(context.TODO(), user) },
			request:  map[string]any{"type": "subAccounts2", "user": user},
			want: []SubAccount2{{
				Name: "a", SubAccountUser: "0xa", Master: "0xb",
				DexToClearinghouseState: []Tuple2[string, UserState]{
					{First: "", Second: UserState{Withdrawable: "1"}},
				},
				SpotState:   SpotUserState{Balances: []SpotBalance{}},
				Abstraction: "unifiedAccount",
			}},
		},
		{
			name:     "subAccounts2 without sub-accounts",
			response: `null`,
			call:     func(info *Info) (any, error) { return info.QuerySubAccounts2(context.TODO(), user) },
			request:  map[string]any{"type": "subAccounts2", "user": user},
			want:     []SubAccount2(nil),
		},
		{
			name:     "validatorSummaries",
			response: `[{"validator":"0xa","stake":5,"unjailableAfter":null,"stats":[["day",{"uptimeFraction":"1.0","predictedApr":"0.02","nSamples":3}]]}]`,
			call:     func(info *Info) (any, error) { return info.ValidatorSummaries(context.TODO()) },
			request:  map[string]any{"type": "validatorSummaries"},
			want: []ValidatorSummary{{
				Validator: "0xa", Stake: 5,
				Stats: []Tuple2[string, ValidatorSummaryStats]{{
					First: "day",
					Second: ValidatorSummaryStats{
						UptimeFraction: "1.0",
						PredictedApr:   "0.02",
						NSamples:       3,
					},
				}},
			}},
		},
		{
			name:     "leadingVaults",
			response: `[{"address":"0xa","name":"v"}]`,
			call:     func(info *Info) (any, error) { return info.LeadingVaults(context.TODO(), user) },
			request:  map[string]any{"type": "leadingVaults", "user": user},
			want:     []LeadingVault{{Address: "0xa", Name: "v"}},
		},
		{
			name:     "legalCheck",
			response: `{"acceptedTerms":true,"userAllowed":true,"restrictions":"o"}`,
			call:     func(info *Info) (any, error) { return info.LegalCheck(context.TODO(), user) },
			request:  map[string]any{"type": "legalCheck", "user": user},
			want:     &LegalCheck{AcceptedTerms: true, UserAllowed: true, Restrictions: "o"},
		},
		{
			name:     "preTransferCheck",
			response: `{"isSanctioned":false,"userExists":true,"fee":"0.0","userHasSentTx":true}`,
			call:     func(info *Info) (any, error) { return info.PreTransferCheck(context.TODO(), user, source) },
			request:  map[string]any{"type": "preTransferCheck", "user": user, "source": source},
			want:     &PreTransferCheck{UserExists: true, Fee: "0.0", UserHasSentTx: true},
		},
		{
			name:     "exchangeStatus",
			response: `{"specialStatuses":null,"time":5}`,
			call:     func(info *Info) (any, error) { return info.ExchangeStatus(context.TODO()) },
			request:  map[string]any{"type": "exchangeStatus"},
			want:     &ExchangeStatus{Time: 5},
		},
		{
			name:     "maxMarketOrderNtls",
			response: `[[25,"30000000.0"]]`,
			call:     func(info *Info) (any, error) { return info.MaxMarketOrderNtls(context.TODO()) },
			request:  map[string]any{"type": "maxMarketOrderNtls"},
			want:     []Tuple2[int, string]{{First: 25, Second: "30000000.0"}},
		},
		{
			name:     "usdcRouting",
			response: `{"depositRoute":"cctp","withdrawalRoute":"cctp"}`,
			call:     func(info *Info) (any, error) { return info.UsdcRouting(context.TODO()) },
			request:  map[string]any{"type": "usdcRouting"},
			want:     &UsdcRouting{DepositRoute: "cctp", WithdrawalRoute: "cctp"},
		},
		{
			name:     "isVip",
			response: `true`,
			call:     func(info *Info) (any, error) { return info.IsVip(context.TODO(), user) },
			request:  map[string]any{"type": "isVip", "user": user},
			want:     true,
		},
		{
			name:     "gossipRootIps",
			response: `["1.2.3.4"]`,
			call:     func(info *Info) (any, error) { return info.GossipRootIps(context.TODO()) },
			request:  map[string]any{"type": "gossipRootIps"},
			want:     []string{"1.2.3.4"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			info, req := newInfoTestServer(t, tc.response)

			got, err := tc.call(info)

			require.NoError(t, err)
			require.Equal(t, tc.request, *req)
			require.Equal(t, tc.want, got)
		})
	}
}
