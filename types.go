package hyperliquid

import (
	json "encoding/json"
)

//go:generate easyjson -all

type Side string

const (
	SideAsk Side = "A"
	SideBid Side = "B"
)

const (
	GroupingNA           = "na"
	GroupingNormalTpsl   = "normalTpsl"
	GroupingPositionTpls = "positionTpsl"
)

// Constants for default values
const (
	DefaultSlippage = 0.05 // 5%
)

type Tif string

// Order Time-in-Force constants
const (
	// Add Liquidity Only
	TifAlo Tif = "Alo"
	// Immediate or Cancel
	TifIoc Tif = "Ioc"
	// Good Till Cancel
	TifGtc Tif = "Gtc"
	// FrontEnd Market Order
	TifFrontendMarket Tif = "FrontendMarket"
)

type Tpsl string // Advanced order type

const (
	TakeProfit Tpsl = "tp"
	StopLoss   Tpsl = "sl"
)

type AssetInfo struct {
	Name                   string `json:"name"`
	SzDecimals             int    `json:"szDecimals"`
	MaxLeverage            int    `json:"maxLeverage"`
	MarginTableId          int    `json:"marginTableId"`
	OnlyIsolated           bool   `json:"onlyIsolated"`
	IsDelisted             bool   `json:"isDelisted"`
	MarginMode             string `json:"marginMode,omitempty"`
	GrowthMode             string `json:"growthMode,omitempty"`
	DeployerFeeScale       string `json:"deployerFeeScale,omitempty"`
	LastFeeScaleChangeTime string `json:"lastFeeScaleChangeTime,omitempty"`
}

type MarginTier struct {
	LowerBound  string `json:"lowerBound"`
	MaxLeverage int    `json:"maxLeverage"`
}

type MarginTable struct {
	ID          int
	Description string       `json:"description"`
	MarginTiers []MarginTier `json:"marginTiers"`
}

type Meta struct {
	Universe        []AssetInfo   `json:"universe"`
	MarginTables    []MarginTable `json:"marginTables"`
	CollateralToken int           `json:"collateralToken"`
}

type AssetCtx struct {
	Funding      string   `json:"funding"`
	OpenInterest string   `json:"openInterest"`
	PrevDayPx    string   `json:"prevDayPx"`
	DayNtlVlm    string   `json:"dayNtlVlm"`
	Premium      string   `json:"premium"`
	OraclePx     string   `json:"oraclePx"`
	MarkPx       string   `json:"markPx"`
	MidPx        string   `json:"midPx"`
	ImpactPxs    []string `json:"impactPxs"`
	DayBaseVlm   string   `json:"dayBaseVlm,omitempty"`
}

type AssetCtxs []AssetCtx

// MetaAndAssetCtxsParams contains optional parameters for MetaAndAssetCtxs request
type MetaAndAssetCtxsParams struct {
	// Dex specifies the DEX to query. If nil or empty string, queries the default (first) perp dex.
	Dex *string
}

// MetaAndAssetCtxs has no JSON annotation because it cannot be directly unmarshalled from the response
type MetaAndAssetCtxs struct {
	Meta
	Ctxs []AssetCtx
}

type SpotAssetInfo struct {
	Name        string `json:"name"`
	Tokens      []int  `json:"tokens"`
	Index       int    `json:"index"`
	IsCanonical bool   `json:"isCanonical"`
}

type EvmContract struct {
	Address             string `json:"address"`
	EvmExtraWeiDecimals int    `json:"evm_extra_wei_decimals"`
}

type SpotTokenInfo struct {
	Name                    string       `json:"name"`
	SzDecimals              int          `json:"szDecimals"`
	WeiDecimals             int          `json:"weiDecimals"`
	Index                   int          `json:"index"`
	TokenID                 string       `json:"tokenId"`
	IsCanonical             bool         `json:"isCanonical"`
	EvmContract             *EvmContract `json:"evmContract"`
	FullName                *string      `json:"fullName"`
	DeployerTradingFeeShare string       `json:"deployerTradingFeeShare"`
	DeployerLabel           *string      `json:"deployerLabel,omitempty"`
}

type SpotMeta struct {
	Universe []SpotAssetInfo `json:"universe"`
	Tokens   []SpotTokenInfo `json:"tokens"`
}

type SpotAssetCtx struct {
	DayNtlVlm         string  `json:"dayNtlVlm"`
	MarkPx            string  `json:"markPx"`
	MidPx             *string `json:"midPx"`
	PrevDayPx         string  `json:"prevDayPx"`
	CirculatingSupply string  `json:"circulatingSupply"`
	Coin              string  `json:"coin"`
	TotalSupply       string  `json:"totalSupply"`
	DayBaseVlm        string  `json:"dayBaseVlm"`
}

// SpotMetaAndAssetCtxs has no JSON annotation because it cannot be directly unmarshalled from the response
type SpotMetaAndAssetCtxs struct {
	Meta SpotMeta
	Ctxs []SpotAssetCtx
}

// WsMsg represents a WebSocket message with a channel and data payload.
type WsMsg struct {
	Channel string         `json:"channel"`
	Data    map[string]any `json:"data"`
}

type OrderType struct {
	Limit   *LimitOrderType   `json:"limit,omitempty"`
	Trigger *TriggerOrderType `json:"trigger,omitempty"`
}

type LimitOrderType struct {
	Tif Tif `json:"tif"` // TifAlo, TifIoc, TifGtc
}

type TriggerOrderType struct {
	TriggerPx float64 `json:"triggerPx" msgpack:"triggerPx"`
	IsMarket  bool    `json:"isMarket"  msgpack:"isMarket"`
	Tpsl      Tpsl    `json:"tpsl"      msgpack:"tpsl"` // "tp" or "sl"
}

type BuilderInfo struct {
	Builder string `json:"b" msgpack:"b"`
	Fee     int    `json:"f" msgpack:"f"`
}

type CancelRequest struct {
	Coin string `json:"coin"`
	Oid  int64  `json:"oid"`
}

type CancelByCloidRequest struct {
	Coin  string `json:"coin"`
	Cloid string `json:"cloid"`
}

type Cloid struct {
	Value string
}

func (c Cloid) ToRaw() string {
	return c.Value
}

type PerpDexSchemaInput struct {
	FullName        string  `json:"fullName"`
	CollateralToken int     `json:"collateralToken"`
	OracleUpdater   *string `json:"oracleUpdater"`
}

type AssetPosition struct {
	Position Position `json:"position"`
	Type     string   `json:"type"`
}

type Position struct {
	Coin           string      `json:"coin"`
	EntryPx        *string     `json:"entryPx"`
	Leverage       Leverage    `json:"leverage"`
	LiquidationPx  *string     `json:"liquidationPx"`
	MarginUsed     string      `json:"marginUsed"`
	PositionValue  string      `json:"positionValue"`
	ReturnOnEquity string      `json:"returnOnEquity"`
	Szi            string      `json:"szi"`
	UnrealizedPnl  string      `json:"unrealizedPnl"`
	CumFunding     *CumFunding `json:"cumFunding,omitempty"`
	MaxLeverage    int         `json:"maxLeverage"`
}

type Leverage struct {
	Type   string  `json:"type"`
	Value  int     `json:"value"`
	RawUsd *string `json:"rawUsd,omitempty"`
}

type CumFunding struct {
	AllTime     string `json:"allTime"`
	SinceChange string `json:"sinceChange"`
	SinceOpen   string `json:"sinceOpen"`
}

type UserState struct {
	AssetPositions             []AssetPosition `json:"assetPositions"`
	CrossMarginSummary         MarginSummary   `json:"crossMarginSummary"`
	MarginSummary              MarginSummary   `json:"marginSummary"`
	Withdrawable               string          `json:"withdrawable"`
	Time                       int64           `json:"time"`
	CrossMaintenanceMarginUsed string          `json:"crossMaintenanceMarginUsed"`
}

type SpotBalance struct {
	Coin     string `json:"coin"`
	Token    int    `json:"token"`
	Hold     string `json:"hold"`
	Total    string `json:"total"`
	EntryNtl string `json:"entryNtl"`
	// portfolio margin accounts only
	Ltv      string `json:"ltv,omitempty"`
	SpotHold string `json:"spotHold,omitempty"`
	Borrowed string `json:"borrowed,omitempty"`
	Supplied string `json:"supplied,omitempty"`
}

//easyjson:skip
type SpotUserState struct {
	Balances                         []SpotBalance         `json:"balances"`
	TokenToAvailableAfterMaintenance []Tuple2[int, string] `json:"tokenToAvailableAfterMaintenance"`

	// portfolio margin accounts only
	PortfolioMarginEnabled      bool                  `json:"portfolioMarginEnabled,omitempty"`
	PortfolioMarginRatio        string                `json:"portfolioMarginRatio,omitempty"`
	TokenToPortfolioBorrowRatio []Tuple2[int, string] `json:"tokenToPortfolioBorrowRatio"`
	TokenToPortfolioSupplyRatio []Tuple2[int, string] `json:"tokenToPortfolioSupplyRatio"`
}

type MarginSummary struct {
	AccountValue    string `json:"accountValue"`
	TotalMarginUsed string `json:"totalMarginUsed"`
	TotalNtlPos     string `json:"totalNtlPos"`
	TotalRawUsd     string `json:"totalRawUsd"`
}

type OpenOrder struct {
	Coin      string  `json:"coin"`
	Cloid     *string `json:"cloid,omitempty"`
	LimitPx   float64 `json:"limitPx,string"`
	Oid       int64   `json:"oid"`
	OrigSz    float64 `json:"origSz,string"`
	Side      string  `json:"side"`
	Size      float64 `json:"sz,string"`
	Timestamp int64   `json:"timestamp"`
	// ReduceOnly is only sent when true.
	ReduceOnly bool `json:"reduceOnly,omitempty"`
}

type FrontendOpenOrder struct {
	Coin             string              `json:"coin"`
	IsPositionTpSl   bool                `json:"isPositionTpsl"`
	IsTrigger        bool                `json:"isTrigger"`
	LimitPx          float64             `json:"limitPx,string"`
	Oid              int64               `json:"oid"`
	OrderType        string              `json:"orderType"`
	OrigSz           float64             `json:"origSz,string"`
	ReduceOnly       bool                `json:"reduceOnly"`
	Side             OrderSide           `json:"side"`
	Sz               float64             `json:"sz,string"`
	Timestamp        int64               `json:"timestamp"`
	TriggerCondition string              `json:"triggerCondition"`
	TriggerPx        float64             `json:"triggerPx,string"`
	Children         []FrontendOpenOrder `json:"children"`
	Tif              *string             `json:"tif"`
	Cloid            *string             `json:"cloid"`
}

type OrderSide string

const (
	OrderSideAsk OrderSide = "A"
	OrderSideBid OrderSide = "B"
)

type QueriedOrder struct {
	Coin             string         `json:"coin"`
	Side             OrderSide      `json:"side"`
	LimitPx          string         `json:"limitPx"`
	Sz               string         `json:"sz"`
	Oid              int64          `json:"oid"`
	Timestamp        int64          `json:"timestamp"`
	TriggerCondition string         `json:"triggerCondition"`
	IsTrigger        bool           `json:"isTrigger"`
	TriggerPx        string         `json:"triggerPx"`
	Children         []QueriedOrder `json:"children"`
	IsPositionTpsl   bool           `json:"isPositionTpsl"`
	ReduceOnly       bool           `json:"reduceOnly"`
	OrderType        string         `json:"orderType"`
	OrigSz           string         `json:"origSz"`
	Tif              Tif            `json:"tif"`
	Cloid            *string        `json:"cloid"`
}

type OrderQueryResponse struct {
	Order           QueriedOrder     `json:"order"`
	Status          OrderStatusValue `json:"status"`
	StatusTimestamp int64            `json:"statusTimestamp"`
}

type OrderStatusValue string

const (
	// Placed successfully
	OrderStatusValueOpen OrderStatusValue = "open"
	// Filled
	OrderStatusValueFilled OrderStatusValue = "filled"
	// Canceled by user
	OrderStatusValueCanceled OrderStatusValue = "canceled"
	// Trigger order triggered
	OrderStatusValueTriggered OrderStatusValue = "triggered"
	// Rejected at time of placement
	OrderStatusValueRejected OrderStatusValue = "rejected"
	// Canceled because insufficient margin to fill
	OrderStatusValueMarginCanceled OrderStatusValue = "marginCanceled"
	// Vaults only. Canceled due to a user's withdrawal from vault
	OrderStatusValueVaultWithdrawalCanceled OrderStatusValue = "vaultWithdrawalCanceled"
	// Canceled due to order being too aggressive when open interest was at cap
	OrderStatusValueOpenInterestCapCanceled OrderStatusValue = "openInterestCapCanceled"
	// Canceled due to self-trade prevention
	OrderStatusValueSelfTradeCanceled OrderStatusValue = "selfTradeCanceled"
	// Canceled reduced-only order that does not reduce position
	OrderStatusValueReduceOnlyCanceled OrderStatusValue = "reduceOnlyCanceled"
	// TP/SL only. Canceled due to sibling ordering being filled
	OrderStatusValueSiblingFilledCanceled OrderStatusValue = "siblingFilledCanceled"
	// Canceled due to asset delisting
	OrderStatusValueDelistedCanceled OrderStatusValue = "delistedCanceled"
	// Canceled due to liquidation
	OrderStatusValueLiquidatedCanceled OrderStatusValue = "liquidatedCanceled"
	// API only. Canceled due to exceeding scheduled cancel deadline (dead man's switch)
	OrderStatusValueScheduledCancel OrderStatusValue = "scheduledCancel"
	// Rejected due to invalid tick price
	OrderStatusValueTickRejected OrderStatusValue = "tickRejected"
	// Rejected due to order notional below minimum
	OrderStatusValueMinTradeNtlRejected OrderStatusValue = "minTradeNtlRejected"
	// Rejected due to insufficient margin
	OrderStatusValuePerpMarginRejected OrderStatusValue = "perpMarginRejected"
	// Rejected due to reduce only
	OrderStatusValueReduceOnlyRejected OrderStatusValue = "reduceOnlyRejected"
	// Rejected due to post-only immediate match
	OrderStatusValueBadAloPxRejected OrderStatusValue = "badAloPxRejected"
	// Rejected due to IOC not able to match
	OrderStatusValueIocCancelRejected OrderStatusValue = "iocCancelRejected"
	// Rejected due to invalid TP/SL price
	OrderStatusValueBadTriggerPxRejected OrderStatusValue = "badTriggerPxRejected"
	// Rejected due to lack of liquidity for market order
	OrderStatusValueMarketOrderNoLiquidityRejected OrderStatusValue = "marketOrderNoLiquidityRejected"
	// Rejected due to open interest cap
	OrderStatusValuePositionIncreaseAtOpenInterestCapRejected OrderStatusValue = "positionIncreaseAtOpenInterestCapRejected"
	// Rejected due to open interest cap
	OrderStatusValuePositionFlipAtOpenInterestCapRejected OrderStatusValue = "positionFlipAtOpenInterestCapRejected"
	// Rejected due to price too aggressive at open interest cap
	OrderStatusValueTooAggressiveAtOpenInterestCapRejected OrderStatusValue = "tooAggressiveAtOpenInterestCapRejected"
	// Rejected due to open interest cap
	OrderStatusValueOpenInterestIncreaseRejected OrderStatusValue = "openInterestIncreaseRejected"
	// Rejected due to insufficient spot balance
	OrderStatusValueInsufficientSpotBalanceRejected OrderStatusValue = "insufficientSpotBalanceRejected"
	// Rejected due to price too far from oracle
	OrderStatusValueOracleRejected OrderStatusValue = "oracleRejected"
	// Rejected due to exceeding margin tier limit at current leverage
	OrderStatusValuePerpMaxPositionRejected OrderStatusValue = "perpMaxPositionRejected"
)

type OrderQueryStatus string

const (
	OrderQueryStatusSuccess OrderQueryStatus = "order"
	OrderQueryStatusError   OrderQueryStatus = "unknownOid"
)

type OrderQueryResult struct {
	Status OrderQueryStatus   `json:"status"`
	Order  OrderQueryResponse `json:"order,omitempty"`
}

type Fill struct {
	ClosedPnl     string  `json:"closedPnl"`
	Coin          string  `json:"coin"`
	Crossed       bool    `json:"crossed"`
	Dir           string  `json:"dir"`
	Hash          string  `json:"hash"`
	Oid           int64   `json:"oid"`
	Price         string  `json:"px"`
	Side          string  `json:"side"`
	StartPosition string  `json:"startPosition"`
	Size          string  `json:"sz"`
	Time          int64   `json:"time"`
	Fee           string  `json:"fee"`
	FeeToken      string  `json:"feeToken"`
	BuilderFee    string  `json:"builderFee,omitempty"`
	Tid           int64   `json:"tid"`
	Cloid         *string `json:"cloid,omitempty"`
	TwapId        *int64  `json:"twapId"`
	// Liquidation is only set on fills that are part of a liquidation.
	Liquidation *FillLiquidation `json:"liquidation,omitempty"`
}

type UserFillsParams struct {
	Address         string
	AggregateByTime *bool
}

type FundingHistory struct {
	Coin        string `json:"coin"`
	FundingRate string `json:"fundingRate"`
	Premium     string `json:"premium"`
	Time        int64  `json:"time"`
}

type UserFundingHistory struct {
	Delta Delta  `json:"delta"`
	Hash  string `json:"hash"`
	Time  int64  `json:"time"`
}

type Delta struct {
	Coin        string `json:"coin"`
	FundingRate string `json:"fundingRate"`
	NSamples    *int   `json:"nSamples"`
	Size        string `json:"szi"`
	Type        string `json:"type"`
	USDC        string `json:"usdc"`
}

type UserNonFundingLedgerUpdates struct {
	Delta LedgerDelta `json:"delta"`
	Hash  string      `json:"hash"`
	Time  int64       `json:"time"`
}

type LedgerDelta struct {
	Type           string `json:"type"`
	USDC           string `json:"usdc"`
	User           string `json:"user"`
	Destination    string `json:"destination"`
	Fee            string `json:"fee"`
	Token          string `json:"token"`
	UsdcValue      string `json:"usdcValue"`
	SourceDex      string `json:"sourceDex"`
	DestinationDex string `json:"destinationDex"`

	// transfers and sends
	Amount         string  `json:"amount,omitempty"`
	NativeTokenFee string  `json:"nativeTokenFee,omitempty"`
	FeeToken       *string `json:"feeToken,omitempty"`
	Nonce          *int64  `json:"nonce,omitempty"`
	ToPerp         *bool   `json:"toPerp,omitempty"`

	// vaults
	Vault           string `json:"vault,omitempty"`
	RequestedUsd    string `json:"requestedUsd,omitempty"`
	Commission      string `json:"commission,omitempty"`
	ClosingCost     string `json:"closingCost,omitempty"`
	Basis           string `json:"basis,omitempty"`
	NetWithdrawnUsd string `json:"netWithdrawnUsd,omitempty"`

	// liquidation
	LiquidatedNtlPos    string               `json:"liquidatedNtlPos,omitempty"`
	AccountValue        string               `json:"accountValue,omitempty"`
	LeverageType        string               `json:"leverageType,omitempty"` // "Cross" or "Isolated"
	LiquidatedPositions []LiquidatedPosition `json:"liquidatedPositions,omitempty"`

	// staking, borrow/lend and dex abstraction
	IsDeposit      *bool  `json:"isDeposit,omitempty"`
	Operation      string `json:"operation,omitempty"` // "supply", "withdraw", "repay" or "borrow"
	InterestAmount string `json:"interestAmount,omitempty"`
	Dex            string `json:"dex,omitempty"`
}

type LiquidatedPosition struct {
	Coin string `json:"coin"`
	Szi  string `json:"szi"`
}

type UserFees struct {
	ActiveReferralDiscount string          `json:"activeReferralDiscount"`
	DailyUserVolume        []UserVolume    `json:"dailyUserVlm"`
	FeeSchedule            FeeSchedule     `json:"feeSchedule"`
	UserAddRate            string          `json:"userAddRate"`
	UserCrossRate          string          `json:"userCrossRate"`
	UserSpotCrossRate      string          `json:"userSpotCrossRate"`
	UserSpotAddRate        string          `json:"userSpotAddRate"`
	ActiveStakingDiscount  StakingDiscount `json:"activeStakingDiscount"`
	// Deprecated: mainnet no longer sends it, use TokenToFeeTrialEscrow.
	FeeTrialEscrow string `json:"feeTrialEscrow"`
	// Array of [token index, escrowed amount] tuples
	TokenToFeeTrialEscrow []Tuple2[int, string] `json:"tokenToFeeTrialEscrow"`
	// Deprecated: mainnet no longer sends it.
	NextTrialAvailableTimestamp *int64          `json:"nextTrialAvailableTimestamp"`
	LastFinishedTrial           json.RawMessage `json:"lastFinishedTrial"`
	StakingLink                 json.RawMessage `json:"stakingLink"`
	Trial                       json.RawMessage `json:"trial"`
}

type StakingDiscount struct {
	BpsOfMaxSupply string `json:"bpsOfMaxSupply"`
	Discount       string `json:"discount"`
}

type UserActiveAssetData struct {
	User             string   `json:"user"`
	Coin             string   `json:"coin"`
	Leverage         Leverage `json:"leverage"`
	MaxTradeSzs      []string `json:"maxTradeSzs"`
	AvailableToTrade []string `json:"availableToTrade"`
	MarkPx           string   `json:"markPx"`
}

type UserVolume struct {
	Date      string `json:"date"`
	Exchange  string `json:"exchange"`
	UserAdd   string `json:"userAdd"`
	UserCross string `json:"userCross"`
}

type FeeSchedule struct {
	Add                  string            `json:"add"`
	Cross                string            `json:"cross"`
	ReferralDiscount     string            `json:"referralDiscount"`
	Tiers                Tiers             `json:"tiers"`
	SpotAdd              string            `json:"spotAdd"`
	SpotCross            string            `json:"spotCross"`
	StakingDiscountTiers []StakingDiscount `json:"stakingDiscountTiers"`
}

type Tiers struct {
	MM  []MMTier  `json:"mm"`
	VIP []VIPTier `json:"vip"`
}

type MMTier struct {
	Add                  string `json:"add"`
	MakerFractionCutoff  string `json:"makerFractionCutoff"`
	TrialMinAccountValue string `json:"trialMinAccountValue"`
}

type VIPTier struct {
	Add                  string `json:"add"`
	Cross                string `json:"cross"`
	NtlCutoff            string `json:"ntlCutoff"`
	SpotAdd              string `json:"spotAdd"`
	SpotCross            string `json:"spotCross"`
	TrialMinAccountValue string `json:"trialMinAccountValue"`
}

type StakingSummary struct {
	Delegated              string `json:"delegated"`
	Undelegated            string `json:"undelegated"`
	TotalPendingWithdrawal string `json:"totalPendingWithdrawal"`
	NPendingWithdrawals    int    `json:"nPendingWithdrawals"`
}

type StakingDelegation struct {
	Validator            string `json:"validator"`
	Amount               string `json:"amount"`
	LockedUntilTimestamp int64  `json:"lockedUntilTimestamp"`
}

type StakingReward struct {
	Time        int64  `json:"time"`
	Source      string `json:"source"`
	TotalAmount string `json:"totalAmount"`
}

type TwapSliceFill struct {
	Fill   Fill  `json:"fill"`
	TwapId int64 `json:"twapId"`
}

type DelegatorHistoryEntry struct {
	Time  int64           `json:"time"`
	Hash  string          `json:"hash"`
	Delta json.RawMessage `json:"delta"`
}

type ReferralReferredBy struct {
	Code     string `json:"code"`
	Referrer string `json:"referrer"`
}

type ReferralTokenState struct {
	CumVlm           string `json:"cumVlm"`
	UnclaimedRewards string `json:"unclaimedRewards"`
	ClaimedRewards   string `json:"claimedRewards"`
	BuilderRewards   string `json:"builderRewards"`
}

type ReferrerState struct {
	Stage string          `json:"stage"`
	Data  json.RawMessage `json:"data,omitempty"`
}

//easyjson:skip
type ReferralState struct {
	ReferredBy       *ReferralReferredBy               `json:"referredBy"`
	CumVlm           string                            `json:"cumVlm"`
	UnclaimedRewards string                            `json:"unclaimedRewards"`
	ClaimedRewards   string                            `json:"claimedRewards"`
	BuilderRewards   string                            `json:"builderRewards"`
	ReferrerState    ReferrerState                     `json:"referrerState"`
	RewardHistory    []json.RawMessage                 `json:"rewardHistory"`
	TokenToState     []Tuple2[int, ReferralTokenState] `json:"tokenToState"`
}

type SubAccount struct {
	Name               string        `json:"name"`
	SubAccountUser     string        `json:"subAccountUser"`
	Master             string        `json:"master"`
	ClearinghouseState UserState     `json:"clearinghouseState"`
	SpotState          SpotUserState `json:"spotState"`
}

type MultiSigSigner struct {
	AuthorizedUsers []string `json:"authorizedUsers"`
	Threshold       int      `json:"threshold"`
}

type BulkOrderResponse struct {
	Status string        `json:"status"`
	Data   []OrderStatus `json:"data,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type CancelResponse struct {
	Status string     `json:"status"`
	Data   *OpenOrder `json:"data,omitempty"`
	Error  string     `json:"error,omitempty"`
}

type BulkCancelResponse struct {
	Status string      `json:"status"`
	Data   []OpenOrder `json:"data,omitempty"`
	Error  string      `json:"error,omitempty"`
}

type ModifyResponse struct {
	Status string        `json:"status"`
	Data   []OrderStatus `json:"data,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type TransferResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type ApprovalResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type CreateVaultResponse struct {
	Status string `json:"status"`
	Data   string `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

type CreateSubAccountResponse struct {
	Status string `json:"status"`
	Data   string `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

type SetReferrerResponse struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type ScheduleCancelResponse struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// ReserveResponseData represents the parsed success data from a reserve request weight action.
type ReserveResponseData struct {
	Type string `json:"type"`
}
type ReserveRequestWeightResponse struct {
	Status   string               `json:"status"`
	Response *ReserveResponseData `json:"response,omitempty"`
	Error    string               `json:"error,omitempty"`
}

type AgentApprovalResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type MultiSigConversionResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type SpotDeployResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type ValidatorResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type MultiSigResponse struct {
	Status string `json:"status"`
	TxHash string `json:"txHash,omitempty"`
	Error  string `json:"error,omitempty"`
}

type PerpDeployResponse struct {
	Status string `json:"status"`
	// Response is either a string or object `{"type": "...", ...}`
	Response json.RawMessage `json:"response,omitempty"`
	Data     struct {
		Statuses []TxStatus `json:"statuses"`
	} `json:"data"`
}

type TxStatus struct {
	Coin   string `json:"coin"`
	Status string `json:"status"`
}

type TokenDetail struct {
	Name                       string              `json:"name"`
	MaxSupply                  string              `json:"maxSupply"`
	TotalSupply                string              `json:"totalSupply"`
	CirculatingSupply          string              `json:"circulatingSupply"`
	SzDecimals                 int                 `json:"szDecimals"`
	WeiDecimals                int                 `json:"weiDecimals"`
	MidPx                      string              `json:"midPx"`
	MarkPx                     string              `json:"markPx"`
	PrevDayPx                  string              `json:"prevDayPx"`
	Genesis                    *TokenDetailGenesis `json:"genesis"`
	Deployer                   *string             `json:"deployer"`
	DeployGas                  *string             `json:"deployGas"`
	DeployTime                 *string             `json:"deployTime"`
	SeededUsdc                 string              `json:"seededUsdc"`
	NonCirculatingUserBalances [][]string          `json:"nonCirculatingUserBalances"`
	FutureEmissions            string              `json:"futureEmissions"`
}

type TokenDetailGenesis struct {
	UserBalances          [][]string   `json:"userBalances"`
	ExistingTokenBalances []MixedArray `json:"existingTokenBalances"`
	BlacklistUsers        []string     `json:"blacklistUsers"`
}

// PerpDex represents a perpetual DEX
//
//easyjson:skip
type PerpDex struct {
	Name                     string     `json:"name"`
	FullName                 string     `json:"fullName"`
	Deployer                 string     `json:"deployer"`
	OracleUpdater            *string    `json:"oracleUpdater"`
	FeeRecipient             *string    `json:"feeRecipient"`
	AssetToStreamingOiCap    [][]string `json:"assetToStreamingOiCap"`    // Array of [coin, cap] tuples
	AssetToFundingMultiplier [][]string `json:"assetToFundingMultiplier"` // Array of [coin, multiplier] tuples
	// Array of [coin, rate] tuples
	AssetToFundingInterestRate [][]string `json:"assetToFundingInterestRate"`
	// Array of [coin, clamp] tuples
	AssetToFundingClamp [][]string `json:"assetToFundingClamp"`
	// Array of [action, addresses allowed to send it] tuples
	SubDeployers []Tuple2[string, []string] `json:"subDeployers"`
}

// PerpDexLimits represents limits for a builder-deployed perp DEX
type PerpDexLimits struct {
	TotalOiCap     string     `json:"totalOiCap"`
	OiSzCapPerPerp string     `json:"oiSzCapPerPerp"`
	MaxTransferNtl string     `json:"maxTransferNtl"`
	CoinToOiCap    [][]string `json:"coinToOiCap"` // Array of [coin, cap] tuples
}

// PerpDexStatus represents status for a builder-deployed perp DEX
type PerpDexStatus struct {
	TotalNetDeposit string `json:"totalNetDeposit"`
}

// PerpDeployAuctionStatus represents the status of a perp deploy auction
type PerpDeployAuctionStatus struct {
	StartTimeSeconds int64   `json:"startTimeSeconds"`
	DurationSeconds  int64   `json:"durationSeconds"`
	StartGas         string  `json:"startGas"`
	CurrentGas       string  `json:"currentGas"`
	EndGas           *string `json:"endGas"`
}

//easyjson:skip
type SpotDeployTokenState struct {
	Token                        int                      `json:"token"`
	Spec                         SpotDeployTokenSpec      `json:"spec"`
	FullName                     string                   `json:"fullName"`
	DeployerTradingFeeShare      string                   `json:"deployerTradingFeeShare"`
	Spots                        []int                    `json:"spots"`
	MaxSupply                    *string                  `json:"maxSupply"`
	HyperliquidityGenesisBalance string                   `json:"hyperliquidityGenesisBalance"`
	TotalGenesisBalanceWei       string                   `json:"totalGenesisBalanceWei"`
	UserGenesisBalances          []Tuple2[string, string] `json:"userGenesisBalances"`
	ExistingTokenGenesisBalances []json.RawMessage        `json:"existingTokenGenesisBalances"`
	BlacklistUsers               []json.RawMessage        `json:"blacklistUsers"`
}

//easyjson:skip
type SpotDeployState struct {
	States     []SpotDeployTokenState  `json:"states"`
	GasAuction PerpDeployAuctionStatus `json:"gasAuction"`
}

type OutcomeDeployerLimits struct {
	NDailyOutcomesRemaining  int `json:"nDailyOutcomesRemaining"`
	NActiveOutcomesRemaining int `json:"nActiveOutcomesRemaining"`
}

//easyjson:skip
type OutcomeTemplate struct {
	ID          string                   `json:"id"`
	Role        json.RawMessage          `json:"role"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Keywords    []Tuple2[string, string] `json:"keywords"`
}

type PerpAnnotation struct {
	Category    string   `json:"category"`
	Description string   `json:"description"`
	DisplayName *string  `json:"displayName"`
	Keywords    []string `json:"keywords"`
}

type PerpConciseAnnotation struct {
	Category    string   `json:"category"`
	DisplayName *string  `json:"displayName"`
	Keywords    []string `json:"keywords"`
}

type SettledOutcome struct {
	Spec           OutcomeMetaOutcome `json:"spec"`
	SettleFraction string             `json:"settleFraction"`
	Details        string             `json:"details"`
}

// AccountHistory represents historical portfolio data for a specific time range
type AccountHistory struct {
	AccountValueHistory []MixedArray `json:"accountValueHistory"` // [timestamp, value]
	PnlHistory          []MixedArray `json:"pnlHistory"`          // [timestamp, value]
	Vlm                 string       `json:"vlm"`
}

// Portfolio represents a user's portfolio
type Portfolio []MixedValue // [string, AccountHistory]

// VaultEquity represents a user's vault equity
type VaultEquity struct {
	LockedUntilTimestamp int64  `json:"lockedUntilTimestamp"`
	Equity               string `json:"equity"`
	VaultAddress         string `json:"vaultAddress"`
}

type VaultFollower struct {
	User           string `json:"user"`
	VaultEquity    string `json:"vaultEquity"`
	Pnl            string `json:"pnl"`
	AllTimePnl     string `json:"allTimePnl"`
	DaysFollowing  int    `json:"daysFollowing"`
	VaultEntryTime int64  `json:"vaultEntryTime"`
	LockupUntil    int64  `json:"lockupUntil"`
}

type VaultRelationship struct {
	Type string `json:"type"`
	Data struct {
		ChildAddresses []string `json:"childAddresses"`
	} `json:"data"`
}

type VaultDetails struct {
	Name                  string             `json:"name"`
	VaultAddress          string             `json:"vaultAddress"`
	Leader                string             `json:"leader"`
	Description           string             `json:"description"`
	Portfolio             Portfolio          `json:"portfolio"`
	Apr                   float64            `json:"apr"`
	FollowerState         json.RawMessage    `json:"followerState"`
	LeaderFraction        float64            `json:"leaderFraction"`
	LeaderCommission      float64            `json:"leaderCommission"`
	Followers             []VaultFollower    `json:"followers"`
	MaxDistributable      float64            `json:"maxDistributable"`
	MaxWithdrawable       float64            `json:"maxWithdrawable"`
	IsClosed              bool               `json:"isClosed"`
	Relationship          *VaultRelationship `json:"relationship"`
	AllowDeposits         bool               `json:"allowDeposits"`
	AlwaysCloseOnWithdraw bool               `json:"alwaysCloseOnWithdraw"`
}

//easyjson:skip
type OutcomeMeta struct {
	Outcomes  []OutcomeMetaOutcome  `json:"outcomes"`
	Questions []OutcomeMetaQuestion `json:"questions"`
	Deployers []OutcomeMetaDeployer `json:"deployers"`
	FeeScale  string                `json:"feeScale"`
}

//easyjson:skip
type OutcomeMetaDeployer struct {
	Deployer     string                     `json:"deployer"`
	SubDeployers []Tuple2[string, []string] `json:"subDeployers"`
	Venue        string                     `json:"venue"`
}
type OutcomeMetaOutcome struct {
	Outcome          int               `json:"outcome"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	SideSpecs        []OutcomeSideSpec `json:"sideSpecs"`
	QuoteToken       string            `json:"quoteToken"`
	Venue            string            `json:"venue,omitempty"`
	DeployerFeeScale string            `json:"deployerFeeScale,omitempty"`
}
type OutcomeSideSpec struct {
	Name string `json:"name"`
}
type OutcomeMetaQuestion struct {
	Question             int    `json:"question"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	FallbackOutcome      int    `json:"fallbackOutcome"`
	NamedOutcomes        []int  `json:"namedOutcomes"`
	SettledNamedOutcomes []int  `json:"settledNamedOutcomes"`
}
type BorrowLendBalance struct {
	Basis string `json:"basis"`
	Value string `json:"value"`
}
type BorrowLendTokenState struct {
	Borrow BorrowLendBalance `json:"borrow"`
	Supply BorrowLendBalance `json:"supply"`
}
type BorrowLendTokenToState []MixedValue // [int, BorrowLendTokenState]

type BorrowLendUserState struct {
	TokenToState []BorrowLendTokenToState `json:"tokenToState"`
	Health       string                   `json:"health"`
	HealthFactor *string                  `json:"healthFactor"`
}
type BorrowLendReserveState struct {
	BorrowYearlyRate string `json:"borrowYearlyRate"`
	SupplyYearlyRate string `json:"supplyYearlyRate"`
	Balance          string `json:"balance"`
	Utilization      string `json:"utilization"`
	OraclePx         string `json:"oraclePx"`
	LTV              string `json:"ltv"`
	TotalSupplied    string `json:"totalSupplied"`
	TotalBorrowed    string `json:"totalBorrowed"`
}
type BorrowLendReserveStates []MixedValue // [int, BorrowLendReserveState]

type ExtraAgents struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	ValidUntil int    `json:"validUntil"`
}

type OperationType string

const (
	OperationTypeSupply   OperationType = "supply"
	OperationTypeWithdraw OperationType = "withdraw"
	OperationTypeBorrow   OperationType = "borrow"
	OperationTypeRepay    OperationType = "repay"
)

//easyjson:skip
type SubAccount2 struct {
	Name                    string                      `json:"name"`
	SubAccountUser          string                      `json:"subAccountUser"`
	Master                  string                      `json:"master"`
	DexToClearinghouseState []Tuple2[string, UserState] `json:"dexToClearinghouseState"`
	SpotState               SpotUserState               `json:"spotState"`
	Abstraction             string                      `json:"abstraction,omitempty"`
}

type ValidatorSummaryStats struct {
	UptimeFraction string `json:"uptimeFraction"`
	PredictedApr   string `json:"predictedApr"`
	NSamples       int    `json:"nSamples"`
}

//easyjson:skip
type ValidatorSummary struct {
	Validator       string                                  `json:"validator"`
	Signer          string                                  `json:"signer"`
	Name            string                                  `json:"name"`
	Description     string                                  `json:"description"`
	NRecentBlocks   int                                     `json:"nRecentBlocks"`
	Stake           int64                                   `json:"stake"`
	IsJailed        bool                                    `json:"isJailed"`
	UnjailableAfter *int64                                  `json:"unjailableAfter"`
	IsActive        bool                                    `json:"isActive"`
	Commission      string                                  `json:"commission"`
	Stats           []Tuple2[string, ValidatorSummaryStats] `json:"stats"`
}

type LegalCheck struct {
	AcceptedTerms bool   `json:"acceptedTerms"`
	UserAllowed   bool   `json:"userAllowed"`
	Restrictions  string `json:"restrictions"`
}

type PreTransferCheck struct {
	IsSanctioned  bool   `json:"isSanctioned"`
	UserExists    bool   `json:"userExists"`
	Fee           string `json:"fee"`
	UserHasSentTx bool   `json:"userHasSentTx"`
}

type ExchangeStatus struct {
	Time            int64   `json:"time"`
	SpecialStatuses *string `json:"specialStatuses"`
}

type UsdcRouting struct {
	DepositRoute    string `json:"depositRoute"`
	WithdrawalRoute string `json:"withdrawalRoute"`
}
