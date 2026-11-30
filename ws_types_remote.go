package hyperliquid

import "github.com/sonirico/vago/fp"

//go:generate easyjson -all

type remoteL2BookSubscriptionPayload struct {
	Type     string `json:"type"`
	Coin     string `json:"coin"`
	NSigFigs int    `json:"nSigFigs,omitempty"`
	Mantissa int    `json:"mantissa,omitempty"`
	Fast     bool   `json:"fast,omitempty"`
}

func (p remoteL2BookSubscriptionPayload) Key() string {
	// Deliberately exclude NSigFigs, Mantissa and Fast.
	return keyL2Book(p.Coin)
}

type remoteTradesSubscriptionPayload struct {
	Type string `json:"type"`
	Coin string `json:"coin"`
}

func (p remoteTradesSubscriptionPayload) Key() string {
	return keyTrades(p.Coin)
}

type remoteActiveAssetCtxSubscriptionPayload struct {
	Type string `json:"type"`
	Coin string `json:"coin"`
}

func (p remoteActiveAssetCtxSubscriptionPayload) Key() string {
	return keyActiveAssetCtx(p.Coin)
}

type remoteFastAssetCtxsSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remoteFastAssetCtxsSubscriptionPayload) Key() string {
	return keyFastAssetCtxs()
}

type remoteAllDexsAssetCtxsSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remoteAllDexsAssetCtxsSubscriptionPayload) Key() string {
	return keyAllDexsAssetCtxs()
}

type remoteCandlesSubscriptionPayload struct {
	Type     string `json:"type"`
	Coin     string `json:"coin"`
	Interval string `json:"interval"`
}

func (p remoteCandlesSubscriptionPayload) Key() string {
	return keyCandles(p.Coin, p.Interval)
}

type remoteAllMidsSubscriptionPayload struct {
	Type string  `json:"type"`
	Dex  *string `json:"dex,omitempty"`
}

func (p remoteAllMidsSubscriptionPayload) Key() string {
	return keyAllMids(fp.OptionFromPtr(p.Dex).UnwrapOr(""))
}

type remoteNotificationSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteNotificationSubscriptionPayload) Key() string {
	return keyNotification()
}

type remoteOrderUpdatesSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteOrderUpdatesSubscriptionPayload) Key() string {
	return keyOrderUpdates()
}

type remoteOrderFillsSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteOrderFillsSubscriptionPayload) Key() string {
	return keyUserFills(p.User)
}

type remoteUserEventsSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserEventsSubscriptionPayload) Key() string {
	return keyUserEvents()
}

type remoteUserFundingsSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserFundingsSubscriptionPayload) Key() string {
	return keyUserFundings(p.User)
}

type remoteUserNonFundingLedgerUpdatesSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserNonFundingLedgerUpdatesSubscriptionPayload) Key() string {
	return keyUserNonFundingLedgerUpdates(p.User)
}

type remoteActiveAssetDataSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
	Coin string `json:"coin"`
}

func (p remoteActiveAssetDataSubscriptionPayload) Key() string {
	return keyActiveAssetData(p.User, p.Coin)
}

type remoteUserTwapSliceFillsSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserTwapSliceFillsSubscriptionPayload) Key() string {
	return keyUserTwapSliceFills(p.User)
}

type remoteUserTwapHistorySubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserTwapHistorySubscriptionPayload) Key() string {
	return keyUserTwapHistory(p.User)
}

type remoteSpotStateSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteSpotStateSubscriptionPayload) Key() string {
	return keySpotState(p.User)
}

type remoteAllDexsClearinghouseStateSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteAllDexsClearinghouseStateSubscriptionPayload) Key() string {
	return keyAllDexsClearinghouseState(p.User)
}

type remoteOutcomeMetaUpdatesSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remoteOutcomeMetaUpdatesSubscriptionPayload) Key() string {
	return keyOutcomeMetaUpdates()
}

type remoteL2SubscriptionPayload struct {
	Type     string `json:"type"`
	Coin     string `json:"c"`
	NSigFigs int    `json:"s,omitempty"`
	Mantissa int    `json:"m,omitempty"`
}

func (p remoteL2SubscriptionPayload) Key() string {
	// Deliberately exclude NSigFigs and Mantissa.
	return keyL2(p.Coin)
}

type remotePacSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remotePacSubscriptionPayload) Key() string {
	return keyPac()
}

type remoteSacSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remoteSacSubscriptionPayload) Key() string {
	return keySac()
}

type remoteBboSubscriptionPayload struct {
	Type string `json:"type"`
	Coin string `json:"coin"`
}

func (p remoteBboSubscriptionPayload) Key() string {
	// Deliberately exclude NSigFigs and Mantissa.
	return keyBbo(p.Coin)
}

type remoteClearinghouseStateSubscriptionPayload struct {
	Type string  `json:"type"`
	User string  `json:"user"`
	Dex  *string `json:"dex,omitempty"`
}

func (p remoteClearinghouseStateSubscriptionPayload) Key() string {
	return keyClearinghouseState(p.User, fp.OptionFromPtr(p.Dex).UnwrapOr(""))
}

type remoteOpenOrdersSubscriptionPayload struct {
	Type string  `json:"type"`
	User string  `json:"user"`
	Dex  *string `json:"dex,omitempty"`
}

func (p remoteOpenOrdersSubscriptionPayload) Key() string {
	return keyOpenOrders(p.User, fp.OptionFromPtr(p.Dex).UnwrapOr(""))
}

type remoteTwapStatesSubscriptionPayload struct {
	Type string  `json:"type"`
	User string  `json:"user"`
	Dex  *string `json:"dex,omitempty"`
}

func (p remoteTwapStatesSubscriptionPayload) Key() string {
	return keyTwapStates(p.User, fp.OptionFromPtr(p.Dex).UnwrapOr(""))
}

type remoteWebData3SubscriptionPayload struct {
	Type string  `json:"type"`
	User string  `json:"user"`
	Dex  *string `json:"dex,omitempty"`
}

func (p remoteWebData3SubscriptionPayload) Key() string {
	// Deliberately exclude Dex: the server ignores it and the message does not carry it.
	return keyWebData3(p.User)
}

type remoteAssetCtxsSubscriptionPayload struct {
	Type string `json:"type"`
	Dex  string `json:"dex,omitempty"`
}

func (p remoteAssetCtxsSubscriptionPayload) Key() string {
	return keyAssetCtxs(p.Dex)
}

type remoteSpotAssetCtxsSubscriptionPayload struct {
	Type string `json:"type"`
}

func (p remoteSpotAssetCtxsSubscriptionPayload) Key() string {
	return keySpotAssetCtxs()
}

type remoteUserHistoricalOrdersSubscriptionPayload struct {
	Type string `json:"type"`
	User string `json:"user"`
}

func (p remoteUserHistoricalOrdersSubscriptionPayload) Key() string {
	return keyUserHistoricalOrders(p.User)
}
