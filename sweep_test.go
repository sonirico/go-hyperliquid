//go:build sweep

package hyperliquid

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

// sweepTarget decodes every payload captured for one info request type or one
// websocket channel. pick returns the parts of the payload the struct models,
// for responses that wrap them in tuples.
type sweepTarget struct {
	dir  string
	new  func() any
	pick func(payload any) []any
}

func sweepWhole(payload any) []any {
	return []any{payload}
}

func sweepElements(payload any) []any {
	elements, ok := payload.([]any)
	if !ok {
		return nil
	}
	return elements
}

func sweepIndex(i int) func(any) []any {
	return func(payload any) []any {
		elements := sweepElements(payload)
		if len(elements) <= i {
			return nil
		}
		return []any{elements[i]}
	}
}

func sweepField(name string) func(any) []any {
	return func(payload any) []any {
		object, ok := payload.(map[string]any)
		if !ok {
			return nil
		}
		return []any{object[name]}
	}
}

// sweepEach applies next to every part that pick returns.
func sweepEach(pick, next func(any) []any) func(any) []any {
	return func(payload any) []any {
		var parts []any
		for _, part := range pick(payload) {
			parts = append(parts, next(part)...)
		}
		return parts
	}
}

// sweepSeconds returns the second element of every [first, second] tuple.
var sweepSeconds = sweepEach(sweepElements, sweepIndex(1))

func sweepTargets() []sweepTarget {
	return []sweepTarget{
		{"info/meta", func() any { return &[]AssetInfo{} }, sweepField("universe")},
		{
			"info/allPerpMetas",
			func() any { return &[]AssetInfo{} },
			sweepEach(sweepElements, sweepField("universe")),
		},
		{
			"info/metaAndAssetCtxs",
			func() any { return &[]AssetInfo{} },
			sweepEach(sweepIndex(0), sweepField("universe")),
		},
		{"info/metaAndAssetCtxs", func() any { return &[]AssetCtx{} }, sweepIndex(1)},
		{"info/spotMeta", func() any { return &SpotMeta{} }, sweepWhole},
		{"info/spotMetaAndAssetCtxs", func() any { return &SpotMeta{} }, sweepIndex(0)},
		{"info/spotMetaAndAssetCtxs", func() any { return &[]SpotAssetCtx{} }, sweepIndex(1)},
		{"info/clearinghouseState", func() any { return &UserState{} }, sweepWhole},
		{"info/spotClearinghouseState", func() any { return &SpotUserState{} }, sweepWhole},
		{"info/openOrders", func() any { return &[]OpenOrder{} }, sweepWhole},
		{"info/frontendOpenOrders", func() any { return &[]FrontendOpenOrder{} }, sweepWhole},
		{"info/userFills", func() any { return &[]Fill{} }, sweepWhole},
		{"info/userFillsByTime", func() any { return &[]Fill{} }, sweepWhole},
		{"info/historicalOrders", func() any { return &[]OrderQueryResponse{} }, sweepWhole},
		{"info/orderStatus", func() any { return &OrderQueryResult{} }, sweepWhole},
		{"info/fundingHistory", func() any { return &[]FundingHistory{} }, sweepWhole},
		{"info/userFunding", func() any { return &[]UserFundingHistory{} }, sweepWhole},
		{
			"info/userNonFundingLedgerUpdates",
			func() any { return &[]UserNonFundingLedgerUpdates{} },
			sweepWhole,
		},
		{"info/l2Book", func() any { return &L2Book{} }, sweepWhole},
		{"info/candleSnapshot", func() any { return &[]Candle{} }, sweepWhole},
		{"info/userFees", func() any { return &UserFees{} }, sweepWhole},
		{"info/activeAssetData", func() any { return &UserActiveAssetData{} }, sweepWhole},
		{"info/delegatorSummary", func() any { return &StakingSummary{} }, sweepWhole},
		{"info/delegations", func() any { return &[]StakingDelegation{} }, sweepWhole},
		{"info/delegatorRewards", func() any { return &[]StakingReward{} }, sweepWhole},
		{"info/delegatorHistory", func() any { return &[]DelegatorHistoryEntry{} }, sweepWhole},
		{"info/referral", func() any { return &ReferralState{} }, sweepWhole},
		{"info/subAccounts", func() any { return &[]SubAccount{} }, sweepWhole},
		{"info/userToMultiSigSigners", func() any { return &MultiSigSigner{} }, sweepWhole},
		{"info/perpDexs", func() any { return &PerpDex{} }, sweepElements},
		{"info/tokenDetails", func() any { return &TokenDetail{} }, sweepWhole},
		{"info/perpDexLimits", func() any { return &PerpDexLimits{} }, sweepWhole},
		{"info/perpDexStatus", func() any { return &PerpDexStatus{} }, sweepWhole},
		{
			"info/perpDeployAuctionStatus",
			func() any { return &PerpDeployAuctionStatus{} },
			sweepWhole,
		},
		{
			"info/spotPairDeployAuctionStatus",
			func() any { return &PerpDeployAuctionStatus{} },
			sweepWhole,
		},
		{"info/userTwapSliceFills", func() any { return &[]TwapSliceFill{} }, sweepWhole},
		{"info/spotDeployState", func() any { return &SpotDeployState{} }, sweepWhole},
		{"info/perpAnnotation", func() any { return &PerpAnnotation{} }, sweepWhole},
		{"info/portfolio", func() any { return &AccountHistory{} }, sweepSeconds},
		{"info/userVaultEquities", func() any { return &[]VaultEquity{} }, sweepWhole},
		{"info/vaultDetails", func() any { return &VaultDetails{} }, sweepWhole},
		{
			"info/vaultDetails",
			func() any { return &AccountHistory{} },
			sweepEach(sweepField("portfolio"), sweepSeconds),
		},
		{"info/outcomeMeta", func() any { return &OutcomeMeta{} }, sweepWhole},
		{
			"info/allBorrowLendReserveStates",
			func() any { return &BorrowLendReserveState{} },
			sweepSeconds,
		},
		{"info/borrowLendUserState", func() any { return &BorrowLendUserState{} }, sweepWhole},
		{
			"info/borrowLendUserState",
			func() any { return &BorrowLendTokenState{} },
			sweepEach(sweepField("tokenToState"), sweepSeconds),
		},
		{"info/userRateLimit", func() any { return &UserRateLimit{} }, sweepWhole},
		{"info/userRole", func() any { return &UserRole{} }, sweepWhole},
		{"info/extraAgents", func() any { return &[]ExtraAgents{} }, sweepWhole},
		{
			"info/predictedFundings",
			func() any { return &PredictedFunding{} },
			sweepEach(sweepSeconds, sweepSeconds),
		},
		{"info/recentTrades", func() any { return &[]Trade{} }, sweepWhole},
		{"info/twapHistory", func() any { return &[]WsTwapHistory{} }, sweepWhole},
		{"info/userTwapSliceFillsByTime", func() any { return &[]TwapSliceFill{} }, sweepWhole},
		{"info/subAccounts2", func() any { return &[]SubAccount2{} }, sweepWhole},
		{"info/validatorSummaries", func() any { return &[]ValidatorSummary{} }, sweepWhole},
		{"info/leadingVaults", func() any { return &[]LeadingVault{} }, sweepWhole},
		{"info/legalCheck", func() any { return &LegalCheck{} }, sweepWhole},
		{"info/preTransferCheck", func() any { return &PreTransferCheck{} }, sweepWhole},
		{"info/exchangeStatus", func() any { return &ExchangeStatus{} }, sweepWhole},
		{"info/usdcRouting", func() any { return &UsdcRouting{} }, sweepWhole},

		{"ws/orderUpdates", func() any { return &[]WsOrder{} }, sweepWhole},
		{"ws/user", func() any { return &UserEvents{} }, sweepWhole},
		{"ws/userFills", func() any { return &WsOrderFills{} }, sweepWhole},
		{"ws/openOrders", func() any { return &OpenOrders{} }, sweepWhole},
		{"ws/clearinghouseState", func() any { return &ClearinghouseStateMessage{} }, sweepWhole},
		{"ws/spotState", func() any { return &WsSpotState{} }, sweepWhole},
		{"ws/webData3", func() any { return &WebData3{} }, sweepWhole},
		{"ws/twapStates", func() any { return &TwapStates{} }, sweepWhole},
		{"ws/userFundings", func() any { return &UserFundings{} }, sweepWhole},
		{
			"ws/userNonFundingLedgerUpdates",
			func() any { return &WsUserNonFundingLedgerUpdates{} },
			sweepWhole,
		},
		{"ws/userTwapSliceFills", func() any { return &WsUserTwapSliceFills{} }, sweepWhole},
		{"ws/userTwapHistory", func() any { return &WsUserTwapHistory{} }, sweepWhole},
		{
			"ws/allDexsClearinghouseState",
			func() any { return &WsAllDexsClearinghouseState{} },
			sweepWhole,
		},
		{"ws/activeAssetData", func() any { return &UserActiveAssetData{} }, sweepWhole},
		{"ws/userHistoricalOrders", func() any { return &WsUserHistoricalOrders{} }, sweepWhole},
		{"ws/assetCtxs", func() any { return &WsAssetCtxs{} }, sweepWhole},
		{"ws/spotAssetCtxs", func() any { return &WsSpotAssetCtxs{} }, sweepWhole},
	}
}

// TestSweep decodes the payloads that scripts/sweep.py captured from mainnet
// and fails listing every JSON key a struct drops. A fixture holds one
// payload; this holds the payloads of many accounts, so it finds the fields
// that only some rows carry.
func TestSweep(t *testing.T) {
	root := os.Getenv("SWEEP_DIR")
	require.NotEmpty(t, root, "SWEEP_DIR must be the output directory of scripts/sweep.py")

	for _, target := range sweepTargets() {
		t.Run(fmt.Sprintf("%s as %T", target.dir, target.new()), func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(root, target.dir, "*.json"))
			require.NoError(t, err)
			if len(files) == 0 {
				t.Skip("no payload captured")
			}

			dropped := make(map[string]struct{})
			for _, file := range files {
				raw, err := os.ReadFile(file)
				require.NoError(t, err)
				var payload any
				require.NoError(t, json.Unmarshal(raw, &payload))
				for _, part := range target.pick(payload) {
					if part == nil {
						continue
					}
					encoded, err := json.Marshal(part)
					require.NoError(t, err)
					paths, err := uncoveredKeyPaths(encoded, target.new())
					require.NoErrorf(t, err, "decode %s", file)
					for _, path := range paths {
						dropped[path] = struct{}{}
					}
				}
			}

			paths := make([]string, 0, len(dropped))
			for path := range dropped {
				paths = append(paths, path)
			}
			sort.Strings(paths)
			require.Empty(t, paths, "keys present in live payloads and lost by the struct")
		})
	}
}
