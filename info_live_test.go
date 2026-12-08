//go:build live

package hyperliquid

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	// liveUser is the HLP vault: a public account with fills, funding and orders.
	liveUser     = "0xdfc24b077bc1425ad1dea75bcb6f8158e10df303"
	liveDex      = "xyz"
	liveDexCoin  = "xyz:XYZ100"
	liveSpotCoin = "@107"
	liveToken    = "0x0d01dc56dcaaca66ad901c959b4011ec"
	liveVenue    = "out"
)

type liveInfoRow struct {
	// method is the name of the Info method the row calls.
	method string
	// empty says why mainnet may answer this row with nothing.
	empty string
	call  func(ctx context.Context, info *Info) (any, error)
}

// trader is an account with orders and fills, staker one with delegations.
func liveInfoRows(trader, staker string) []liveInfoRow {
	dayAgo := time.Now().Add(-24 * time.Hour).UnixMilli()
	monthAgo := time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	now := time.Now().UnixMilli()
	dex := liveDex

	return []liveInfoRow{
		{
			method: "Meta",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.Meta(ctx) },
		},
		{
			method: "Meta",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.Meta(ctx, liveDex) },
		},
		{
			method: "SpotMeta",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.SpotMeta(ctx) },
		},
		{
			method: "AllPerpMetas",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.AllPerpMetas(ctx) },
		},
		{
			method: "UserState",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.UserState(ctx, liveUser) },
		},
		{method: "UserState", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserState(ctx, liveUser, liveDex)
		}},
		{method: "SpotUserState", call: func(ctx context.Context, info *Info) (any, error) {
			return info.SpotUserState(ctx, liveUser)
		}},
		{method: "OpenOrders", call: func(ctx context.Context, info *Info) (any, error) {
			return info.OpenOrders(ctx, trader)
		}},
		{method: "FrontendOpenOrders", call: func(ctx context.Context, info *Info) (any, error) {
			return info.FrontendOpenOrders(ctx, trader)
		}},
		{
			method: "AllMids",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.AllMids(ctx) },
		},
		{
			method: "AllMids",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.AllMids(ctx, liveDex) },
		},
		{method: "UserFills", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserFills(ctx, UserFillsParams{Address: trader})
		}},
		{method: "HistoricalOrders", call: func(ctx context.Context, info *Info) (any, error) {
			return info.HistoricalOrders(ctx, trader)
		}},
		{method: "UserFillsByTime", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserFillsByTime(ctx, trader, dayAgo, nil, nil, nil)
		}},
		{method: "MetaAndAssetCtxs", call: func(ctx context.Context, info *Info) (any, error) {
			return info.MetaAndAssetCtxs(ctx, MetaAndAssetCtxsParams{})
		}},
		{method: "MetaAndAssetCtxs", call: func(ctx context.Context, info *Info) (any, error) {
			return info.MetaAndAssetCtxs(ctx, MetaAndAssetCtxsParams{Dex: &dex})
		}},
		{method: "SpotMetaAndAssetCtxs", call: func(ctx context.Context, info *Info) (any, error) {
			return info.SpotMetaAndAssetCtxs(ctx)
		}},
		{method: "FundingHistory", call: func(ctx context.Context, info *Info) (any, error) {
			return info.FundingHistory(ctx, "BTC", dayAgo, nil)
		}},
		{method: "UserFundingHistory", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserFundingHistory(ctx, trader, dayAgo, nil)
		}},
		{
			method: "UserNonFundingLedgerUpdates",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserNonFundingLedgerUpdates(ctx, liveUser, 0, nil)
			},
		},
		{method: "L2Snapshot", call: func(ctx context.Context, info *Info) (any, error) {
			return info.L2Snapshot(ctx, "BTC")
		}},
		{method: "L2Snapshot", call: func(ctx context.Context, info *Info) (any, error) {
			return info.L2Snapshot(ctx, liveSpotCoin)
		}},
		{method: "CandlesSnapshot", call: func(ctx context.Context, info *Info) (any, error) {
			return info.CandlesSnapshot(ctx, "BTC", "1h", dayAgo, now)
		}},
		{
			method: "UserFees",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.UserFees(ctx, liveUser) },
		},
		{method: "UserActiveAssetData", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserActiveAssetData(ctx, liveUser, "BTC")
		}},
		{method: "UserStakingSummary", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserStakingSummary(ctx, staker)
		}},
		{
			method: "UserStakingDelegations",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserStakingDelegations(ctx, staker)
			},
		},
		{method: "UserStakingRewards", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserStakingRewards(ctx, staker)
		}},
		{method: "DelegatorHistory", call: func(ctx context.Context, info *Info) (any, error) {
			return info.DelegatorHistory(ctx, staker)
		}},
		{method: "QueryOrderByOid", call: func(ctx context.Context, info *Info) (any, error) {
			return info.QueryOrderByOid(ctx, liveUser, 1)
		}},
		{method: "QueryOrderByCloid", call: func(ctx context.Context, info *Info) (any, error) {
			return info.QueryOrderByCloid(ctx, liveUser, goldenCloid)
		}},
		{method: "QueryReferralState", call: func(ctx context.Context, info *Info) (any, error) {
			return info.QueryReferralState(ctx, liveUser)
		}},
		{
			method: "QuerySubAccounts",
			empty:  "no public account with sub-accounts is known",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QuerySubAccounts(ctx, liveUser)
			},
		},
		{
			method: "QueryUserToMultiSigSigners",
			empty:  "the account is not a multi-sig user",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserToMultiSigSigners(ctx, liveUser)
			},
		},
		{
			method: "PerpDexs",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.PerpDexs(ctx) },
		},
		{method: "TokenDetails", call: func(ctx context.Context, info *Info) (any, error) {
			return info.TokenDetails(ctx, liveToken)
		}},
		{method: "PerpDexLimits", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PerpDexLimits(ctx, liveDex)
		}},
		{method: "PerpDexStatus", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PerpDexStatus(ctx, liveDex)
		}},
		{
			method: "PerpDeployAuctionStatus",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.PerpDeployAuctionStatus(ctx)
			},
		},
		{
			method: "UserTwapSliceFills",
			empty:  "the account runs no TWAP",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserTwapSliceFills(ctx, liveUser)
			},
		},
		{method: "SpotDeployState", call: func(ctx context.Context, info *Info) (any, error) {
			return info.SpotDeployState(ctx, liveUser)
		}},
		{
			method: "BorrowLendReserveState",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.BorrowLendReserveState(ctx, 0)
			},
		},
		{method: "OutcomeDeployerLimits", call: func(ctx context.Context, info *Info) (any, error) {
			return info.OutcomeDeployerLimits(ctx, liveVenue)
		}},
		{method: "OutcomeTemplates", call: func(ctx context.Context, info *Info) (any, error) {
			return info.OutcomeTemplates(ctx)
		}},
		{method: "PerpAnnotation", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PerpAnnotation(ctx, liveDexCoin)
		}},
		{method: "PerpCategories", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PerpCategories(ctx)
		}},
		{
			method: "PerpConciseAnnotations",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.PerpConciseAnnotations(ctx)
			},
		},
		{
			method: "PerpsAtOpenInterestCap",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.PerpsAtOpenInterestCap(ctx)
			},
		},
		{method: "SettledOutcome", call: func(ctx context.Context, info *Info) (any, error) {
			return info.SettledOutcome(ctx, 0)
		}},
		{
			method: "SpotPairDeployAuctionStatus",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.SpotPairDeployAuctionStatus(ctx)
			},
		},
		{
			method: "Portfolio",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.Portfolio(ctx, liveUser) },
		},
		{
			method: "QueryUserAbstractionState",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserAbstractionState(ctx, liveUser)
			},
		},
		{
			method: "QueryUserVaultEquities",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserVaultEquities(ctx, liveUser)
			},
		},
		{method: "QueryVaultDetails", call: func(ctx context.Context, info *Info) (any, error) {
			return info.QueryVaultDetails(ctx, liveUser, "")
		}},
		{
			method: "OutcomeMeta",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.OutcomeMeta(ctx) },
		},
		{
			method: "AllBorrowLendReserveStates",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.AllBorrowLendReserveStates(ctx)
			},
		},
		{method: "BorrowLendUserState", call: func(ctx context.Context, info *Info) (any, error) {
			return info.BorrowLendUserState(ctx, liveUser)
		}},
		{
			method: "ApprovedBuilders",
			empty:  "the account approved no builder",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.ApprovedBuilders(ctx, liveUser)
			},
		},
		{method: "UserRateLimit", call: func(ctx context.Context, info *Info) (any, error) {
			return info.UserRateLimit(ctx, liveUser)
		}},
		{
			method: "UserRole",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.UserRole(ctx, liveUser) },
		},
		{method: "MaxBuilderFee", call: func(ctx context.Context, info *Info) (any, error) {
			return info.MaxBuilderFee(ctx, liveUser, liveUser)
		}},
		{method: "PredictedFundings", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PredictedFundings(ctx)
		}},
		{
			method: "ExtraAgents",
			empty:  "the account has no API wallet",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.ExtraAgents(ctx, liveUser)
			},
		},
		{method: "RecentTrades", call: func(ctx context.Context, info *Info) (any, error) {
			return info.RecentTrades(ctx, "BTC")
		}},
		{
			method: "TwapHistory",
			empty:  "the account runs no TWAP",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.TwapHistory(ctx, liveUser)
			},
		},
		{
			method: "QuerySubAccounts2",
			empty:  "no public account with sub-accounts is known",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QuerySubAccounts2(ctx, liveUser)
			},
		},
		{method: "ValidatorSummaries", call: func(ctx context.Context, info *Info) (any, error) {
			return info.ValidatorSummaries(ctx)
		}},
		{method: "LeadingVaults", call: func(ctx context.Context, info *Info) (any, error) {
			return info.LeadingVaults(ctx, liveUser)
		}},
		{method: "LegalCheck", call: func(ctx context.Context, info *Info) (any, error) {
			return info.LegalCheck(ctx, liveUser)
		}},
		{method: "PreTransferCheck", call: func(ctx context.Context, info *Info) (any, error) {
			return info.PreTransferCheck(ctx, liveUser, liveUser)
		}},
		{method: "ExchangeStatus", call: func(ctx context.Context, info *Info) (any, error) {
			return info.ExchangeStatus(ctx)
		}},
		{method: "MaxMarketOrderNtls", call: func(ctx context.Context, info *Info) (any, error) {
			return info.MaxMarketOrderNtls(ctx)
		}},
		{
			method: "UsdcRouting",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.UsdcRouting(ctx) },
		},
		{
			method: "IsVip",
			call:   func(ctx context.Context, info *Info) (any, error) { return info.IsVip(ctx, liveUser) },
		},
		{method: "GossipRootIps", call: func(ctx context.Context, info *Info) (any, error) {
			return info.GossipRootIps(ctx)
		}},
		{
			method: "UserTwapSliceFillsByTime",
			empty:  "the account runs no TWAP",
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserTwapSliceFillsByTime(ctx, liveUser, monthAgo, nil)
			},
		},
	}
}

func liveEmpty(got any) bool {
	value := reflect.ValueOf(got)
	if kind := value.Kind(); kind == reflect.Pointer || kind == reflect.Interface {
		return value.IsNil()
	} else if kind == reflect.Slice || kind == reflect.Map || kind == reflect.String {
		return value.Len() == 0
	}
	return false
}

// Every Info method that takes a context is called against mainnet. A row
// passes when the request is accepted, the answer decodes and it is not empty.
func TestLiveInfo(t *testing.T) {
	ctx := context.Background()
	info, err := NewInfo(ctx, MainnetAPIURL, true, nil, nil, nil)
	require.NoError(t, err)

	vault, err := info.QueryVaultDetails(ctx, liveUser, "")
	require.NoError(t, err)
	require.NotNil(t, vault.Relationship)
	require.NotEmpty(t, vault.Relationship.Data.ChildAddresses)
	validators, err := info.ValidatorSummaries(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, validators)

	called := make(map[string]struct{})
	for _, row := range liveInfoRows(vault.Relationship.Data.ChildAddresses[0], validators[0].Validator) {
		called[row.method] = struct{}{}
		t.Run(row.method, func(t *testing.T) {
			got, err := row.call(ctx, info)

			require.NoError(t, err)
			if row.empty != "" {
				t.Logf("may be empty: %s", row.empty)
				return
			}
			require.False(t, liveEmpty(got), "mainnet answered nothing: %+v", got)
		})
	}

	t.Run("every method has a row", func(t *testing.T) {
		contextType := reflect.TypeOf((*context.Context)(nil)).Elem()
		infoType := reflect.TypeOf(info)
		for i := range infoType.NumMethod() {
			method := infoType.Method(i)
			if method.Type.NumIn() < 2 || method.Type.In(1) != contextType {
				continue
			}
			require.Contains(t, called, method.Name)
		}
	})
}
