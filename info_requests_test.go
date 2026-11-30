package hyperliquid

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInfoFixtureRequests(t *testing.T) {
	const (
		user  = "0x010461c14e146ac35fe42271bdc1134ee31c703a"
		start = int64(1795000000000)
	)
	aggregate := true

	type testCase struct {
		name    string
		fixture string
		want    string
		call    func(ctx context.Context, info *Info) (any, error)
	}

	testCases := []testCase{
		{
			name:    "UserFills",
			fixture: "userFills",
			want:    `{"type":"userFills","user":"` + user + `","aggregateByTime":true}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserFills(
					ctx,
					UserFillsParams{Address: user, AggregateByTime: &aggregate},
				)
			},
		},
		{
			name:    "HistoricalOrders",
			fixture: "historicalOrders",
			want:    `{"type":"historicalOrders","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.HistoricalOrders(ctx, user)
			},
		},
		{
			name:    "UserFundingHistory",
			fixture: "userFunding",
			want:    `{"type":"userFunding","user":"` + user + `","startTime":1795000000000}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserFundingHistory(ctx, user, start, nil)
			},
		},
		{
			name:    "UserNonFundingLedgerUpdates",
			fixture: "userNonFundingLedgerUpdates",
			want:    `{"type":"userNonFundingLedgerUpdates","user":"` + user + `","startTime":1795000000000}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserNonFundingLedgerUpdates(ctx, user, start, nil)
			},
		},
		{
			name:    "UserFees",
			fixture: "userFees",
			want:    `{"type":"userFees","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserFees(ctx, user)
			},
		},
		{
			name:    "UserStakingSummary",
			fixture: "delegatorSummary",
			want:    `{"type":"delegatorSummary","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserStakingSummary(ctx, user)
			},
		},
		{
			name:    "UserStakingDelegations",
			fixture: "delegations",
			want:    `{"type":"delegations","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserStakingDelegations(ctx, user)
			},
		},
		{
			name:    "UserStakingRewards",
			fixture: "delegatorRewards",
			want:    `{"type":"delegatorRewards","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.UserStakingRewards(ctx, user)
			},
		},
		{
			name:    "QueryOrderByCloid",
			fixture: "orderStatusCloid",
			want:    `{"type":"orderStatus","user":"` + user + `","oid":"` + goldenCloid + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryOrderByCloid(ctx, user, goldenCloid)
			},
		},
		{
			name:    "QueryReferralState",
			fixture: "referral",
			want:    `{"type":"referral","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryReferralState(ctx, user)
			},
		},
		{
			name:    "QuerySubAccounts",
			fixture: "subAccounts",
			want:    `{"type":"subAccounts","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QuerySubAccounts(ctx, user)
			},
		},
		{
			name:    "QueryUserToMultiSigSigners",
			fixture: "userToMultiSigSigners",
			want:    `{"type":"userToMultiSigSigners","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserToMultiSigSigners(ctx, user)
			},
		},
		{
			name:    "Portfolio",
			fixture: "portfolio",
			want:    `{"type":"portfolio","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.Portfolio(ctx, user)
			},
		},
		{
			name:    "QueryUserAbstractionState",
			fixture: "userAbstraction",
			want:    `{"type":"userAbstraction","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserAbstractionState(ctx, user)
			},
		},
		{
			name:    "QueryUserVaultEquities",
			fixture: "userVaultEquities",
			want:    `{"type":"userVaultEquities","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.QueryUserVaultEquities(ctx, user)
			},
		},
		{
			name:    "OutcomeMeta",
			fixture: "outcomeMeta",
			want:    `{"type":"outcomeMeta"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.OutcomeMeta(ctx)
			},
		},
		{
			name:    "AllBorrowLendReserveStates",
			fixture: "allBorrowLendReserveStates",
			want:    `{"type":"allBorrowLendReserveStates"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.AllBorrowLendReserveStates(ctx)
			},
		},
		{
			name:    "BorrowLendUserState",
			fixture: "borrowLendUserState",
			want:    `{"type":"borrowLendUserState","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.BorrowLendUserState(ctx, user)
			},
		},
		{
			name:    "ApprovedBuilders",
			fixture: "approvedBuilders_docs",
			want:    `{"type":"approvedBuilders","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.ApprovedBuilders(ctx, user)
			},
		},
		{
			name:    "ExtraAgents",
			fixture: "extraAgents",
			want:    `{"type":"extraAgents","user":"` + user + `"}`,
			call: func(ctx context.Context, info *Info) (any, error) {
				return info.ExtraAgents(ctx, user)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(
			tc.name+" sends the request and decodes every key of the fixture",
			func(t *testing.T) {
				raw := newTestLiveFixture(t, tc.fixture)
				info, req := newInfoTestServer(t, string(raw))

				got, err := tc.call(context.Background(), info)

				require.NoError(t, err)
				sent, err := json.Marshal(*req)
				require.NoError(t, err)
				require.JSONEq(t, tc.want, string(sent))
				require.NotEmpty(t, got)
				assertKeysCovered(
					t,
					raw,
					reflect.New(reflect.Indirect(reflect.ValueOf(got)).Type()).Interface(),
				)
			},
		)
	}
}
