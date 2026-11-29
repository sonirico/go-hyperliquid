package hyperliquid

import "fmt"

type UserHistoricalOrdersSubscriptionParams struct {
	User string
}

func (w *WebsocketClient) UserHistoricalOrders(
	params UserHistoricalOrdersSubscriptionParams,
	callback func(WsUserHistoricalOrders, error),
) (*Subscription, error) {
	payload := remoteUserHistoricalOrdersSubscriptionPayload{
		Type: ChannelUserHistoricalOrders,
		User: params.User,
	}

	return w.subscribe(payload, func(msg any) {
		userHistoricalOrders, ok := msg.(WsUserHistoricalOrders)
		if !ok {
			callback(WsUserHistoricalOrders{}, fmt.Errorf("invalid message type"))
			return
		}

		callback(userHistoricalOrders, nil)
	})
}
