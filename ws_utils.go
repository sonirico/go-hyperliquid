package hyperliquid

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func key(args ...string) string {
	return strings.Join(args, ":")
}

// keyUser lower-cases the address: the server answers with the lower case form whatever the
// case of the subscription.
func keyUser(channel, user string, rest ...string) string {
	return key(append([]string{channel, strings.ToLower(user)}, rest...)...)
}

// keyUserDex leaves the default dex, given as "", out of the key.
func keyUserDex(channel, user, dex string) string {
	if dex == "" {
		return keyUser(channel, user)
	}
	return keyUser(channel, user, dex)
}

func keyTrades(coin string) string {
	return key(ChannelTrades, coin)
}

func keyActiveAssetCtx(coin string) string {
	return key(ChannelActiveAssetCtx, coin)
}

func keyFastAssetCtxs() string {
	return key(ChannelFastAssetCtxs)
}

func keyAllDexsAssetCtxs() string {
	return key(ChannelAllDexsAssetCtxs)
}

func keyCandles(symbol, interval string) string {
	return key(ChannelCandle, symbol, interval)
}

func keyL2Book(coin string) string {
	return key(ChannelL2Book, coin)
}

func keyAllMids(dex string) string {
	// The messages of the default dex carry no dex.
	if dex == "" {
		return key(ChannelAllMids)
	}
	return key(ChannelAllMids, dex)
}

// The notification, orderUpdates and user messages do not carry the user, so two subscriptions
// of one channel on the same client share their callbacks.

func keyNotification() string {
	return key(ChannelNotification)
}

func keyOrderUpdates() string {
	return key(ChannelOrderUpdates)
}

func keyUserFills(user string) string {
	return keyUser(ChannelUserFills, user)
}

func keyUserEvents() string {
	return key(ChannelUser)
}

func keyUserFundings(user string) string {
	return keyUser(ChannelUserFundings, user)
}

func keyUserNonFundingLedgerUpdates(user string) string {
	return keyUser(ChannelUserNonFundingLedgerUpdates, user)
}

func keyActiveAssetData(user string, coin string) string {
	return keyUser(ChannelActiveAssetData, user, coin)
}

func keyUserTwapSliceFills(user string) string {
	return keyUser(ChannelUserTwapSliceFills, user)
}

func keyUserTwapHistory(user string) string {
	return keyUser(ChannelUserTwapHistory, user)
}

func keySpotState(user string) string {
	return keyUser(ChannelSpotState, user)
}

func keyAllDexsClearinghouseState(user string) string {
	return keyUser(ChannelAllDexsClearinghouseState, user)
}

func keyOutcomeMetaUpdates() string {
	return key(ChannelOutcomeMetaUpdates)
}

func keyL2(coin string) string {
	return key(ChannelL2, coin)
}

// unmarshalCompressed decodes a base64 string holding a raw DEFLATE stream (RFC 1951, no zlib/gzip wrapper)
// of JSON into v.
func unmarshalCompressed(name string, data []byte, v any) error {
	var b64 string
	if err := json.Unmarshal(data, &b64); err != nil {
		return fmt.Errorf("%s: data is not a string: %w", name, err)
	}

	compressed, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return fmt.Errorf("%s: base64 decode: %w", name, err)
	}

	raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(compressed)))
	if err != nil {
		return fmt.Errorf("%s: inflate: %w", name, err)
	}

	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: json decode: %w", name, err)
	}

	return nil
}

func keyPac() string {
	return key(ChannelPac)
}

func keySac() string {
	return key(ChannelSac)
}

func keyBbo(coin string) string {
	return key(ChannelBbo, coin)
}

func keyClearinghouseState(user, dex string) string {
	return keyUserDex(ChannelClearinghouseState, user, dex)
}

func keyOpenOrders(user, dex string) string {
	return keyUserDex(ChannelOpenOrders, user, dex)
}

func keyTwapStates(user, dex string) string {
	return keyUserDex(ChannelTwapStates, user, dex)
}

func keyWebData3(user string) string {
	return keyUser(ChannelWebData3, user)
}

func keyAssetCtxs(dex string) string {
	return key(ChannelAssetCtxs, dex)
}

func keySpotAssetCtxs() string {
	return key(ChannelSpotAssetCtxs)
}

func keyUserHistoricalOrders(user string) string {
	return keyUser(ChannelUserHistoricalOrders, user)
}
