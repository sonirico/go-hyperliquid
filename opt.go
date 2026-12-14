package hyperliquid

import (
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sonirico/vago/lol/v2"
	"github.com/sonirico/vago/lol/v2/zerolog"
)

type Opt[T any] func(*T)

func (o Opt[T]) Apply(opt *T) {
	o(opt)
}

type (
	ClientOpt   = Opt[client]
	ExchangeOpt = Opt[Exchange]
	InfoOpt     = Opt[Info]
	WsOpt       = Opt[WebsocketClient]
)

func WsOptDebugMode() WsOpt {
	return func(w *WebsocketClient) {
		w.debug = true
		w.logger = zerolog.New(lol.NewConfig(
			lol.WithLevel(lol.LevelTrace),
			lol.WithWriter(os.Stdout),
			lol.WithEnv(lol.EnvDev),
		))
	}
}

func InfoOptDebugMode() InfoOpt {
	return func(i *Info) {
		i.debug = true
	}
}

func ExchangeOptDebugMode() ExchangeOpt {
	return func(e *Exchange) {
		e.debug = true
	}
}

func clientOptDebugMode() ClientOpt {
	return func(c *client) {
		c.debug = true
		c.logger = zerolog.New(lol.NewConfig(
			lol.WithLevel(lol.LevelTrace),
			lol.WithWriter(os.Stderr),
			lol.WithEnv(lol.EnvDev),
		))
	}
}

// ExchangeOptClientOptions allows passing of ClientOpt to Client
func ExchangeOptClientOptions(opts ...ClientOpt) ExchangeOpt {
	return func(e *Exchange) {
		e.clientOpts = append(e.clientOpts, opts...)
	}
}

// ExchangeOptInfoOptions allows passing of InfoOpt to Info
func ExchangeOptInfoOptions(opts ...InfoOpt) ExchangeOpt {
	return func(e *Exchange) {
		e.infoOpts = append(e.infoOpts, opts...)
	}
}

func ExchangeOptPerpDex(dex string) ExchangeOpt {
	return func(e *Exchange) {
		e.dex = dex
		if dex != "" {
			e.infoOpts = append(e.infoOpts, InfoOptPerpDexName(dex))
		}
	}
}

func InfoOptPerpDexName(dex string) InfoOpt {
	return func(i *Info) {
		i.perpDexName = dex
	}
}

// ExchangeOptL1Signer injects an L1ActionSigner. When nil, the default ECDSA implementation with privateKey is used.
func ExchangeOptL1Signer(s L1ActionSigner) ExchangeOpt {
	return func(e *Exchange) {
		e.l1Signer = s
	}
}

// ExchangeOptUserSignedSigner injects a UserSignedActionSigner. When nil, the default ECDSA implementation with privateKey is used.
func ExchangeOptUserSignedSigner(s UserSignedActionSigner) ExchangeOpt {
	return func(e *Exchange) {
		e.userSignedSigner = s
	}
}

// ExchangeOptAgentSigner injects an AgentSigner. When nil, the default ECDSA implementation with privateKey is used.
func ExchangeOptAgentSigner(s AgentSigner) ExchangeOpt {
	return func(e *Exchange) {
		e.agentSigner = s
	}
}

// InfoOptClientOptions allows passing of ClientOpt to Info
func InfoOptClientOptions(opts ...ClientOpt) InfoOpt {
	return func(i *Info) {
		i.clientOpts = append(i.clientOpts, opts...)
	}
}

// WsOptReadTimeout sets the maximum duration to wait for a single read from the
// server. If no message is received within the timeout the connection is closed
// and a reconnection is attempted. Must exceed the internal ping interval (50 s).
// Defaults to 90 s.
func WsOptReadTimeout(timeout time.Duration) WsOpt {
	return func(w *WebsocketClient) {
		w.readTimeout = timeout
	}
}

// WsOptErrorHandler sets a function that is called with a WsServerError
// whenever the server sends a message on the "error" channel (for example when
// a subscription is rejected). It runs on the read goroutine, so it must not
// block. Server errors are also logged when a logger is set.
func WsOptErrorHandler(handler func(error)) WsOpt {
	return func(w *WebsocketClient) {
		w.errorHandler = handler
	}
}

// WsOptDialer allows setting a custom websocket.Dialer
func WsOptDialer(dialer *websocket.Dialer) WsOpt {
	return func(w *WebsocketClient) {
		w.dialer = dialer
	}
}

// ClientOptHTTPClient allows setting a custom http.Client
func ClientOptHTTPClient(httpClient *http.Client) ClientOpt {
	return func(c *client) {
		c.httpClient = httpClient
	}
}
