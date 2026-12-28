package hyperliquid

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestNewWebsocketClient(t *testing.T) {
	type testCase struct {
		name    string
		baseURL string
		wantErr string
	}

	testCases := []testCase{
		{
			name:    "rejects a URL without a scheme",
			baseURL: "foobar.com",
			wantErr: "baseURL must have a scheme set, either wss or ws",
		},
		{name: "rejects a URL that does not parse", baseURL: "http://[::1", wantErr: "invalid URL"},
		{name: "accepts mainnet", baseURL: MainnetAPIURL},
		{name: "defaults an empty URL to mainnet", baseURL: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewWebsocketClient(tc.baseURL)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, client)
		})
	}
}

func TestWsOptReadTimeout(t *testing.T) {
	client, err := NewWebsocketClient(MainnetAPIURL, WsOptReadTimeout(42*time.Second))
	require.NoError(t, err)
	require.Equal(t, 42*time.Second, client.readTimeout)
}

// TestReadPumpReconnectsOnTimeout spins up a WebSocket server that accepts
// connections but never sends a message.  The client should time out and
// reconnect, resulting in more than one TCP-level upgrade.
func TestReadPumpReconnectsOnTimeout(t *testing.T) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	var connectCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		connectCount.Add(1)
		// Hold the connection open; drain any frames the client sends (e.g. ping)
		// so the TCP link itself stays alive — only application-layer data is absent.
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				_ = conn.Close()
				return
			}
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 200 ms timeout gives us several reconnect cycles within the 3 s context.
	client, err := NewWebsocketClient(server.URL, WsOptReadTimeout(200*time.Millisecond))
	require.NoError(t, err)
	require.NoError(t, client.Connect(ctx))

	// Allow enough wall-clock time for multiple timeout → reconnect cycles.
	time.Sleep(2 * time.Second)

	require.GreaterOrEqual(t, int(connectCount.Load()), 2,
		"client should have reconnected at least once after read timeout")

	require.NoError(t, client.Close())
}

// TestReadPumpReconnectsOnConnectionLoss checks that the client reconnects
// when the server drops the connection, not only when a read times out. The
// read timeout is left at its default, so only the read error can trigger the
// reconnect within the test's deadline.
func TestReadPumpReconnectsOnConnectionLoss(t *testing.T) {
	tests := []struct {
		name string
		drop func(conn *websocket.Conn)
	}{
		{
			name: "connection reset",
			drop: func(conn *websocket.Conn) {
				// Close the TCP connection without a close frame (1006).
				_ = conn.UnderlyingConn().Close()
			},
		},
		{
			name: "server going away",
			drop: func(conn *websocket.Conn) {
				msg := websocket.FormatCloseMessage(websocket.CloseGoingAway, "restart")
				_ = conn.WriteControl(websocket.CloseMessage, msg, time.Now().Add(time.Second))
				_ = conn.Close()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upgrader := websocket.Upgrader{
				CheckOrigin: func(*http.Request) bool { return true },
			}
			var connectCount atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					conn, err := upgrader.Upgrade(w, r, nil)
					if err != nil {
						return
					}
					if connectCount.Add(1) == 1 {
						tt.drop(conn)
						return
					}
					for {
						if _, _, err := conn.ReadMessage(); err != nil {
							_ = conn.Close()
							return
						}
					}
				}),
			)
			defer server.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			client, err := NewWebsocketClient(server.URL)
			require.NoError(t, err)
			client.reconnectWait = 10 * time.Millisecond
			require.NoError(t, client.Connect(ctx))
			defer func() { require.NoError(t, client.Close()) }()

			require.Eventually(t, func() bool {
				return connectCount.Load() >= 2
			}, 2*time.Second, 10*time.Millisecond,
				"client should reconnect after the server drops the connection")
		})
	}
}

// countPingPumps returns the number of running pingPump goroutines.
func countPingPumps() int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	return strings.Count(string(buf), "(*WebsocketClient).pingPump(")
}

// TestReconnectKeepsOnePingPump checks that a reconnect stops the ping loop of
// the old connection, so ping loops do not pile up across reconnects.
func TestReconnectKeepsOnePingPump(t *testing.T) {
	const drops = 5

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	var connectCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		if connectCount.Add(1) <= drops {
			_ = conn.UnderlyingConn().Close()
			return
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				_ = conn.Close()
				return
			}
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Let ping loops left by earlier tests' clients exit.
	require.Eventually(t, func() bool { return countPingPumps() == 0 },
		time.Second, 10*time.Millisecond)

	client, err := NewWebsocketClient(server.URL)
	require.NoError(t, err)
	client.reconnectWait = 10 * time.Millisecond
	require.NoError(t, client.Connect(ctx))
	defer func() { require.NoError(t, client.Close()) }()

	require.Eventually(t, func() bool {
		return connectCount.Load() > drops
	}, 2*time.Second, 10*time.Millisecond, "client should reconnect after each drop")

	require.Eventually(t, func() bool { return countPingPumps() == 1 },
		time.Second, 10*time.Millisecond,
		"expected 1 ping loop after %d reconnects, got %d", drops, countPingPumps())
}

// TestCloseDoesNotReconnect checks that closing the client does not make the
// read pump dial again.
func TestCloseDoesNotReconnect(t *testing.T) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	var connectCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		connectCount.Add(1)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				_ = conn.Close()
				return
			}
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := NewWebsocketClient(server.URL)
	require.NoError(t, err)
	client.reconnectWait = 10 * time.Millisecond
	require.NoError(t, client.Connect(ctx))
	require.NoError(t, client.Close())

	time.Sleep(300 * time.Millisecond)
	require.Equal(t, int32(1), connectCount.Load(), "client must not reconnect after Close")
}

// TestReconnectBackoffResetsAfterSuccess checks that the reconnect backoff
// starts over from the initial wait on each outage instead of carrying on from
// where the previous outage left it.
func TestReconnectBackoffResetsAfterSuccess(t *testing.T) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}

	// Dial 1 is the initial Connect. Dials 2-4 fail (first outage, the wait
	// doubles 50 -> 100 -> 200 ms), dial 5 succeeds, dials 6-7 fail (second
	// outage), dial 8 succeeds.
	failing := map[int]bool{2: true, 3: true, 4: true, 6: true, 7: true}

	var (
		mu    sync.Mutex
		dials []time.Time
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		dials = append(dials, time.Now())
		n := len(dials)
		mu.Unlock()

		if failing[n] {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		// Stay silent so the client's read timeout ends the connection.
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				_ = conn.Close()
				return
			}
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const initialWait = 50 * time.Millisecond
	client, err := NewWebsocketClient(server.URL, WsOptReadTimeout(100*time.Millisecond))
	require.NoError(t, err)
	client.reconnectWait = initialWait
	require.NoError(t, client.Connect(ctx))
	defer func() { require.NoError(t, client.Close()) }()

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(dials) >= 7
	}, 4*time.Second, 10*time.Millisecond, "client should keep reconnecting")

	mu.Lock()
	gap := dials[6].Sub(dials[5]) // wait after the first failed dial of outage 2
	mu.Unlock()

	// Without the reset the wait here would be 400 ms (the doubled value left
	// over from the first outage); with it, it is back to 50 ms.
	require.Less(t, gap, 4*initialWait,
		"backoff should restart from the initial wait after a successful reconnect, got %v", gap)
	require.Equal(t, initialWait, client.reconnectWait,
		"initial reconnect wait must not be changed by the backoff")
}

// TestServerErrorChannel checks that messages on the server's "error" channel
// are dispatched (not rejected as an unknown channel) and passed to the
// handler set with WsOptErrorHandler.
func TestServerErrorChannel(t *testing.T) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.WriteMessage(websocket.TextMessage,
			[]byte(`{"channel":"error","data":"Invalid subscription {\"type\":\"foo\"}"}`))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	errCh := make(chan error, 1)
	client, err := NewWebsocketClient(server.URL, WsOptErrorHandler(func(err error) {
		errCh <- err
	}))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))
	defer func() { require.NoError(t, client.Close()) }()

	select {
	case err := <-errCh:
		var srvErr WsServerError
		require.True(t, errors.As(err, &srvErr))
		require.Equal(t, `Invalid subscription {"type":"foo"}`, srvErr.Message)
		require.Contains(t, err.Error(), "websocket server error")
	case <-ctx.Done():
		t.Fatal("error handler was not called")
	}
}

func TestServerErrorChannelWithoutHandler(t *testing.T) {
	client, err := NewWebsocketClient(MainnetAPIURL)
	require.NoError(t, err)
	err = client.dispatch(wsMessage{Channel: ChannelError, Data: []byte(`"boom"`)})
	require.NoError(t, err, "error channel should have a dispatcher")

	// Non-string payloads are passed through as raw JSON.
	var got error
	client, err = NewWebsocketClient(
		MainnetAPIURL,
		WsOptErrorHandler(func(err error) { got = err }),
	)
	require.NoError(t, err)
	require.NoError(
		t,
		client.dispatch(wsMessage{Channel: ChannelError, Data: []byte(`{"code":1}`)}),
	)
	require.Equal(t, WsServerError{Message: `{"code":1}`}, got)
}

func TestWsMessage_AllMids(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_allMids")

		assertKeysCovered(t, raw, &AllMids{})
	})

	t.Run("covers every key of a builder dex message", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_allMids_dex")

		assertKeysCovered(t, raw, &AllMids{})
	})
}

func TestWsMessage_L2Book(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_l2Book")

		assertKeysCovered(t, raw, &L2Book{})
	})
}

func TestWsMessage_Trades(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_trades")

		assertKeysCovered(t, raw, &Trades{})
	})
}

func TestWsMessage_Bbo(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_bbo")

		assertKeysCovered(t, raw, &Bbo{})
	})
}

func TestWsMessage_Candle(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_candle")

		assertKeysCovered(t, raw, &Candle{})
	})
}

func TestWsMessage_ActiveAssetCtx(t *testing.T) {
	t.Run("covers every key of the perp message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_activeAssetCtx")

		assertKeysCovered(t, raw, &ActiveAssetCtx{})
	})

	t.Run("covers every key of the spot message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_activeSpotAssetCtx")

		assertKeysCovered(t, raw, &ActiveAssetCtx{})
	})
}

func TestWsMessage_AllDexsAssetCtxs(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_allDexsAssetCtxs")

		assertKeysCovered(t, raw, &WsAllDexsAssetCtxs{})
	})
}

func TestWsMessage_FastAssetCtxs(t *testing.T) {
	t.Run("covers every key of the inflated message data", func(t *testing.T) {
		var compressed string
		require.NoError(t, json.Unmarshal(newTestWsFixtureData(t, "ws_fastAssetCtxs"), &compressed))
		packed, err := base64.StdEncoding.DecodeString(compressed)
		require.NoError(t, err)
		raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(packed)))
		require.NoError(t, err)

		assertKeysCovered(t, raw, &map[string]FastAssetCtx{})
	})
}

func TestWsMessage_ClearinghouseState(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_clearinghouseState")

		assertKeysCovered(t, raw, &ClearinghouseStateMessage{})
	})

	t.Run("covers every key of an account without positions", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_clearinghouseState_empty")

		assertKeysCovered(t, raw, &ClearinghouseStateMessage{})
	})
}

func TestWsMessage_OpenOrders(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_openOrders")

		assertKeysCovered(t, raw, &OpenOrders{})
	})
}

func TestWsMessage_UserFills(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userFills")

		assertKeysCovered(t, raw, &WsOrderFills{})
	})
}

func TestWsMessage_OrderUpdates(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_orderUpdates")

		assertKeysCovered(t, raw, &WsOrders{})
	})
}

func TestWsMessage_TwapStates(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_twapStates")

		assertKeysCovered(t, raw, &TwapStates{})
	})
}

func TestWsMessage_UserEvents(t *testing.T) {
	for _, fixture := range []string{
		"ws_userEvents",
		"ws_userEvents_twapHistory",
		"ws_userEvents_twapSliceFills",
	} {
		t.Run(fixture+" covers every key of the message data", func(t *testing.T) {
			raw := newTestWsFixtureData(t, fixture)

			assertKeysCovered(t, raw, &UserEvents{})
		})
	}
}

func TestWsMessage_UserFundings(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userFundings")

		assertKeysCovered(t, raw, &UserFundings{})
	})
}

func TestWsMessage_UserNonFundingLedgerUpdates(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userNonFundingLedgerUpdates")

		assertKeysCovered(t, raw, &WsUserNonFundingLedgerUpdates{})
	})
}

func TestWsMessage_ActiveAssetData(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_activeAssetData")

		assertKeysCovered(t, raw, &UserActiveAssetData{})
	})
}

func TestWsMessage_UserTwapSliceFills(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userTwapSliceFills")

		assertKeysCovered(t, raw, &WsUserTwapSliceFills{})
	})
}

func TestWsMessage_UserTwapHistory(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userTwapHistory")

		assertKeysCovered(t, raw, &WsUserTwapHistory{})
	})
}

func TestWsMessage_SpotState(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_spotState")

		assertKeysCovered(t, raw, &WsSpotState{})
	})
}

func TestWsMessage_AllDexsClearinghouseState(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_allDexsClearinghouseState")

		assertKeysCovered(t, raw, &WsAllDexsClearinghouseState{})
	})
}

func TestWsMessage_OutcomeMetaUpdates(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_outcomeMetaUpdates_docs")

		assertKeysCovered(t, raw, &OutcomeMetaUpdates{})
	})
}

func TestWsMessage_L2(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_l2")

		assertKeysCovered(t, raw, &WsL2{})
	})
}

func TestWsMessage_Pac(t *testing.T) {
	t.Run("covers every key of the inflated message data", func(t *testing.T) {
		var compressed string
		require.NoError(t, json.Unmarshal(newTestWsFixtureData(t, "ws_pac"), &compressed))
		packed, err := base64.StdEncoding.DecodeString(compressed)
		require.NoError(t, err)
		raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(packed)))
		require.NoError(t, err)

		assertKeysCovered(t, raw, &[]Tuple2[string, []PacAssetCtx]{})
	})
}

func TestWsMessage_Sac(t *testing.T) {
	t.Run("covers every key of the inflated message data", func(t *testing.T) {
		var compressed string
		require.NoError(t, json.Unmarshal(newTestWsFixtureData(t, "ws_sac"), &compressed))
		packed, err := base64.StdEncoding.DecodeString(compressed)
		require.NoError(t, err)
		raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(packed)))
		require.NoError(t, err)

		assertKeysCovered(t, raw, &map[string]SacAssetCtx{})
	})
}

func TestWsMessage_WebData3(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_webData3")

		assertKeysCovered(t, raw, &WebData3{})
	})
}

func TestWsMessage_Notification(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_notification_docs")

		assertKeysCovered(t, raw, &Notification{})
	})
}

const (
	testWsWait      = 3 * time.Second
	testWsUser      = "0xb19e5191b3a97657807c704d58e2ffd33aa4ccdf"
	testWsVaultUser = "0xdfc24b077bc1425ad1dea75bcb6f8158e10df303"
	testWsTwapUser  = "0xdcea581d9d582a0053261bbab53604066f293c74"
)

type testWsSubscribe struct {
	client  *WebsocketClient
	payload chan []byte
}

// newTestWsSubscribe starts a fake ws server that answers every frame it
// receives with the fixture and hands the received frames to payload.
func newTestWsSubscribe(t *testing.T, fixture []byte) testWsSubscribe {
	t.Helper()

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	payload := make(chan []byte, 8)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			_, frame, err := conn.ReadMessage()
			if err != nil {
				return
			}
			payload <- frame
			if err := conn.WriteMessage(websocket.TextMessage, fixture); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(context.Background(), testWsWait)
	t.Cleanup(cancel)
	client, err := NewWebsocketClient(server.URL)
	require.NoError(t, err)
	require.NoError(t, client.Connect(ctx))
	t.Cleanup(func() { require.NoError(t, client.Close()) })

	return testWsSubscribe{client: client, payload: payload}
}

func (f testWsSubscribe) requireSubscription(t *testing.T, want string) {
	t.Helper()

	select {
	case frame := <-f.payload:
		require.JSONEq(t, `{"method":"subscribe","subscription":`+want+`}`, string(frame))
	case <-time.After(testWsWait):
		t.Fatal("no subscribe frame received")
	}
}

func requireTestWsMessage[T any](t *testing.T, got <-chan T) T {
	t.Helper()

	select {
	case msg := <-got:
		return msg
	case <-time.After(testWsWait):
		t.Fatal("callback was not called")
		panic("unreachable")
	}
}

func TestActiveAssetCtxSubscription(t *testing.T) {
	t.Run("delivers a spot activeAssetCtx message", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_activeSpotAssetCtx"))
		got := make(chan ActiveAssetCtx, 1)

		_, err := f.client.ActiveAssetCtx(
			ActiveAssetCtxSubscriptionParams{Coin: "@107"},
			func(msg ActiveAssetCtx, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		msg := requireTestWsMessage(t, got)
		require.Equal(t, "@107", msg.Coin)
		require.Equal(t, 62.572, msg.Ctx.MarkPx)
	})
}

func TestUserEventsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userEvents"))
		got := make(chan UserEvents, 1)

		_, err := f.client.UserEvents(
			UserEventsSubscriptionParams{User: testWsUser},
			func(msg UserEvents, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userEvents","user":"`+testWsUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.Len(t, msg.Fills, 1)
		require.Equal(t, "BTC", msg.Fills[0].Coin)
	})
}

func TestUserFundingsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userFundings"))
		got := make(chan UserFundings, 1)

		_, err := f.client.UserFundings(
			UserFundingsSubscriptionParams{User: testWsUser},
			func(msg UserFundings, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userFundings","user":"`+testWsUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.True(t, msg.IsSnapshot)
	})
}

func TestUserNonFundingLedgerUpdatesSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userNonFundingLedgerUpdates"))
		got := make(chan WsUserNonFundingLedgerUpdates, 1)

		_, err := f.client.UserNonFundingLedgerUpdates(
			UserNonFundingLedgerUpdatesSubscriptionParams{User: testWsVaultUser},
			func(msg WsUserNonFundingLedgerUpdates, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(
			t,
			`{"type":"userNonFundingLedgerUpdates","user":"`+testWsVaultUser+`"}`,
		)
		msg := requireTestWsMessage(t, got)
		require.True(t, msg.IsSnapshot)
		require.NotEmpty(t, msg.NonFundingLedgerUpdates)
	})
}

func TestActiveAssetDataSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_activeAssetData"))
		got := make(chan UserActiveAssetData, 1)

		_, err := f.client.ActiveAssetData(
			ActiveAssetDataSubscriptionParams{User: testWsUser, Coin: "BTC"},
			func(msg UserActiveAssetData, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"activeAssetData","user":"`+testWsUser+`","coin":"BTC"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, "BTC", msg.Coin)
	})
}

func TestUserTwapSliceFillsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userTwapSliceFills"))
		got := make(chan WsUserTwapSliceFills, 1)

		_, err := f.client.UserTwapSliceFills(
			UserTwapSliceFillsSubscriptionParams{User: testWsTwapUser},
			func(msg WsUserTwapSliceFills, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userTwapSliceFills","user":"`+testWsTwapUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.True(t, msg.IsSnapshot)
		require.NotEmpty(t, msg.TwapSliceFills)
	})
}

func TestUserTwapHistorySubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userTwapHistory"))
		got := make(chan WsUserTwapHistory, 1)

		_, err := f.client.UserTwapHistory(
			UserTwapHistorySubscriptionParams{User: testWsTwapUser},
			func(msg WsUserTwapHistory, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userTwapHistory","user":"`+testWsTwapUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.True(t, msg.IsSnapshot)
		require.NotEmpty(t, msg.History)
	})
}

func TestSpotStateSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_spotState"))
		got := make(chan WsSpotState, 1)

		_, err := f.client.SpotState(
			SpotStateSubscriptionParams{User: testWsUser},
			func(msg WsSpotState, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"spotState","user":"`+testWsUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, testWsUser, msg.User)
	})
}

func TestAllDexsClearinghouseStateSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_allDexsClearinghouseState"))
		got := make(chan WsAllDexsClearinghouseState, 1)

		_, err := f.client.AllDexsClearinghouseState(
			AllDexsClearinghouseStateSubscriptionParams{User: testWsUser},
			func(msg WsAllDexsClearinghouseState, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"allDexsClearinghouseState","user":"`+testWsUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.NotEmpty(t, msg.ClearinghouseStates)
		require.Equal(t, "", msg.ClearinghouseStates[0].First)
	})
}

func TestOutcomeMetaUpdatesSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_outcomeMetaUpdates_docs"))
		got := make(chan OutcomeMetaUpdates, 1)

		_, err := f.client.OutcomeMetaUpdates(
			func(msg OutcomeMetaUpdates, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"outcomeMetaUpdates"}`)
		msg := requireTestWsMessage(t, got)
		require.Len(t, msg, 4)
		require.Equal(t, 1, msg[0].OutcomeCreated.Outcome)
	})
}

func TestWsL2_UnmarshalJSON(t *testing.T) {
	const diff = `{"c":"BTC","t":1,"l":[[{"p":"10","s":"2"}],[]],"r":[[],[0]]}`
	want := WsL2Diff{
		Coin:    "BTC",
		Time:    1,
		Levels:  [][]WsL2LevelUpdate{{{Px: "10", Sz: "2"}}, {}},
		Removed: [][]int{{}, {0}},
	}

	t.Run("decodes an uncompressed diff", func(t *testing.T) {
		var got WsL2

		require.NoError(t, json.Unmarshal([]byte(`{"u":`+diff+`}`), &got))

		require.Equal(t, &want, got.U)
		require.Nil(t, got.S)
	})

	t.Run("decodes a compressed diff", func(t *testing.T) {
		var packed bytes.Buffer
		writer, err := flate.NewWriter(&packed, flate.DefaultCompression)
		require.NoError(t, err)
		_, err = writer.Write([]byte(diff))
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		var got WsL2

		require.NoError(t, json.Unmarshal(
			[]byte(`{"c":"`+base64.StdEncoding.EncodeToString(packed.Bytes())+`"}`), &got))

		require.Equal(t, &want, got.U)
	})
}

func TestL2Subscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_l2"))
		got := make(chan WsL2, 1)

		_, err := f.client.L2(
			L2SubscriptionParams{Coin: "BTC", NSigFigs: 5},
			func(msg WsL2, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"l2","c":"BTC","s":5}`)
		msg := requireTestWsMessage(t, got)
		require.NotNil(t, msg.S)
		require.Equal(t, "BTC", msg.S.Coin)
	})

	t.Run("delivers a diff to the subscriber of its coin", func(t *testing.T) {
		f := newTestWsSubscribe(t, []byte(
			`{"channel":"l2","data":{"u":{"c":"BTC","t":1,"l":[[{"p":"10","s":"2"}],[]],"r":[[],[0]]}}}`,
		))
		got, callback := newTestWsCallback[WsL2]()

		_, err := f.client.L2(L2SubscriptionParams{Coin: "BTC", NSigFigs: 5}, callback)
		require.NoError(t, err)

		msg := requireTestWsMessage(t, got)
		require.NotNil(t, msg.U)
		require.Equal(t, "BTC", msg.U.Coin)
	})
}

func TestPacSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_pac"))
		got := make(chan WsPac, 1)

		_, err := f.client.Pac(func(msg WsPac, err error) {
			if err == nil {
				got <- msg
			}
		})
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"pac"}`)
		msg := requireTestWsMessage(t, got)
		require.NotEmpty(t, msg)
		require.Equal(t, "", msg[0].First)
		require.NotEmpty(t, msg[0].Second)
	})
}

func TestSacSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_sac"))
		got := make(chan WsSac, 1)

		_, err := f.client.Sac(func(msg WsSac, err error) {
			if err == nil {
				got <- msg
			}
		})
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"sac"}`)
		msg := requireTestWsMessage(t, got)
		require.NotEmpty(t, msg)
	})
}

type testWsPostFrame struct {
	Method  string `json:"method"`
	ID      int64  `json:"id"`
	Request struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	} `json:"request"`
}

// newTestWsPostClient connects a client to a fake ws server that hands every
// post frame to handle. The server closes the connection if handle fails.
func newTestWsPostClient(
	t *testing.T,
	handle func(conn *websocket.Conn, frame testWsPostFrame) error,
) *WebsocketClient {
	t.Helper()

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			var frame testWsPostFrame
			if err := conn.ReadJSON(&frame); err != nil {
				return
			}
			if err := handle(conn, frame); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(context.Background(), testWsWait)
	t.Cleanup(cancel)
	client, err := NewWebsocketClient(server.URL)
	require.NoError(t, err)
	require.NoError(t, client.Connect(ctx))
	t.Cleanup(func() { require.NoError(t, client.Close()) })

	return client
}

func writeTestWsPostResponse(
	conn *websocket.Conn,
	id int64,
	responseType string,
	payload json.RawMessage,
) error {
	return conn.WriteJSON(map[string]any{
		"channel": ChannelPost,
		"data": map[string]any{
			"id":       id,
			"response": map[string]any{"type": responseType, "payload": payload},
		},
	})
}

func echoTestWsPost(conn *websocket.Conn, frame testWsPostFrame) error {
	return writeTestWsPostResponse(conn, frame.ID, frame.Request.Type, frame.Request.Payload)
}

func TestWsPost_Info(t *testing.T) {
	t.Run("sends the request and returns the response payload", func(t *testing.T) {
		frames := make(chan testWsPostFrame, 1)
		client := newTestWsPostClient(t, func(conn *websocket.Conn, frame testWsPostFrame) error {
			frames <- frame
			return writeTestWsPostResponse(
				conn,
				frame.ID,
				"info",
				json.RawMessage(`{"mids":{"BTC":"1"}}`),
			)
		})

		got, err := client.Post(context.Background(), "info", map[string]string{"type": "allMids"})

		require.NoError(t, err)
		require.JSONEq(t, `{"mids":{"BTC":"1"}}`, string(got))
		frame := <-frames
		require.Equal(t, "post", frame.Method)
		require.Equal(t, "info", frame.Request.Type)
		require.JSONEq(t, `{"type":"allMids"}`, string(frame.Request.Payload))
	})
}

func TestWsPost_Error(t *testing.T) {
	t.Run("turns an error response into an error", func(t *testing.T) {
		client := newTestWsPostClient(t, func(conn *websocket.Conn, frame testWsPostFrame) error {
			return writeTestWsPostResponse(
				conn,
				frame.ID,
				"error",
				json.RawMessage(`"422 Failed to deserialize"`),
			)
		})

		got, err := client.Post(context.Background(), "info", map[string]string{"type": "nope"})

		require.EqualError(t, err, "422 Failed to deserialize")
		require.Nil(t, got)
	})
}

func TestWsPost_ContextCancel(t *testing.T) {
	t.Run("returns when the context is canceled and forgets the request", func(t *testing.T) {
		received := make(chan struct{}, 1)
		client := newTestWsPostClient(t, func(_ *websocket.Conn, _ testWsPostFrame) error {
			received <- struct{}{}
			return nil
		})
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			<-received
			cancel()
		}()

		got, err := client.Post(ctx, "info", map[string]string{"type": "allMids"})

		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, got)
		client.postMu.Lock()
		defer client.postMu.Unlock()
		require.Empty(t, client.pendingPosts)
	})
}

func TestWsPost_ConcurrentIDs(t *testing.T) {
	t.Run("routes each response to its own request", func(t *testing.T) {
		const posts = 20
		client := newTestWsPostClient(t, echoTestWsPost)
		results := make([]json.RawMessage, posts)
		errs := make([]error, posts)
		var wg sync.WaitGroup

		for i := range posts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i], errs[i] = client.Post(
					context.Background(), "info", map[string]int{"n": i})
			}()
		}
		wg.Wait()

		for i := range posts {
			require.NoError(t, errs[i])
			want, err := json.Marshal(map[string]int{"n": i})
			require.NoError(t, err)
			require.JSONEq(t, string(want), string(results[i]))
		}
	})
}

func TestWsPost_ConnectionClosed(t *testing.T) {
	t.Run("fails the pending request when the connection drops", func(t *testing.T) {
		client := newTestWsPostClient(t, func(_ *websocket.Conn, _ testWsPostFrame) error {
			return errors.New("drop the connection")
		})

		got, err := client.Post(context.Background(), "info", map[string]string{"type": "allMids"})

		require.ErrorIs(t, err, errWsConnectionClosed)
		require.Nil(t, got)
	})
}

func TestWsMessage_AssetCtxs(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_assetCtxs")

		assertKeysCovered(t, raw, &WsAssetCtxs{})
	})
}

func TestWsMessage_SpotAssetCtxs(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_spotAssetCtxs")

		assertKeysCovered(t, raw, &WsSpotAssetCtxs{})
	})
}

func TestWsMessage_UserHistoricalOrders(t *testing.T) {
	t.Run("covers every key of the message data", func(t *testing.T) {
		raw := newTestWsFixtureData(t, "ws_userHistoricalOrders")

		assertKeysCovered(t, raw, &WsUserHistoricalOrders{})
	})
}

func TestAssetCtxsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_assetCtxs"))
		got := make(chan WsAssetCtxs, 1)

		_, err := f.client.AssetCtxs(
			AssetCtxsSubscriptionParams{},
			func(msg WsAssetCtxs, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"assetCtxs"}`)
		msg := requireTestWsMessage(t, got)
		require.NotEmpty(t, msg.Ctxs)
	})
}

func TestSpotAssetCtxsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_spotAssetCtxs"))
		got := make(chan WsSpotAssetCtxs, 1)

		_, err := f.client.SpotAssetCtxs(func(msg WsSpotAssetCtxs, err error) {
			if err == nil {
				got <- msg
			}
		})
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"spotAssetCtxs"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, "PURR/USDC", msg[0].Coin)
	})
}

func TestUserHistoricalOrdersSubscription(t *testing.T) {
	const user = "0xe87195f99c354edf51f90faeaa42af09f2e64580"

	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userHistoricalOrders"))
		got := make(chan WsUserHistoricalOrders, 1)

		_, err := f.client.UserHistoricalOrders(
			UserHistoricalOrdersSubscriptionParams{User: user},
			func(msg WsUserHistoricalOrders, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userHistoricalOrders","user":"`+user+`"}`)
		msg := requireTestWsMessage(t, got)
		require.True(t, msg.IsSnapshot)
		require.NotEmpty(t, msg.OrderHistory)
	})
}

func TestOpenOrdersSubscription(t *testing.T) {
	const user = "0x010461c14e146ac35fe42271bdc1134ee31c703a"

	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_openOrders"))
		got := make(chan OpenOrders, 1)

		_, err := f.client.OpenOrders(
			OpenOrdersSubscriptionParams{User: user},
			func(msg OpenOrders, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"openOrders","user":"`+user+`"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, user, msg.User)
		require.NotEmpty(t, msg.Orders)
	})

	t.Run("delivers the message of a builder dex", func(t *testing.T) {
		dex := "xyz"
		f := newTestWsSubscribe(t, []byte(
			`{"channel":"openOrders","data":{"dex":"xyz","user":"`+testWsVaultUser+`","orders":[]}}`,
		))
		got := make(chan OpenOrders, 1)

		_, err := f.client.OpenOrders(
			OpenOrdersSubscriptionParams{User: testWsVaultUser, Dex: &dex},
			func(msg OpenOrders, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"openOrders","user":"`+testWsVaultUser+`","dex":"xyz"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, dex, msg.Dex)
	})

	t.Run("delivers the message of the default dex given as an empty string", func(t *testing.T) {
		dex := ""
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_openOrders"))
		got := make(chan OpenOrders, 1)

		_, err := f.client.OpenOrders(
			OpenOrdersSubscriptionParams{User: user, Dex: &dex},
			func(msg OpenOrders, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		require.Equal(t, user, requireTestWsMessage(t, got).User)
	})

	t.Run("delivers the message when the user is given in mixed case", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_openOrders"))
		got := make(chan OpenOrders, 1)

		_, err := f.client.OpenOrders(
			OpenOrdersSubscriptionParams{User: testWsMixedCase(user)},
			func(msg OpenOrders, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		require.Equal(t, user, requireTestWsMessage(t, got).User)
	})
}

// testWsMixedCase returns the address with its hex digits in upper case, as a checksummed
// address has some of them. The server answers with the lower case form.
func testWsMixedCase(address string) string {
	return "0x" + strings.ToUpper(strings.TrimPrefix(address, "0x"))
}

func TestTwapStatesSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_twapStates"))
		got := make(chan TwapStates, 1)

		_, err := f.client.TwapStates(
			TwapStatesSubscriptionParams{User: testWsTwapUser},
			func(msg TwapStates, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"twapStates","user":"`+testWsTwapUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, testWsTwapUser, msg.User)
		require.NotEmpty(t, msg.States)
	})
}

func TestWebData3Subscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_webData3"))
		got := make(chan WebData3, 1)

		_, err := f.client.WebData3(
			WebData3SubscriptionParams{User: testWsUser},
			func(msg WebData3, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"webData3","user":"`+testWsUser+`"}`)
		msg := requireTestWsMessage(t, got)
		require.Equal(t, testWsUser, msg.UserState.User)
	})

	t.Run("delivers the fixture when a dex is given", func(t *testing.T) {
		dex := "xyz"
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_webData3"))
		got := make(chan WebData3, 1)

		_, err := f.client.WebData3(
			WebData3SubscriptionParams{User: testWsUser, Dex: &dex},
			func(msg WebData3, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		msg := requireTestWsMessage(t, got)
		require.Equal(t, testWsUser, msg.UserState.User)
	})
}

func TestAllMidsSubscription(t *testing.T) {
	t.Run("sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_allMids"))
		got := make(chan AllMids, 1)

		_, err := f.client.AllMids(AllMidsSubscriptionParams{}, func(msg AllMids, err error) {
			if err == nil {
				got <- msg
			}
		})
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"allMids"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got).Mids)
	})

	t.Run("delivers a builder dex message only to the subscriber of that dex", func(t *testing.T) {
		dex := "xyz"
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_allMids_dex"))
		got := make(chan AllMids, 2)
		wrong := make(chan AllMids, 2)

		_, err := f.client.AllMids(AllMidsSubscriptionParams{}, func(msg AllMids, err error) {
			if err == nil {
				wrong <- msg
			}
		})
		require.NoError(t, err)
		_, err = f.client.AllMids(
			AllMidsSubscriptionParams{Dex: &dex},
			func(msg AllMids, err error) {
				if err == nil {
					got <- msg
				}
			},
		)
		require.NoError(t, err)

		require.Equal(t, dex, requireTestWsMessage(t, got).Dex)
		require.Empty(t, wrong)
	})
}

// newTestWsCallback returns a subscription callback and the channel it sends each message to.
func newTestWsCallback[T any]() (chan T, func(T, error)) {
	got := make(chan T, 1)
	return got, func(msg T, err error) {
		if err == nil {
			got <- msg
		}
	}
}

func TestMarketDataSubscriptions(t *testing.T) {
	t.Run("allDexsAssetCtxs sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_allDexsAssetCtxs"))
		got, callback := newTestWsCallback[WsAllDexsAssetCtxs]()

		_, err := f.client.AllDexsAssetCtxs(callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"allDexsAssetCtxs"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got).Ctxs)
	})

	t.Run("fastAssetCtxs sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_fastAssetCtxs"))
		got, callback := newTestWsCallback[WsFastAssetCtxs]()

		_, err := f.client.FastAssetCtxs(callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"fastAssetCtxs"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got))
	})

	t.Run("bbo sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_bbo"))
		got, callback := newTestWsCallback[Bbo]()

		_, err := f.client.Bbo(BboSubscriptionParams{Coin: "BTC"}, callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"bbo","coin":"BTC"}`)
		require.Equal(t, "BTC", requireTestWsMessage(t, got).Coin)
	})

	t.Run("candle sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_candle"))
		got, callback := newTestWsCallback[Candle]()

		_, err := f.client.Candles(CandlesSubscriptionParams{Coin: "BTC", Interval: "1m"}, callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"candle","coin":"BTC","interval":"1m"}`)
		require.Equal(t, "BTC", requireTestWsMessage(t, got).Symbol)
	})

	t.Run("l2Book sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_l2Book"))
		got, callback := newTestWsCallback[L2Book]()

		_, err := f.client.L2Book(L2BookSubscriptionParams{Coin: "BTC"}, callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"l2Book","coin":"BTC"}`)
		require.Equal(t, "BTC", requireTestWsMessage(t, got).Coin)
	})

	t.Run("trades sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_trades"))
		got, callback := newTestWsCallback[[]Trade]()

		_, err := f.client.Trades(TradesSubscriptionParams{Coin: "BTC"}, callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"trades","coin":"BTC"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got))
	})
}

func TestUserSubscriptions(t *testing.T) {
	t.Run("clearinghouseState sends the payload and delivers the fixture", func(t *testing.T) {
		const user = "0x010461c14e146ac35fe42271bdc1134ee31c703a"
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_clearinghouseState"))
		got, callback := newTestWsCallback[ClearinghouseState]()

		_, err := f.client.ClearinghouseState(
			ClearinghouseStateSubscriptionParams{User: user},
			callback,
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"clearinghouseState","user":"`+user+`"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got).MarginSummary.AccountValue)
	})

	t.Run("userFills sends the payload and delivers the fixture", func(t *testing.T) {
		const user = "0xb19e5191b3a97657807c704d58e2ffd33aa4ccdf"
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_userFills"))
		got, callback := newTestWsCallback[WsOrderFills]()

		_, err := f.client.OrderFills(OrderFillsSubscriptionParams{User: user}, callback)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"userFills","user":"`+user+`"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got).Fills)
	})

	t.Run("orderUpdates sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_orderUpdates"))
		got, callback := newTestWsCallback[[]WsOrder]()

		_, err := f.client.OrderUpdates(
			OrderUpdatesSubscriptionParams{User: testWsVaultUser},
			callback,
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"orderUpdates","user":"`+testWsVaultUser+`"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got))
	})

	t.Run("notification sends the payload and delivers the fixture", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_notification_docs"))
		got, callback := newTestWsCallback[Notification]()

		_, err := f.client.Notification(
			NotificationSubscriptionParams{User: testWsVaultUser},
			callback,
		)
		require.NoError(t, err)

		f.requireSubscription(t, `{"type":"notification","user":"`+testWsVaultUser+`"}`)
		require.NotEmpty(t, requireTestWsMessage(t, got).Notification)
	})
}

func TestCloseWithoutConnection(t *testing.T) {
	t.Run("returns when a subscription was made before connecting", func(t *testing.T) {
		client, err := NewWebsocketClient(MainnetAPIURL)
		require.NoError(t, err)
		_, callback := newTestWsCallback[AllMids]()
		_, err = client.AllMids(AllMidsSubscriptionParams{}, callback)
		require.NoError(t, err)
		closed := make(chan error, 1)

		go func() { closed <- client.Close() }()

		select {
		case err := <-closed:
			require.NoError(t, err)
		case <-time.After(testWsWait):
			t.Fatal("Close did not return")
		}
	})
}

func TestCloseSubscriptionInCallback(t *testing.T) {
	t.Run("returns and sends the unsubscribe frame", func(t *testing.T) {
		f := newTestWsSubscribe(t, newTestLiveFixture(t, "ws_allMids"))
		subs := make(chan *Subscription, 1)
		closed := make(chan struct{}, 1)

		sub, err := f.client.AllMids(AllMidsSubscriptionParams{}, func(AllMids, error) {
			(<-subs).Close()
			closed <- struct{}{}
		})
		require.NoError(t, err)
		f.requireSubscription(t, `{"type":"allMids"}`)
		subs <- sub

		select {
		case <-closed:
		case <-time.After(testWsWait):
			t.Fatal("Close did not return")
		}
		select {
		case frame := <-f.payload:
			require.JSONEq(
				t,
				`{"method":"unsubscribe","subscription":{"type":"allMids"}}`,
				string(frame),
			)
		case <-time.After(testWsWait):
			t.Fatal("no unsubscribe frame received")
		}
	})
}
