//go:build live

package hyperliquid

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLiveWsPost(t *testing.T) {
	t.Run("posts an allMids info request", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client, err := NewWebsocketClient(MainnetAPIURL)
		require.NoError(t, err)
		require.NoError(t, client.Connect(ctx))
		defer func() { require.NoError(t, client.Close()) }()

		got, err := client.Post(ctx, "info", map[string]string{"type": "allMids"})

		require.NoError(t, err)
		require.Contains(t, string(got), `"BTC"`)
	})
}

type liveWsRow struct {
	// method is the name of the WebsocketClient method the row calls.
	method string
	// silent says why mainnet may send nothing while the test waits.
	silent    string
	subscribe func(ws *WebsocketClient, got chan<- error) (*Subscription, error)
}

// liveWsDeliver reports the error of the first message a subscription delivers.
func liveWsDeliver[T any](got chan<- error) func(T, error) {
	return func(_ T, err error) {
		select {
		case got <- err:
		default:
		}
	}
}

// user is an account that trades all the time.
func liveWsRows(user string) []liveWsRow {
	return []liveWsRow{
		{
			method: "ActiveAssetCtx",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.ActiveAssetCtx(
					ActiveAssetCtxSubscriptionParams{Coin: "BTC"},
					liveWsDeliver[ActiveAssetCtx](got),
				)
			},
		},
		{
			method: "ActiveAssetCtx",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.ActiveAssetCtx(
					ActiveAssetCtxSubscriptionParams{
						Coin: liveSpotCoin,
					},
					liveWsDeliver[ActiveAssetCtx](got),
				)
			},
		},
		{
			method: "ActiveAssetData",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.ActiveAssetData(
					ActiveAssetDataSubscriptionParams{
						User: user,
						Coin: "BTC",
					},
					liveWsDeliver[UserActiveAssetData](got),
				)
			},
		},
		{
			method: "AllDexsAssetCtxs",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.AllDexsAssetCtxs(liveWsDeliver[WsAllDexsAssetCtxs](got))
			},
		},
		{
			method: "AllDexsClearinghouseState",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.AllDexsClearinghouseState(
					AllDexsClearinghouseStateSubscriptionParams{User: user},
					liveWsDeliver[WsAllDexsClearinghouseState](got),
				)
			},
		},
		{
			method: "AllMids",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.AllMids(AllMidsSubscriptionParams{}, liveWsDeliver[AllMids](got))
			},
		},
		{
			method: "AllMids",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				dex := liveDex
				return ws.AllMids(AllMidsSubscriptionParams{Dex: &dex}, liveWsDeliver[AllMids](got))
			},
		},
		{
			method: "AssetCtxs",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.AssetCtxs(AssetCtxsSubscriptionParams{}, liveWsDeliver[WsAssetCtxs](got))
			},
		},
		{
			method: "Bbo",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Bbo(BboSubscriptionParams{Coin: "BTC"}, liveWsDeliver[Bbo](got))
			},
		},
		{
			method: "Candles",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Candles(
					CandlesSubscriptionParams{Coin: "BTC", Interval: "1m"},
					liveWsDeliver[Candle](got),
				)
			},
		},
		{
			method: "ClearinghouseState",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.ClearinghouseState(
					ClearinghouseStateSubscriptionParams{
						User: user,
					},
					liveWsDeliver[ClearinghouseState](got),
				)
			},
		},
		{
			method: "FastAssetCtxs",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.FastAssetCtxs(liveWsDeliver[WsFastAssetCtxs](got))
			},
		},
		{
			method: "L2",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.L2(L2SubscriptionParams{Coin: "BTC"}, liveWsDeliver[WsL2](got))
			},
		},
		{
			method: "L2Book",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.L2Book(L2BookSubscriptionParams{Coin: "BTC"}, liveWsDeliver[L2Book](got))
			},
		},
		{
			method: "Notification",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Notification(
					NotificationSubscriptionParams{User: user},
					liveWsDeliver[Notification](got),
				)
			},
		},
		{
			method: "OpenOrders",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.OpenOrders(
					OpenOrdersSubscriptionParams{User: user},
					liveWsDeliver[OpenOrders](got),
				)
			},
		},
		{
			method: "OrderFills",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.OrderFills(
					OrderFillsSubscriptionParams{User: user},
					liveWsDeliver[WsOrderFills](got),
				)
			},
		},
		{
			method: "OrderUpdates",
			silent: "mainnet sends none for a vault, TestLiveAccount receives one for its own order",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.OrderUpdates(
					OrderUpdatesSubscriptionParams{User: user},
					liveWsDeliver[[]WsOrder](got),
				)
			},
		},
		{
			method: "OutcomeMetaUpdates",
			silent: "an update is sent only when an outcome changes",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.OutcomeMetaUpdates(liveWsDeliver[OutcomeMetaUpdates](got))
			},
		},
		{
			method: "Pac",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Pac(liveWsDeliver[WsPac](got))
			},
		},
		{
			method: "Sac",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Sac(liveWsDeliver[WsSac](got))
			},
		},
		{
			method: "SpotAssetCtxs",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.SpotAssetCtxs(liveWsDeliver[WsSpotAssetCtxs](got))
			},
		},
		{
			method: "SpotState",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.SpotState(
					SpotStateSubscriptionParams{User: user},
					liveWsDeliver[WsSpotState](got),
				)
			},
		},
		{
			method: "Trades",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.Trades(TradesSubscriptionParams{Coin: "BTC"}, liveWsDeliver[[]Trade](got))
			},
		},
		{
			method: "TwapStates",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.TwapStates(
					TwapStatesSubscriptionParams{User: user},
					liveWsDeliver[TwapStates](got),
				)
			},
		},
		{
			method: "UserEvents",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserEvents(
					UserEventsSubscriptionParams{User: user},
					liveWsDeliver[UserEvents](got),
				)
			},
		},
		{
			method: "UserFundings",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserFundings(
					UserFundingsSubscriptionParams{User: user},
					liveWsDeliver[UserFundings](got),
				)
			},
		},
		{
			method: "UserHistoricalOrders",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserHistoricalOrders(
					UserHistoricalOrdersSubscriptionParams{
						User: user,
					},
					liveWsDeliver[WsUserHistoricalOrders](got),
				)
			},
		},
		{
			method: "UserNonFundingLedgerUpdates",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserNonFundingLedgerUpdates(
					UserNonFundingLedgerUpdatesSubscriptionParams{User: user},
					liveWsDeliver[WsUserNonFundingLedgerUpdates](got),
				)
			},
		},
		{
			method: "UserTwapHistory",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserTwapHistory(
					UserTwapHistorySubscriptionParams{
						User: user,
					},
					liveWsDeliver[WsUserTwapHistory](got),
				)
			},
		},
		{
			method: "UserTwapSliceFills",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.UserTwapSliceFills(
					UserTwapSliceFillsSubscriptionParams{
						User: user,
					},
					liveWsDeliver[WsUserTwapSliceFills](got),
				)
			},
		},
		{
			method: "WebData3",
			subscribe: func(ws *WebsocketClient, got chan<- error) (*Subscription, error) {
				return ws.WebData3(
					WebData3SubscriptionParams{User: user},
					liveWsDeliver[WebData3](got),
				)
			},
		},
	}
}

// Every subscription is opened against mainnet. A row passes when the server
// accepts it and its first message decodes and reaches the callback.
func TestLiveWsSubscriptions(t *testing.T) {
	ctx := context.Background()
	info, err := NewInfo(ctx, MainnetAPIURL, true, nil, nil, nil)
	require.NoError(t, err)
	vault, err := info.QueryVaultDetails(ctx, liveUser, "")
	require.NoError(t, err)
	require.NotNil(t, vault.Relationship)
	require.NotEmpty(t, vault.Relationship.Data.ChildAddresses)

	called := make(map[string]struct{})
	for _, row := range liveWsRows(vault.Relationship.Data.ChildAddresses[0]) {
		called[row.method] = struct{}{}
		t.Run(row.method, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			ws, err := NewWebsocketClient(MainnetAPIURL)
			require.NoError(t, err)
			require.NoError(t, ws.Connect(ctx))
			defer func() { require.NoError(t, ws.Close()) }()
			got := make(chan error, 1)

			sub, err := row.subscribe(ws, got)

			require.NoError(t, err)
			defer sub.Close()
			select {
			case err := <-got:
				require.NoError(t, err)
			case <-ctx.Done():
				if row.silent == "" {
					t.Fatal("no message arrived")
				}
				t.Logf("no message: %s", row.silent)
			}
		})
	}

	t.Run("every subscription has a row", func(t *testing.T) {
		subscriptionType := reflect.TypeOf((*Subscription)(nil))
		wsType := reflect.TypeOf((*WebsocketClient)(nil))
		for i := range wsType.NumMethod() {
			method := wsType.Method(i)
			if method.Type.NumOut() != 2 || method.Type.Out(0) != subscriptionType {
				continue
			}
			require.Contains(t, called, method.Name)
		}
	})
}
