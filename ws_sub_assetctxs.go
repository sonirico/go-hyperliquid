package hyperliquid

import "fmt"

type AssetCtxsSubscriptionParams struct {
	// Dex is the perp dex name, empty for the default dex
	Dex string
}

func (w *WebsocketClient) AssetCtxs(
	params AssetCtxsSubscriptionParams,
	callback func(WsAssetCtxs, error),
) (*Subscription, error) {
	payload := remoteAssetCtxsSubscriptionPayload{
		Type: ChannelAssetCtxs,
		Dex:  params.Dex,
	}

	return w.subscribe(payload, func(msg any) {
		assetCtxs, ok := msg.(WsAssetCtxs)
		if !ok {
			callback(WsAssetCtxs{}, fmt.Errorf("invalid message type"))
			return
		}

		callback(assetCtxs, nil)
	})
}
