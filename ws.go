package hyperliquid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sonirico/vago/lol/v2"
	"github.com/sonirico/vago/maps"
)

const (
	// pingInterval is the interval for sending ping messages to keep WebSocket alive
	pingInterval = 50 * time.Second

	// wsReadTimeout is the default maximum duration to wait for a single read from
	// the server before treating the connection as stalled. Must exceed pingInterval
	// so that normal pong responses do not trigger a false timeout.
	wsReadTimeout = 90 * time.Second

	// maxReconnectWait caps the exponential backoff between reconnect attempts.
	maxReconnectWait = time.Minute
)

// WsServerError is an error message pushed by the server on the "error"
// channel, e.g. when a subscription request is rejected.
type WsServerError struct {
	Message string
}

func (e WsServerError) Error() string {
	return fmt.Sprintf("websocket server error: %s", e.Message)
}

var errWsConnectionClosed = errors.New("websocket connection closed")

type wsPostResult struct {
	Response wsPostResponse
	Err      error
}

type Subscription struct {
	ID      string
	Payload any
	Close   func()
}

type WebsocketClient struct {
	url                   string
	conn                  *websocket.Conn
	dialer                *websocket.Dialer
	mu                    sync.RWMutex
	writeMu               sync.Mutex
	subscribers           map[string]*uniqSubscriber
	msgDispatcherRegistry map[string]msgDispatcher
	nextSubID             atomic.Int64
	nextPostID            atomic.Int64
	postMu                sync.Mutex
	pendingPosts          map[int64]chan wsPostResult
	done                  chan struct{}
	closeOnce             sync.Once
	reconnectWait         time.Duration // initial wait between reconnect attempts
	readTimeout           time.Duration
	debug                 bool
	logger                lol.Logger
	errorHandler          func(error)
}

var upstreamHosts map[string]struct{}

func init() {
	upstreamHosts = make(map[string]struct{})
	for _, s := range []string{MainnetAPIURL, TestnetAPIURL} {
		if u, err := url.Parse(s); err == nil {
			upstreamHosts[strings.ToLower(u.Hostname())] = struct{}{}
		}
	}
}

func isUpstream(u *url.URL) bool {
	_, ok := upstreamHosts[strings.ToLower(u.Hostname())]
	return ok
}

func NewWebsocketClient(baseURL string, opts ...WsOpt) (*WebsocketClient, error) {
	if baseURL == "" {
		baseURL = MainnetAPIURL
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	// the current usage expects a full address (https://api.hyp..) to keep compatibility check if
	// that host is set and just use the old method. any new caller with their own endpoint will be
	// forced to provide a full URI
	if isUpstream(parsedURL) {
		parsedURL.Scheme = "wss"
		parsedURL.Path = "/ws"
	} else {
		switch parsedURL.Scheme {
		case "https":
			parsedURL.Scheme = "wss"
		case "http":
			parsedURL.Scheme = "ws"
		case "":
			return nil, errors.New("baseURL must have a scheme set, either wss or ws")
		}
	}

	wsURL := parsedURL.String()

	cli := &WebsocketClient{
		url:           wsURL,
		done:          make(chan struct{}),
		reconnectWait: time.Second,
		readTimeout:   wsReadTimeout,
		subscribers:   make(map[string]*uniqSubscriber),
		pendingPosts:  make(map[int64]chan wsPostResult),
		msgDispatcherRegistry: map[string]msgDispatcher{
			ChannelPong:           NewPongDispatcher(),
			ChannelTrades:         NewMsgDispatcher[Trades](ChannelTrades),
			ChannelActiveAssetCtx: NewMsgDispatcher[ActiveAssetCtx](ChannelActiveAssetCtx),
			ChannelActiveSpotAssetCtx: NewMsgDispatcher[ActiveAssetCtx](
				ChannelActiveSpotAssetCtx,
			),
			ChannelFastAssetCtxs: NewMsgDispatcher[WsFastAssetCtxs](
				ChannelFastAssetCtxs,
			),
			ChannelAllDexsAssetCtxs: NewMsgDispatcher[WsAllDexsAssetCtxs](
				ChannelAllDexsAssetCtxs,
			),
			ChannelL2Book:       NewMsgDispatcher[L2Book](ChannelL2Book),
			ChannelCandle:       NewMsgDispatcher[Candle](ChannelCandle),
			ChannelAllMids:      NewMsgDispatcher[AllMids](ChannelAllMids),
			ChannelNotification: NewMsgDispatcher[Notification](ChannelNotification),
			ChannelOrderUpdates: NewMsgDispatcher[WsOrders](ChannelOrderUpdates),
			ChannelBbo:          NewMsgDispatcher[Bbo](ChannelBbo),
			ChannelUser:         NewMsgDispatcher[UserEvents](ChannelUser),
			ChannelUserFundings: NewMsgDispatcher[UserFundings](ChannelUserFundings),
			ChannelUserNonFundingLedgerUpdates: NewMsgDispatcher[WsUserNonFundingLedgerUpdates](
				ChannelUserNonFundingLedgerUpdates,
			),
			ChannelActiveAssetData: NewMsgDispatcher[UserActiveAssetData](
				ChannelActiveAssetData,
			),
			ChannelUserTwapSliceFills: NewMsgDispatcher[WsUserTwapSliceFills](
				ChannelUserTwapSliceFills,
			),
			ChannelUserTwapHistory: NewMsgDispatcher[WsUserTwapHistory](
				ChannelUserTwapHistory,
			),
			ChannelSpotState: NewMsgDispatcher[WsSpotState](ChannelSpotState),
			ChannelAllDexsClearinghouseState: NewMsgDispatcher[WsAllDexsClearinghouseState](
				ChannelAllDexsClearinghouseState,
			),
			ChannelOutcomeMetaUpdates: NewMsgDispatcher[OutcomeMetaUpdates](
				ChannelOutcomeMetaUpdates,
			),
			ChannelAssetCtxs:     NewMsgDispatcher[WsAssetCtxs](ChannelAssetCtxs),
			ChannelSpotAssetCtxs: NewMsgDispatcher[WsSpotAssetCtxs](ChannelSpotAssetCtxs),
			ChannelUserHistoricalOrders: NewMsgDispatcher[WsUserHistoricalOrders](
				ChannelUserHistoricalOrders,
			),
			ChannelL2:          NewMsgDispatcher[WsL2](ChannelL2),
			ChannelPac:         NewMsgDispatcher[WsPac](ChannelPac),
			ChannelSac:         NewMsgDispatcher[WsSac](ChannelSac),
			ChannelUserFills:   NewMsgDispatcher[WsOrderFills](ChannelUserFills),
			ChannelSubResponse: NewNoopDispatcher(),
			ChannelClearinghouseState: NewMsgDispatcher[ClearinghouseStateMessage](
				ChannelClearinghouseState,
			),
			ChannelOpenOrders: NewMsgDispatcher[OpenOrders](ChannelOpenOrders),
			ChannelTwapStates: NewMsgDispatcher[TwapStates](ChannelTwapStates),
			ChannelWebData3:   NewMsgDispatcher[WebData3](ChannelWebData3),
		},
	}
	cli.msgDispatcherRegistry[ChannelError] = msgDispatcherFunc[any](
		func(_ []*uniqSubscriber, msg wsMessage) error {
			cli.handleServerError(msg)
			return nil
		},
	)

	cli.msgDispatcherRegistry[ChannelPost] = msgDispatcherFunc[any](
		func(_ []*uniqSubscriber, msg wsMessage) error {
			return cli.handlePostResponse(msg)
		},
	)

	for _, opt := range opts {
		opt.Apply(cli)
	}

	return cli, nil
}

func (w *WebsocketClient) Connect(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.conn != nil {
		return nil
	}

	if w.dialer == nil {
		w.dialer = websocket.DefaultDialer
	}

	//nolint:bodyclose // WebSocket connections don't have response bodies to close
	conn, _, err := w.dialer.DialContext(ctx, w.url, nil)
	if err != nil {
		return fmt.Errorf("websocket dial: %w", err)
	}

	w.conn = conn

	// connDone is closed when readPump exits, which stops the ping loop of
	// this connection before a reconnect starts the next one.
	connDone := make(chan struct{})
	go w.readPump(ctx, connDone)
	go w.pingPump(ctx, conn, connDone)

	return w.resubscribeAll()
}

type Handler[T subscriptable] func(wsMessage) (T, error)

func (w *WebsocketClient) subscribe(
	payload subscriptable,
	callback func(any),
) (*Subscription, error) {
	if callback == nil {
		return nil, fmt.Errorf("callback cannot be nil")
	}

	w.mu.Lock()

	pkey := payload.Key()
	subscriber, exists := w.subscribers[pkey]
	if !exists {
		subscriber = newUniqSubscriber(
			pkey,
			payload,
			// on subscribe
			func(p subscriptable) {
				if err := w.sendSubscribe(p); err != nil {
					w.logErrf("failed to subscribe: %v", err)
				}
			},
			// on unsubscribe
			func(p subscriptable) {
				w.mu.Lock()
				defer w.mu.Unlock()
				delete(w.subscribers, pkey)
				if err := w.sendUnsubscribe(p); err != nil {
					w.logErrf("failed to unsubscribe: %v", err)
				}
			},
		)

		w.subscribers[pkey] = subscriber
	}

	w.mu.Unlock()

	nextID := w.nextSubID.Add(1)
	subID := key(pkey, strconv.Itoa(int(nextID)))
	subscriber.subscribe(subID, callback)

	return &Subscription{
		ID: subID,
		Close: func() {
			subscriber.unsubscribe(subID)
		},
	}, nil
}

func (w *WebsocketClient) Close() error {
	var err error
	w.closeOnce.Do(func() {
		err = w.close()
	})
	return err
}

func (w *WebsocketClient) close() error {
	close(w.done)

	w.mu.Lock()
	if w.conn != nil {
		defer w.mu.Unlock()
		return w.conn.Close()
	}
	subscribers := maps.Values(w.subscribers)
	w.mu.Unlock()

	// clear takes w.mu to drop each subscriber, so it runs without the lock.
	for _, subscriber := range subscribers {
		subscriber.clear()
	}
	return nil
}

// Private methods

func (w *WebsocketClient) readPump(ctx context.Context, connDone chan struct{}) {
	shouldReconnect := false
	defer func() {
		close(connDone)

		w.mu.Lock()
		if w.conn != nil {
			_ = w.conn.Close() // Ignore close error in defer
			w.conn = nil
		}
		w.mu.Unlock()

		w.failPendingPosts(errWsConnectionClosed)

		if shouldReconnect {
			w.reconnect(ctx)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-w.done:
			return
		default:
			if err := w.conn.SetReadDeadline(time.Now().Add(w.readTimeout)); err != nil {
				w.logErrf("websocket set read deadline: %v", err)
				return
			}

			_, msg, err := w.conn.ReadMessage()
			if err != nil {
				// Reconnect on any read error: a timeout, a reset or a close
				// sent by the server. reconnect returns at once if the client
				// was closed or the context is done.
				shouldReconnect = true
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					w.logErrf("websocket read timeout, reconnecting")
					return
				}
				if !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
					w.logErrf("websocket read error: %v", err)
				}
				return
			}

			if w.debug {
				w.logDebugf("[<] %s", string(msg))
			}

			var wsMsg wsMessage
			if err := json.Unmarshal(msg, &wsMsg); err != nil {
				w.logErrf("websocket message parse error: %v", err)
				continue
			}

			if err := w.dispatch(wsMsg); err != nil {
				w.logErrf("failed to dispatch websocket message: %v", err)
			}
		}
	}
}

// pingPump pings the server until conn's readPump exits. A failed ping closes
// conn, so readPump sees a read error and reconnects.
func (w *WebsocketClient) pingPump(
	ctx context.Context,
	conn *websocket.Conn,
	connDone <-chan struct{},
) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.done:
			return
		case <-ctx.Done():
			return
		case <-connDone:
			return
		case <-ticker.C:
			if err := w.sendPing(); err != nil {
				w.logErrf("ping error: %v", err)
				_ = conn.Close()
				return
			}
		}
	}
}

func (w *WebsocketClient) dispatch(msg wsMessage) error {
	dispatcher, ok := w.msgDispatcherRegistry[msg.Channel]
	if !ok {
		return fmt.Errorf("no dispatcher for channel: %s", msg.Channel)
	}

	w.mu.RLock()
	subscribers := maps.Values(w.subscribers)
	w.mu.RUnlock()

	return dispatcher.Dispatch(subscribers, msg)
}

func (w *WebsocketClient) handlePostResponse(msg wsMessage) error {
	var post wsPostMessage
	if err := json.Unmarshal(msg.Data, &post); err != nil {
		return fmt.Errorf("failed to unmarshal post response: %w", err)
	}

	w.postMu.Lock()
	respCh, ok := w.pendingPosts[post.ID]
	delete(w.pendingPosts, post.ID)
	w.postMu.Unlock()
	if !ok {
		return fmt.Errorf("no pending post request with id: %d", post.ID)
	}

	respCh <- wsPostResult{Response: post.Response}
	return nil
}

func (w *WebsocketClient) failPendingPosts(err error) {
	w.postMu.Lock()
	defer w.postMu.Unlock()

	for id, respCh := range w.pendingPosts {
		respCh <- wsPostResult{Err: err}
		delete(w.pendingPosts, id)
	}
}

// handleServerError logs a message received on the "error" channel and passes
// it to the error handler set with WsOptErrorHandler, if any.
func (w *WebsocketClient) handleServerError(msg wsMessage) {
	// The server usually sends the error as a JSON string; fall back to the raw
	// payload for anything else.
	var text string
	if err := json.Unmarshal(msg.Data, &text); err != nil {
		text = string(msg.Data)
	}

	srvErr := WsServerError{Message: text}
	w.logErrf("%v", srvErr)

	if w.errorHandler != nil {
		w.errorHandler(srvErr)
	}
}

func (w *WebsocketClient) reconnect(ctx context.Context) {
	// The backoff starts from the initial wait on every outage, so a long
	// outage in the past does not slow down recovery from the next one.
	wait := w.reconnectWait
	for {
		select {
		case <-w.done:
			return
		case <-ctx.Done():
			return
		default:
			if err := w.Connect(ctx); err == nil {
				return
			}
			time.Sleep(wait)
			wait *= 2
			if wait > maxReconnectWait {
				wait = maxReconnectWait
			}
		}
	}
}

func (w *WebsocketClient) resubscribeAll() error {
	for _, subscriber := range w.subscribers {
		if err := w.sendSubscribe(subscriber.subscriptionPayload); err != nil {
			return fmt.Errorf("resubscribe: %w", err)
		}
	}
	return nil
}

func (w *WebsocketClient) sendSubscribe(payload subscriptable) error {
	return w.writeJSON(wsCommand{
		Method:       "subscribe",
		Subscription: payload,
	})
}

func (w *WebsocketClient) sendUnsubscribe(payload subscriptable) error {
	return w.writeJSON(wsCommand{
		Method:       "unsubscribe",
		Subscription: payload,
	})
}

func (w *WebsocketClient) sendPing() error {
	return w.writeJSON(wsCommand{Method: "ping"})
}

func (w *WebsocketClient) writeJSON(v any) error {
	w.writeMu.Lock()
	defer w.writeMu.Unlock()

	if w.conn == nil {
		return fmt.Errorf("connection closed")
	}

	if w.debug {
		bts, _ := json.Marshal(v)
		w.logDebugf("[>] %s", string(bts))
	}

	return w.conn.WriteJSON(v)
}

func (w *WebsocketClient) logErrf(fmt string, args ...any) {
	if w.logger == nil {
		return
	}

	w.logger.Error().Msgf(fmt, args...)
}

func (w *WebsocketClient) logDebugf(fmt string, args ...any) {
	if w.logger == nil {
		return
	}

	w.logger.Debug().Msgf(fmt, args...)
}
