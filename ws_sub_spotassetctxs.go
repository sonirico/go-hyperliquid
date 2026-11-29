package hyperliquid

import "fmt"

func (w *WebsocketClient) SpotAssetCtxs(
	callback func(WsSpotAssetCtxs, error),
) (*Subscription, error) {
	payload := remoteSpotAssetCtxsSubscriptionPayload{
		Type: ChannelSpotAssetCtxs,
	}

	return w.subscribe(payload, func(msg any) {
		spotAssetCtxs, ok := msg.(WsSpotAssetCtxs)
		if !ok {
			callback(nil, fmt.Errorf("invalid message type"))
			return
		}

		callback(spotAssetCtxs, nil)
	})
}
