//go:build live

package hyperliquid

import (
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const liveCoin = "BTC"

type liveAccount struct {
	ex      *Exchange
	info    *Info
	address string
	agent   string
	// placed holds the oids the test has resting. Nothing else is canceled.
	placed map[int64]struct{}
}

func newTestLiveAccount(t *testing.T) *liveAccount {
	t.Helper()
	key, address := os.Getenv("HL_PRIVATE_KEY"), os.Getenv("HL_WALLET_ADDRESS")
	if key == "" || address == "" {
		t.Skip("HL_PRIVATE_KEY and HL_WALLET_ADDRESS are not set")
	}
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(key, "0x"))
	require.NoError(t, err)
	ctx := context.Background()
	ex, err := NewExchange(ctx, pk, MainnetAPIURL, nil, "", address, nil, nil)
	require.NoError(t, err)
	info, err := NewInfo(ctx, MainnetAPIURL, true, nil, nil, nil)
	require.NoError(t, err)

	account := &liveAccount{
		ex:      ex,
		info:    info,
		address: strings.ToLower(address),
		agent:   strings.ToLower(crypto.PubkeyToAddress(pk.PublicKey).Hex()),
		placed:  make(map[int64]struct{}),
	}
	return account
}

// track notes an order the test placed and cancels it when the subtest ends,
// unless the subtest canceled it first.
func (a *liveAccount) track(t *testing.T, oid int64) {
	t.Helper()
	a.placed[oid] = struct{}{}
	t.Cleanup(func() {
		if _, open := a.placed[oid]; !open {
			return
		}
		_, err := a.ex.Cancel(context.Background(), liveCoin, oid)
		require.NoError(t, err, "order %d is still open", oid)
		delete(a.placed, oid)
	})
}

// newTestLiveOrder is a post-only sell far above the market: it cannot take
// and it does not fill unless the price rises by the given factor.
func (a *liveAccount) newTestLiveOrder(
	t *testing.T,
	factor float64,
	cloid *string,
) CreateOrderRequest {
	t.Helper()
	mids, err := a.info.AllMids(context.Background())
	require.NoError(t, err)
	mid, err := strconv.ParseFloat(mids[liveCoin], 64)
	require.NoError(t, err)
	price := math.Round(mid * factor)

	return CreateOrderRequest{
		Coin:          liveCoin,
		Price:         price,
		Size:          math.Ceil(11/price*1e5) / 1e5,
		OrderType:     OrderType{Limit: &LimitOrderType{Tif: TifAlo}},
		ClientOrderID: cloid,
	}
}

func (a *liveAccount) place(t *testing.T, req CreateOrderRequest) int64 {
	t.Helper()
	status, err := a.ex.Order(context.Background(), req, nil)
	require.NoError(t, err)
	require.NotNil(t, status.Resting, "the order does not rest: %+v", status)
	a.track(t, status.Resting.Oid)
	return status.Resting.Oid
}

// The API wallet of a real account trades on mainnet: every order is a
// post-only sell far above the market and is canceled before the test ends.
func TestLiveAccount(t *testing.T) {
	ctx := context.Background()
	account := newTestLiveAccount(t)

	t.Run("the account lists the API wallet", func(t *testing.T) {
		agents, err := account.info.ExtraAgents(ctx, account.address)

		require.NoError(t, err)
		var addresses []string
		for _, agent := range agents {
			addresses = append(addresses, strings.ToLower(agent.Address))
		}
		require.Contains(t, addresses, account.agent)
	})

	t.Run("an order rests, is seen, modified and canceled", func(t *testing.T) {
		ws, err := NewWebsocketClient(MainnetAPIURL)
		require.NoError(t, err)
		require.NoError(t, ws.Connect(ctx))
		defer func() { require.NoError(t, ws.Close()) }()
		updates := make(chan error, 1)
		sub, err := ws.OrderUpdates(
			OrderUpdatesSubscriptionParams{User: account.address},
			liveWsDeliver[[]WsOrder](updates),
		)
		require.NoError(t, err)
		defer sub.Close()

		oid := account.place(t, account.newTestLiveOrder(t, 1.25, nil))

		// The info server sees a new order a moment after the exchange accepts it.
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			queried, err := account.info.QueryOrderByOid(ctx, account.address, oid)
			require.NoError(c, err)
			require.Equal(c, OrderQueryStatusSuccess, queried.Status)
			open, err := account.info.OpenOrders(ctx, account.address)
			require.NoError(c, err)
			var oids []int64
			for _, order := range open {
				oids = append(oids, order.Oid)
			}
			require.Contains(c, oids, oid)
		}, 30*time.Second, time.Second)
		select {
		case err := <-updates:
			require.NoError(t, err)
		case <-time.After(30 * time.Second):
			t.Fatal("no order update arrived")
		}

		modified, err := account.ex.ModifyOrder(ctx, ModifyOrderRequest{
			Oid:   &oid,
			Order: account.newTestLiveOrder(t, 1.3, nil),
		})
		require.NoError(t, err)
		require.NotNil(t, modified.Resting, "the modified order does not rest: %+v", modified)
		delete(account.placed, oid)
		account.track(t, modified.Resting.Oid)

		_, err = account.ex.Cancel(ctx, liveCoin, modified.Resting.Oid)
		require.NoError(t, err)
		delete(account.placed, modified.Resting.Oid)

		_, err = account.ex.Cancel(ctx, liveCoin, modified.Resting.Oid)
		require.Error(t, err, "canceling a canceled order must fail")
		_, err = account.ex.ModifyOrder(ctx, ModifyOrderRequest{
			Oid:   &modified.Resting.Oid,
			Order: account.newTestLiveOrder(t, 1.3, nil),
		})
		require.ErrorContains(t, err, "Cannot modify canceled or filled order")
	})

	t.Run("an order is found and canceled by cloid", func(t *testing.T) {
		cloid := "0x" + strconv.FormatInt(time.Now().UnixNano(), 16) + "abcdef0123456789"
		cloid = cloid[:34]
		oid := account.place(t, account.newTestLiveOrder(t, 1.25, &cloid))

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			queried, err := account.info.QueryOrderByCloid(ctx, account.address, cloid)
			require.NoError(c, err)
			require.Equal(c, OrderQueryStatusSuccess, queried.Status)
		}, 30*time.Second, time.Second)

		_, err := account.ex.CancelByCloid(ctx, liveCoin, cloid)
		require.NoError(t, err)
		delete(account.placed, oid)
	})

	t.Run("two orders rest and are canceled in one action each", func(t *testing.T) {
		first := account.newTestLiveOrder(t, 1.25, nil)
		second := account.newTestLiveOrder(t, 1.3, nil)

		placed, err := account.ex.BulkOrders(
			ctx,
			[]CreateOrderRequest{first, second},
			nil,
			NewOrderGroupingNA(),
		)

		// One order can rest while the other is refused: note it before any check.
		var cancels []CancelOrderRequest
		if placed != nil {
			for _, status := range placed.Data.Statuses {
				if status.Resting != nil {
					account.track(t, status.Resting.Oid)
					cancels = append(
						cancels,
						CancelOrderRequest{Coin: liveCoin, OrderID: status.Resting.Oid},
					)
				}
			}
		}
		require.NoError(t, err)
		require.Len(t, cancels, 2)
		_, err = account.ex.BulkCancel(ctx, cancels)
		require.NoError(t, err)
		for _, cancel := range cancels {
			delete(account.placed, cancel.OrderID)
		}
	})

	t.Run("an order that cannot rest returns its error", func(t *testing.T) {
		req := account.newTestLiveOrder(t, 1.25, nil)
		req.OrderType = OrderType{Limit: &LimitOrderType{Tif: TifIoc}}

		status, err := account.ex.Order(ctx, req, nil)

		require.Error(t, err)
		require.Nil(t, status.Resting)
		require.Nil(t, status.Filled)
	})

	t.Run("the leverage is set to the value it has", func(t *testing.T) {
		asset, err := account.info.UserActiveAssetData(ctx, account.address, liveCoin)
		require.NoError(t, err)

		_, err = account.ex.UpdateLeverage(
			ctx,
			asset.Leverage.Value,
			liveCoin,
			asset.Leverage.Type == "cross",
		)

		require.NoError(t, err)
	})

	t.Run("noop is accepted", func(t *testing.T) {
		_, err := account.ex.Noop(ctx, time.Now().UnixMilli())

		require.NoError(t, err)
	})

	t.Run("canceling a TWAP that does not exist returns its error", func(t *testing.T) {
		_, err := account.ex.TwapCancel(ctx, liveCoin, 1)

		require.Error(t, err)
	})

	t.Run("scheduleCancel is refused below the required volume", func(t *testing.T) {
		_, err := account.ex.ScheduleCancel(ctx, nil)

		require.ErrorContains(t, err, "volume")
	})

	// The account cannot perform any of these, so mainnet refuses each one and
	// nothing changes. A row is an action that got past the signature check.
	type refusal struct {
		name string
		call func() error
	}
	refusals := []refusal{
		{"createSubAccount below the required volume", func() error {
			_, err := account.ex.CreateSubAccount(ctx, "golive")
			return err
		}},
		{"createVault without the deposit", func() error {
			_, err := account.ex.CreateVault(ctx, "golive", "live test", 100)
			return err
		}},
		{"vaultModify of a vault it does not lead", func() error {
			_, err := account.ex.VaultModify(ctx, liveUser, true, false)
			return err
		}},
		{"vaultDistribute of a vault it does not lead", func() error {
			_, err := account.ex.VaultDistribute(ctx, liveUser, 1)
			return err
		}},
		{"subAccountModify of a sub-account it does not own", func() error {
			_, err := account.ex.SubAccountModify(ctx, liveUser, "golive")
			return err
		}},
		{"setReferrer with a code that does not exist", func() error {
			_, err := account.ex.SetReferrer(ctx, "ZZNOSUCHCODE9X")
			return err
		}},
		{"CSigner unjailSelf without being a signer", func() error {
			_, err := account.ex.CSignerUnjailSelf(ctx)
			return err
		}},
		{"CSigner jailSelf without being a signer", func() error {
			_, err := account.ex.CSignerJailSelf(ctx)
			return err
		}},
		{"CValidator unregister without being a validator", func() error {
			_, err := account.ex.CValidatorUnregister(ctx)
			return err
		}},
		{"spotDeploy of a token it did not deploy", func() error {
			_, err := account.ex.SpotDeployRevokeFreezePrivilege(ctx, 1)
			return err
		}},
		{"perpDeploy of a dex it did not deploy", func() error {
			_, err := account.ex.PerpDeploySetFeeRecipient(ctx, liveDex, account.address)
			return err
		}},
	}
	for _, row := range refusals {
		t.Run(row.name+" is refused", func(t *testing.T) {
			err := row.call()

			require.Error(t, err)
			require.NotContains(
				t,
				err.Error(),
				"User or API Wallet",
				"the signer was not recognized",
			)
			t.Logf("refused: %v", err)
		})
	}
}
