package hyperliquid

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

// testCountingTransport counts the requests a custom http.Client sends.
type testCountingTransport struct {
	requests atomic.Int64
}

func (c *testCountingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

// newTestOptServer answers /info with a userAbstraction state and /exchange with an accepted action.
func newTestOptServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := `"default"`
		if r.URL.Path == "/exchange" {
			response = `{"status":"ok","response":{"type":"default"}}`
		}
		if _, err := io.WriteString(w, response); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestClientOptions(t *testing.T) {
	type testCase struct {
		name string
		call func(ctx context.Context, url string, opt ClientOpt) error
	}

	testCases := []testCase{
		{
			name: "InfoOptClientOptions reaches the client of Info",
			call: func(ctx context.Context, url string, opt ClientOpt) error {
				info, err := NewInfo(
					ctx,
					url,
					true,
					&Meta{},
					&SpotMeta{},
					nil,
					InfoOptClientOptions(opt),
				)
				if err != nil {
					return err
				}
				_, err = info.QueryUserAbstractionState(ctx, goldenOther)
				return err
			},
		},
		{
			name: "ExchangeOptInfoOptions reaches the client of the Info of Exchange",
			call: func(ctx context.Context, url string, opt ClientOpt) error {
				ex, err := NewExchange(ctx, nil, url, &Meta{}, "", "", &SpotMeta{}, nil,
					ExchangeOptInfoOptions(InfoOptClientOptions(opt)))
				if err != nil {
					return err
				}
				_, err = ex.Info().QueryUserAbstractionState(ctx, goldenOther)
				return err
			},
		},
		{
			name: "ExchangeOptClientOptions reaches the client of Exchange",
			call: func(ctx context.Context, url string, opt ClientOpt) error {
				pk, err := crypto.HexToECDSA(goldenKey)
				if err != nil {
					return err
				}
				ex, err := NewExchange(ctx, pk, url, &Meta{}, "", "", &SpotMeta{}, nil,
					ExchangeOptClientOptions(opt))
				if err != nil {
					return err
				}
				_, err = ex.ScheduleCancel(ctx, nil)
				return err
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestOptServer(t)
			transport := &testCountingTransport{}

			err := tc.call(
				context.Background(),
				server.URL,
				ClientOptHTTPClient(&http.Client{Transport: transport}),
			)

			require.NoError(t, err)
			require.Equal(t, int64(1), transport.requests.Load())
		})
	}
}

func TestDebugModeOptions(t *testing.T) {
	t.Run("InfoOptDebugMode turns on the debug mode of its client", func(t *testing.T) {
		info, err := NewInfo(
			context.Background(),
			MainnetAPIURL,
			true,
			&Meta{},
			&SpotMeta{},
			nil,
			InfoOptDebugMode(),
		)

		require.NoError(t, err)
		require.True(t, info.client.debug)
	})

	t.Run("ExchangeOptDebugMode turns on the debug mode of both clients", func(t *testing.T) {
		ex, err := NewExchange(
			context.Background(), nil, MainnetAPIURL, &Meta{}, "", "", &SpotMeta{}, nil,
			ExchangeOptDebugMode(),
		)

		require.NoError(t, err)
		require.True(t, ex.client.debug)
		require.True(t, ex.Info().client.debug)
	})

	t.Run("WsOptDebugMode sets a logger", func(t *testing.T) {
		client, err := NewWebsocketClient(MainnetAPIURL, WsOptDebugMode())

		require.NoError(t, err)
		require.True(t, client.debug)
		require.NotNil(t, client.logger)
	})
}

func TestWsOptDialer(t *testing.T) {
	t.Run("connects through the given dialer", func(t *testing.T) {
		var dials atomic.Int64
		dialer := &websocket.Dialer{
			NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				dials.Add(1)
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			},
		}
		upgrader := websocket.Upgrader{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() {
				if err := conn.Close(); err != nil {
					t.Logf("close: %v", err)
				}
			}()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}))
		t.Cleanup(server.Close)
		client, err := NewWebsocketClient(server.URL, WsOptDialer(dialer))
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(context.Background(), testWsWait)
		t.Cleanup(cancel)

		err = client.Connect(ctx)
		t.Cleanup(func() { require.NoError(t, client.Close()) })

		require.NoError(t, err)
		require.Equal(t, int64(1), dials.Load())
	})
}

// testAgentSigner records the agent it is asked to sign for.
type testAgentSigner struct {
	agentAddress string
	agentName    string
}

func (s *testAgentSigner) SignAgent(
	_ context.Context,
	agentAddress, agentName string,
	_ int64,
	_ bool,
) (SignatureResult, error) {
	s.agentAddress = agentAddress
	s.agentName = agentName
	return SignatureResult{R: "0x01", S: "0x02", V: 27}, nil
}

func TestExchangeOptAgentSigner(t *testing.T) {
	t.Run("ApproveAgent signs with the injected signer", func(t *testing.T) {
		server, recorded := newUserSignedTestServer(t)
		signer := &testAgentSigner{}
		name := "bot"
		ex, err := NewExchange(
			context.Background(), nil, server.URL, &Meta{}, "", "", &SpotMeta{}, nil,
			ExchangeOptAgentSigner(signer),
		)
		require.NoError(t, err)

		_, _, err = ex.ApproveAgent(context.Background(), &name)

		require.NoError(t, err)
		bodies := recorded()
		require.Len(t, bodies, 1)
		require.Equal(
			t,
			map[string]any{"r": "0x01", "s": "0x02", "v": float64(27)},
			bodies[0]["signature"],
		)
		require.Equal(t, name, signer.agentName)
		require.NotEmpty(t, signer.agentAddress)
	})
}
