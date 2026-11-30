package hyperliquid

import (
	"context"
	"encoding/json"
	"fmt"
)

const (
	// spotAssetIndexOffset is the offset added to spot asset indices
	spotAssetIndexOffset = 10000
	// builderPerpAssetBase is the base offset for builder-deployed perp asset ids.
	// See Asset IDs docs: asset = 100000 + perpDexIndex*10000 + indexInMeta.
	builderPerpAssetBase = 100000
)

type Info struct {
	debug          bool
	client         *client
	coinToAsset    map[string]int
	nameToCoin     map[string]string
	assetToDecimal map[int]int
	perpDexName    string
	clientOpts     []ClientOpt
}

func NewInfo(
	ctx context.Context,
	baseURL string,
	skipWS bool,
	meta *Meta,
	spotMeta *SpotMeta,
	perpDexs *MixedArray,
	opts ...InfoOpt,
) (*Info, error) {
	info := &Info{
		coinToAsset:    make(map[string]int),
		nameToCoin:     make(map[string]string),
		assetToDecimal: make(map[int]int),
	}

	for _, opt := range opts {
		opt.Apply(info)
	}

	if info.debug {
		info.clientOpts = append(info.clientOpts, clientOptDebugMode())
	}

	info.client = newClient(baseURL, info.clientOpts...)

	if meta == nil {
		var err error
		meta, err = info.Meta(ctx, info.perpDexName)
		if err != nil {
			return nil, err
		}
	}

	if spotMeta == nil {
		var err error
		spotMeta, err = info.SpotMeta(ctx)
		if err != nil {
			return nil, err
		}
	}

	// Map perp assets
	if info.perpDexName != "" {
		// Builder-deployed perp: compute full asset id as documented.
		if perpDexs == nil {
			var err error
			perpDexsNew, err := info.PerpDexs(ctx)
			perpDexs = &perpDexsNew
			if err != nil {
				return nil, err
			}
		}
		perpDexIndex := -1
		for i, mv := range *perpDexs {
			if mv.Type() != "object" {
				continue
			}
			var pd PerpDex
			if err := mv.Parse(&pd); err == nil && pd.Name == info.perpDexName {
				perpDexIndex = i
				break
			}
		}
		if perpDexIndex < 0 {
			return nil, fmt.Errorf(
				"unknown perp dex %q (not present in /info perpDexs)",
				info.perpDexName,
			)
		}
		base := builderPerpAssetBase + perpDexIndex*10000
		for idxInMeta, assetInfo := range meta.Universe {
			assetID := base + idxInMeta
			info.coinToAsset[assetInfo.Name] = assetID
			info.assetToDecimal[assetID] = assetInfo.SzDecimals
		}
	} else {
		// Default perp dex: asset id is just index in meta universe.
		for asset, assetInfo := range meta.Universe {
			info.coinToAsset[assetInfo.Name] = asset
			info.assetToDecimal[asset] = assetInfo.SzDecimals
		}
	}

	// Build a lookup map from token Index value to SpotTokenInfo, because
	// SpotAssetInfo.Tokens[0] holds a logical token Index, not the array position.
	tokensByIndex := make(map[int]SpotTokenInfo, len(spotMeta.Tokens))
	for _, t := range spotMeta.Tokens {
		tokensByIndex[t.Index] = t
	}

	// Map spot assets starting at 10000
	for _, spotInfo := range spotMeta.Universe {
		asset := spotInfo.Index + spotAssetIndexOffset
		info.coinToAsset[spotInfo.Name] = asset
		if len(spotInfo.Tokens) > 0 {
			if tokenInfo, ok := tokensByIndex[spotInfo.Tokens[0]]; ok {
				info.assetToDecimal[asset] = tokenInfo.SzDecimals
			}
		}
		if len(spotInfo.Tokens) > 1 {
			name := tokensByIndex[spotInfo.Tokens[0]].Name + "/" + tokensByIndex[spotInfo.Tokens[1]].Name
			if _, ok := info.nameToCoin[name]; !ok {
				info.nameToCoin[name] = spotInfo.Name
			}
		}
	}

	return info, nil
}

// postTimeRangeRequest makes a POST request with time range parameters
func (i *Info) postTimeRangeRequest(
	ctx context.Context,
	requestType, user string,
	startTime int64,
	endTime *int64,
	extraParams map[string]any,
) ([]byte, error) {
	payload := map[string]any{
		"type":      requestType,
		"startTime": startTime,
	}
	if user != "" {
		payload["user"] = user
	}
	if endTime != nil {
		payload["endTime"] = *endTime
	}
	for k, v := range extraParams {
		payload[k] = v
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", requestType, err)
	}
	return resp, nil
}

func parseMetaResponse(resp []byte) (*Meta, error) {
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(resp, &meta); err != nil {
		return nil, fmt.Errorf("failed to unmarshal meta response: %w", err)
	}

	var universe []AssetInfo
	if err := json.Unmarshal(meta["universe"], &universe); err != nil {
		return nil, fmt.Errorf("failed to unmarshal universe: %w", err)
	}

	var marginTables [][]any
	if err := json.Unmarshal(meta["marginTables"], &marginTables); err != nil {
		return nil, fmt.Errorf("failed to unmarshal margin tables: %w", err)
	}

	marginTablesResult := make([]MarginTable, len(marginTables))
	for i, marginTable := range marginTables {
		id := marginTable[0].(float64)
		tableBytes, err := json.Marshal(marginTable[1])
		if err != nil {
			return nil, fmt.Errorf("failed to marshal margin table data: %w", err)
		}

		var marginTableData map[string]any
		if err := json.Unmarshal(tableBytes, &marginTableData); err != nil {
			return nil, fmt.Errorf("failed to unmarshal margin table data: %w", err)
		}

		marginTiersBytes, err := json.Marshal(marginTableData["marginTiers"])
		if err != nil {
			return nil, fmt.Errorf("failed to marshal margin tiers: %w", err)
		}

		var marginTiers []MarginTier
		if err := json.Unmarshal(marginTiersBytes, &marginTiers); err != nil {
			return nil, fmt.Errorf("failed to unmarshal margin tiers: %w", err)
		}

		marginTablesResult[i] = MarginTable{
			ID:          int(id),
			Description: marginTableData["description"].(string),
			MarginTiers: marginTiers,
		}
	}

	// Parse collateralToken (index into SpotMeta.Tokens for this dex's quote currency).
	// Default perp dex uses 0 (USDC), builder dexes may use different tokens.
	collateralToken := 0
	if raw, ok := meta["collateralToken"]; ok {
		var ct int
		if err := json.Unmarshal(raw, &ct); err == nil {
			collateralToken = ct
		}
	}

	return &Meta{
		Universe:        universe,
		MarginTables:    marginTablesResult,
		CollateralToken: collateralToken,
	}, nil
}

// Meta retrieves perpetuals metadata
// If dex is empty string, returns metadata for the first perp dex (default)
func (i *Info) Meta(ctx context.Context, dex ...string) (*Meta, error) {
	payload := map[string]any{
		"type": "meta",
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch meta: %w", err)
	}

	return parseMetaResponse(resp)
}

func (i *Info) SpotMeta(ctx context.Context) (*SpotMeta, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "spotMeta",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch spot meta: %w", err)
	}

	var spotMeta SpotMeta
	if err := json.Unmarshal(resp, &spotMeta); err != nil {
		return nil, fmt.Errorf("failed to unmarshal spot meta response: %w", err)
	}

	return &spotMeta, nil
}

// AllPerpMetas retrieves all perpetuals metadata (universe and margin tables)
func (i *Info) AllPerpMetas(ctx context.Context) ([]*Meta, error) {
	payload := map[string]any{
		"type": "allPerpMetas",
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch meta: %w", err)
	}

	var result []any
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal meta and asset contexts: %w", err)
	}

	allPerpMetas := make([]*Meta, len(result))
	for i, meta := range result {
		metaBytes, err := json.Marshal(meta)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal meta: %w", err)
		}

		metaResult, err := parseMetaResponse(metaBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse meta: %w", err)
		}

		allPerpMetas[i] = metaResult
	}
	return allPerpMetas, nil
}

// NameToCoin resolves a spot pair name such as "HYPE/USDC" to the coin the
// API uses for it ("@107"). Any other name is returned as is.
func (i *Info) NameToCoin(name string) string {
	if _, ok := i.coinToAsset[name]; ok {
		return name
	}
	if coin, ok := i.nameToCoin[name]; ok {
		return coin
	}
	return name
}

func (i *Info) CoinToAsset(coin string) (int, bool) {
	result, ok := i.coinToAsset[i.NameToCoin(coin)]
	return result, ok
}

// UserState retrieves user's perpetuals account summary
// If dex is empty string, returns state for the first perp dex (default)
func (i *Info) UserState(ctx context.Context, address string, dex ...string) (*UserState, error) {
	payload := map[string]any{
		"type": "clearinghouseState",
		"user": address,
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user state: %w", err)
	}

	var result UserState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user state: %w", err)
	}
	return &result, nil
}

func (i *Info) SpotUserState(ctx context.Context, address string) (*SpotUserState, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "spotClearinghouseState",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch spot user state: %w", err)
	}

	var result SpotUserState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal spot user state: %w", err)
	}
	return &result, nil
}

// OpenOrders retrieves user's open orders
// If dex is empty string, returns orders for the first perp dex (default)
// Note: Spot open orders are only included with the first perp dex
func (i *Info) OpenOrders(ctx context.Context, address string, dex ...string) ([]OpenOrder, error) {
	payload := map[string]any{
		"type": "openOrders",
		"user": address,
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch open orders: %w", err)
	}

	var result []OpenOrder
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal open orders: %w", err)
	}
	return result, nil
}

// FrontendOpenOrders retrieves user's open orders with frontend info
// If dex is empty string, returns orders for the first perp dex (default)
// Note: Spot open orders are only included with the first perp dex
func (i *Info) FrontendOpenOrders(
	ctx context.Context,
	address string,
	dex ...string,
) ([]FrontendOpenOrder, error) {
	payload := map[string]any{
		"type": "frontendOpenOrders",
		"user": address,
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch frontend open orders: %w", err)
	}

	var result []FrontendOpenOrder
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal frontend open orders: %w", err)
	}
	return result, nil
}

// AllMids retrieves mids for all coins
// If dex is empty string, returns mids for the first perp dex (default)
// Note: Spot mids are only included with the first perp dex
func (i *Info) AllMids(ctx context.Context, dex ...string) (map[string]string, error) {
	payload := map[string]any{
		"type": "allMids",
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch all mids: %w", err)
	}

	var result map[string]string
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal all mids: %w", err)
	}
	return result, nil
}

func (i *Info) UserFills(ctx context.Context, params UserFillsParams) ([]Fill, error) {
	payload := map[string]any{
		"type": "userFills",
		"user": params.Address,
	}
	if params.AggregateByTime != nil {
		payload["aggregateByTime"] = *params.AggregateByTime
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user fills: %w", err)
	}

	var result []Fill
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user fills: %w", err)
	}
	return result, nil
}

func (i *Info) HistoricalOrders(ctx context.Context, address string) ([]OrderQueryResponse, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "historicalOrders",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch historical orders: %w", err)
	}

	var result []OrderQueryResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal historical orders: %w", err)
	}
	return result, nil
}

func (i *Info) UserFillsByTime(
	ctx context.Context,
	address string,
	startTime int64,
	endTime *int64,
	aggregateByTime *bool,
	reversed *bool,
) ([]Fill, error) {
	var extraParams = make(map[string]any, 0)
	if aggregateByTime != nil {
		extraParams["aggregateByTime"] = aggregateByTime
	}
	if reversed != nil {
		extraParams["reversed"] = reversed
	}

	resp, err := i.postTimeRangeRequest(
		ctx,
		"userFillsByTime",
		address,
		startTime,
		endTime,
		extraParams,
	)
	if err != nil {
		return nil, err
	}

	var result []Fill
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user fills by time: %w", err)
	}
	return result, nil
}

// MetaAndAssetCtxs retrieves perpetuals metadata and asset contexts
// If params.Dex is nil or empty string, returns data for the first perp dex (default)
func (i *Info) MetaAndAssetCtxs(
	ctx context.Context,
	params MetaAndAssetCtxsParams,
) (*MetaAndAssetCtxs, error) {
	// Internal payload struct with fixed Type field
	payload := struct {
		Type string  `json:"type"`
		Dex  *string `json:"dex,omitempty"`
	}{
		Type: "metaAndAssetCtxs",
		Dex:  params.Dex,
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch meta and asset contexts: %w", err)
	}

	var result []any
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal meta and asset contexts: %w", err)
	}

	if len(result) < 2 {
		return nil, fmt.Errorf("expected at least 2 elements in response, got %d", len(result))
	}

	metaBytes, err := json.Marshal(result[0])
	if err != nil {
		return nil, fmt.Errorf("failed to marshal meta data: %w", err)
	}

	meta, err := parseMetaResponse(metaBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse meta: %w", err)
	}

	ctxsBytes, err := json.Marshal(result[1])
	if err != nil {
		return nil, fmt.Errorf("failed to marshal ctxs data: %w", err)
	}

	var ctxs []AssetCtx
	if err := json.Unmarshal(ctxsBytes, &ctxs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ctxs: %w", err)
	}

	metaAndAssetCtxs := &MetaAndAssetCtxs{
		Meta: *meta,
		Ctxs: ctxs,
	}

	return metaAndAssetCtxs, nil
}

func (i *Info) SpotMetaAndAssetCtxs(ctx context.Context) (*SpotMetaAndAssetCtxs, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "spotMetaAndAssetCtxs",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch spot meta and asset contexts: %w", err)
	}

	var result []any
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal spot meta and asset contexts: %w", err)
	}

	if len(result) < 2 {
		return nil, fmt.Errorf("expected at least 2 elements in response, got %d", len(result))
	}

	// Unmarshal the first element (SpotMeta)
	metaBytes, err := json.Marshal(result[0])
	if err != nil {
		return nil, fmt.Errorf("failed to marshal meta data: %w", err)
	}

	var meta SpotMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, fmt.Errorf("failed to unmarshal meta: %w", err)
	}

	// Unmarshal the second element ([]SpotAssetCtx)
	ctxsBytes, err := json.Marshal(result[1])
	if err != nil {
		return nil, fmt.Errorf("failed to marshal ctxs data: %w", err)
	}

	var ctxs []SpotAssetCtx
	if err := json.Unmarshal(ctxsBytes, &ctxs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ctxs: %w", err)
	}

	return &SpotMetaAndAssetCtxs{
		Meta: meta,
		Ctxs: ctxs,
	}, nil
}

func (i *Info) FundingHistory(
	ctx context.Context,
	name string,
	startTime int64,
	endTime *int64,
) ([]FundingHistory, error) {
	resp, err := i.postTimeRangeRequest(
		ctx,
		"fundingHistory",
		"",
		startTime,
		endTime,
		map[string]any{"coin": i.NameToCoin(name)},
	)
	if err != nil {
		return nil, err
	}

	var result []FundingHistory
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal funding history: %w", err)
	}
	return result, nil
}

func (i *Info) UserFundingHistory(
	ctx context.Context,
	user string,
	startTime int64,
	endTime *int64,
) ([]UserFundingHistory, error) {
	resp, err := i.postTimeRangeRequest(ctx, "userFunding", user, startTime, endTime, nil)
	if err != nil {
		return nil, err
	}

	var result []UserFundingHistory
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user funding history: %w", err)
	}
	return result, nil
}

func (i *Info) UserNonFundingLedgerUpdates(
	ctx context.Context,
	user string,
	startTime int64,
	endTime *int64,
) ([]UserNonFundingLedgerUpdates, error) {
	resp, err := i.postTimeRangeRequest(
		ctx,
		"userNonFundingLedgerUpdates",
		user,
		startTime,
		endTime,
		nil,
	)
	if err != nil {
		return nil, err
	}

	var result []UserNonFundingLedgerUpdates
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user non-funding ledger updates: %w", err)
	}
	return result, nil
}

func (i *Info) L2Snapshot(ctx context.Context, name string) (*L2Book, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "l2Book",
		"coin": i.NameToCoin(name),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch L2 snapshot: %w", err)
	}

	var result L2Book
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal L2 snapshot: %w", err)
	}
	return &result, nil
}

func (i *Info) CandlesSnapshot(
	ctx context.Context,
	name, interval string,
	startTime, endTime int64,
) ([]Candle, error) {
	req := map[string]any{
		"coin":      i.NameToCoin(name),
		"interval":  interval,
		"startTime": startTime,
		"endTime":   endTime,
	}

	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "candleSnapshot",
		"req":  req,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch candles snapshot: %w", err)
	}

	var result []Candle
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal candles snapshot: %w", err)
	}
	return result, nil
}

func (i *Info) UserFees(ctx context.Context, address string) (*UserFees, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userFees",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user fees: %w", err)
	}

	var result UserFees
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user fees: %w", err)
	}
	return &result, nil
}

func (i *Info) UserActiveAssetData(
	ctx context.Context,
	address string,
	coin string,
) (*UserActiveAssetData, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "activeAssetData",
		"user": address,
		"coin": coin,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user active asset data: %w", err)
	}

	var result UserActiveAssetData
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user active asset data: %w", err)
	}
	return &result, nil
}

func (i *Info) UserStakingSummary(ctx context.Context, address string) (*StakingSummary, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "delegatorSummary",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch staking summary: %w", err)
	}

	var result StakingSummary
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal staking summary: %w", err)
	}
	return &result, nil
}

func (i *Info) UserStakingDelegations(
	ctx context.Context,
	address string,
) ([]StakingDelegation, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "delegations",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch staking delegations: %w", err)
	}

	var result []StakingDelegation
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal staking delegations: %w", err)
	}
	return result, nil
}

func (i *Info) UserStakingRewards(ctx context.Context, address string) ([]StakingReward, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "delegatorRewards",
		"user": address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch staking rewards: %w", err)
	}

	var result []StakingReward
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal staking rewards: %w", err)
	}
	return result, nil
}

func (i *Info) DelegatorHistory(ctx context.Context, user string) ([]DelegatorHistoryEntry, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "delegatorHistory",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch delegator history: %w", err)
	}

	var result []DelegatorHistoryEntry
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal delegator history: %w", err)
	}
	return result, nil
}

func (i *Info) QueryOrderByOid(
	ctx context.Context,
	user string,
	oid int64,
) (*OrderQueryResult, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "orderStatus",
		"user": user,
		"oid":  oid,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch order status: %w", err)
	}

	var result OrderQueryResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal order status: %w", err)
	}
	return &result, nil
}

func (i *Info) QueryOrderByCloid(
	ctx context.Context,
	user, cloid string,
) (*OrderQueryResult, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "orderStatus",
		"user": user,
		"oid":  cloid,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch order status by cloid: %w", err)
	}

	var result OrderQueryResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal order status: %w", err)
	}
	return &result, nil
}

func (i *Info) QueryReferralState(ctx context.Context, user string) (*ReferralState, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "referral",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch referral state: %w", err)
	}

	var result ReferralState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal referral state: %w", err)
	}
	return &result, nil
}

func (i *Info) QuerySubAccounts(ctx context.Context, user string) ([]SubAccount, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "subAccounts",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch sub accounts: %w", err)
	}

	var result []SubAccount
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal sub accounts: %w", err)
	}
	return result, nil
}

func (i *Info) QueryUserToMultiSigSigners(
	ctx context.Context,
	multiSigUser string,
) (*MultiSigSigner, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userToMultiSigSigners",
		"user": multiSigUser,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch multi-sig signers: %w", err)
	}

	var result *MultiSigSigner
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal multi-sig signers: %w", err)
	}
	return result, nil
}

// PerpDexs returns the list of available perpetual dexes
// Returns an array where each element can be nil (for the default dex) or a PerpDex object
// The first element is always null (representing the default dex)
func (i *Info) PerpDexs(ctx context.Context) (MixedArray, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpDexs",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp dexs: %w", err)
	}

	var result MixedArray
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp dexs: %w", err)
	}
	return result, nil
}

func (i *Info) TokenDetails(ctx context.Context, tokenId string) (*TokenDetail, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":    "tokenDetails",
		"tokenId": tokenId,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch token detail: %w", err)
	}

	var tokenDetail TokenDetail
	if err := json.Unmarshal(resp, &tokenDetail); err != nil {
		return nil, fmt.Errorf("failed to unmarshal token detail response: %w", err)
	}

	return &tokenDetail, nil
}

// PerpDexLimits retrieves builder-deployed perp market limits
// dex must be a non-empty string (the empty string is not allowed for this endpoint)
func (i *Info) PerpDexLimits(ctx context.Context, dex string) (*PerpDexLimits, error) {
	if dex == "" {
		return nil, fmt.Errorf("dex parameter is required for perpDexLimits")
	}

	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpDexLimits",
		"dex":  dex,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp dex limits: %w", err)
	}

	var result PerpDexLimits
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp dex limits: %w", err)
	}
	return &result, nil
}

// PerpDexStatus retrieves perp market status
// If dex is empty string, returns status for the first perp dex (default)
func (i *Info) PerpDexStatus(ctx context.Context, dex string) (*PerpDexStatus, error) {
	payload := map[string]any{
		"type": "perpDexStatus",
	}
	if dex != "" {
		payload["dex"] = dex
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp dex status: %w", err)
	}

	var result PerpDexStatus
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp dex status: %w", err)
	}
	return &result, nil
}

// PerpDeployAuctionStatus retrieves information about the Perp Deploy Auction
func (i *Info) PerpDeployAuctionStatus(ctx context.Context) (*PerpDeployAuctionStatus, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpDeployAuctionStatus",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp deploy auction status: %w", err)
	}

	var result PerpDeployAuctionStatus
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp deploy auction status: %w", err)
	}
	return &result, nil
}

func (i *Info) UserTwapSliceFills(ctx context.Context, user string) ([]TwapSliceFill, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userTwapSliceFills",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch twap slice fills: %w", err)
	}

	var result []TwapSliceFill
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal twap slice fills: %w", err)
	}
	return result, nil
}

func (i *Info) SpotDeployState(ctx context.Context, user string) (*SpotDeployState, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "spotDeployState",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch spot deploy state: %w", err)
	}

	var result SpotDeployState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal spot deploy state: %w", err)
	}
	return &result, nil
}

func (i *Info) BorrowLendReserveState(
	ctx context.Context,
	token int,
) (*BorrowLendReserveState, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":  "borrowLendReserveState",
		"token": token,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch borrow/lend reserve state: %w", err)
	}

	var result BorrowLendReserveState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal borrow/lend reserve state: %w", err)
	}
	return &result, nil
}

func (i *Info) OutcomeDeployerLimits(
	ctx context.Context,
	venue string,
) (*OutcomeDeployerLimits, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":  "outcomeDeployerLimits",
		"venue": venue,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch outcome deployer limits: %w", err)
	}

	var result OutcomeDeployerLimits
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal outcome deployer limits: %w", err)
	}
	return &result, nil
}

func (i *Info) OutcomeTemplates(ctx context.Context) ([]OutcomeTemplate, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "outcomeTemplates",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch outcome templates: %w", err)
	}

	var result []OutcomeTemplate
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal outcome templates: %w", err)
	}
	return result, nil
}

func (i *Info) PerpAnnotation(ctx context.Context, coin string) (*PerpAnnotation, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpAnnotation",
		"coin": coin,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp annotation: %w", err)
	}

	var result *PerpAnnotation
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp annotation: %w", err)
	}
	return result, nil
}

func (i *Info) PerpCategories(ctx context.Context) ([]Tuple2[string, string], error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpCategories",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp categories: %w", err)
	}

	var result []Tuple2[string, string]
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp categories: %w", err)
	}
	return result, nil
}

func (i *Info) PerpConciseAnnotations(
	ctx context.Context,
) ([]Tuple2[string, PerpConciseAnnotation], error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "perpConciseAnnotations",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perp concise annotations: %w", err)
	}

	var result []Tuple2[string, PerpConciseAnnotation]
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perp concise annotations: %w", err)
	}
	return result, nil
}

func (i *Info) PerpsAtOpenInterestCap(ctx context.Context, dex ...string) ([]string, error) {
	payload := map[string]any{
		"type": "perpsAtOpenInterestCap",
	}
	if len(dex) > 0 && dex[0] != "" {
		payload["dex"] = dex[0]
	}

	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch perps at open interest cap: %w", err)
	}

	var result []string
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal perps at open interest cap: %w", err)
	}
	return result, nil
}

func (i *Info) SettledOutcome(ctx context.Context, outcome int) (*SettledOutcome, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":    "settledOutcome",
		"outcome": outcome,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch settled outcome: %w", err)
	}

	var result SettledOutcome
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal settled outcome: %w", err)
	}
	return &result, nil
}

func (i *Info) SpotPairDeployAuctionStatus(ctx context.Context) (*PerpDeployAuctionStatus, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "spotPairDeployAuctionStatus",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch spot pair deploy auction status: %w", err)
	}

	var result PerpDeployAuctionStatus
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal spot pair deploy auction status: %w", err)
	}
	return &result, nil
}

// Portfolio returns the user's portfolio
func (i *Info) Portfolio(ctx context.Context, user string) ([]Portfolio, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "portfolio",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch portfolio: %w", err)
	}

	var result []Portfolio
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal portfolio: %w", err)
	}
	return result, nil
}

// QueryUserAbstractionState returns the user's abstraction state
func (i *Info) QueryUserAbstractionState(ctx context.Context, user string) (string, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userAbstraction",
		"user": user,
	})
	if err != nil {
		return "", fmt.Errorf("failed to fetch state: %w", err)
	}

	var state string
	if err := json.Unmarshal(resp, &state); err != nil {
		return "", fmt.Errorf("failed to unmarshal state: %w", err)
	}
	return state, nil
}

// QueryUserVaultEquities returns Retrieve a user's vault deposits
func (i *Info) QueryUserVaultEquities(ctx context.Context, user string) ([]VaultEquity, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userVaultEquities",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch VaultEquity: %w", err)
	}

	var result []VaultEquity
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal VaultEquity: %w", err)
	}
	return result, nil
}

// QueryVaultDetails returns the details of a vault.
func (i *Info) QueryVaultDetails(
	ctx context.Context,
	vaultAddress string,
	user string,
) (*VaultDetails, error) {
	payload := map[string]any{
		"type":         "vaultDetails",
		"vaultAddress": vaultAddress,
	}
	if user != "" {
		payload["user"] = user
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch vault details: %w", err)
	}

	var result VaultDetails
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal vault details: %w", err)
	}
	return &result, nil
}

// OutcomeMeta returns the outcome metadata
func (i *Info) OutcomeMeta(ctx context.Context) (*OutcomeMeta, error) {
	payload := map[string]any{
		"type": "outcomeMeta",
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch outcome meta: %w", err)
	}

	var result OutcomeMeta
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal outcome meta: %w", err)
	}
	return &result, nil
}

// AllBorrowLendReserveStates returns the details of all borrow/lend reserve states.
func (i *Info) AllBorrowLendReserveStates(ctx context.Context) ([]BorrowLendReserveStates, error) {
	payload := map[string]any{
		"type": "allBorrowLendReserveStates",
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch all borrow/lend reserve states: %w", err)
	}

	var result []BorrowLendReserveStates
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal all borrow/lend reserve states: %w", err)
	}
	return result, nil
}

// BorrowLendUserState returns the details of a borrow/lend user state.
func (i *Info) BorrowLendUserState(ctx context.Context, user string) (*BorrowLendUserState, error) {
	payload := map[string]any{
		"type": "borrowLendUserState",
		"user": user,
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch borrow/lend user state: %w", err)
	}

	var result BorrowLendUserState
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal borrow/lend user state: %w", err)
	}
	return &result, nil
}

// ApprovedBuilders returns the approved builders address.
func (i *Info) ApprovedBuilders(ctx context.Context, user string) ([]string, error) {
	payload := map[string]any{
		"type": "approvedBuilders",
		"user": user,
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch approved builders: %w", err)
	}
	var result []string
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal approved builders: %w", err)
	}
	return result, nil
}

// UserRateLimit retrieves the API request usage and cap of a user.
func (i *Info) UserRateLimit(ctx context.Context, user string) (*UserRateLimit, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userRateLimit",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user rate limit: %w", err)
	}

	var result UserRateLimit
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user rate limit: %w", err)
	}
	return &result, nil
}

// UserRole retrieves the role of an address: a regular user, an agent, a vault,
// a sub-account, or "missing" when the address is unknown.
func (i *Info) UserRole(ctx context.Context, user string) (*UserRole, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "userRole",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user role: %w", err)
	}

	var result UserRole
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user role: %w", err)
	}
	return &result, nil
}

// MaxBuilderFee retrieves the maximum fee a user has approved for a builder, in
// tenths of a basis point (1 means 0.001%).
func (i *Info) MaxBuilderFee(ctx context.Context, user, builder string) (int, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":    "maxBuilderFee",
		"user":    user,
		"builder": builder,
	})
	if err != nil {
		return 0, fmt.Errorf("failed to fetch max builder fee: %w", err)
	}

	var result int
	if err := json.Unmarshal(resp, &result); err != nil {
		return 0, fmt.Errorf("failed to unmarshal max builder fee: %w", err)
	}
	return result, nil
}

// PredictedFundings retrieves the predicted funding rates of each coin on
// Hyperliquid and other venues. Only the first perp dex is supported by the API.
func (i *Info) PredictedFundings(ctx context.Context) ([]CoinPredictedFundings, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "predictedFundings",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch predicted fundings: %w", err)
	}

	var raw []Tuple2[string, []Tuple2[string, *PredictedFunding]]
	if err := json.Unmarshal(resp, &raw); err != nil {
		return nil, fmt.Errorf("failed to unmarshal predicted fundings: %w", err)
	}

	result := make([]CoinPredictedFundings, 0, len(raw))
	for _, coin := range raw {
		venues := make([]VenuePredictedFunding, 0, len(coin.Second))
		for _, venue := range coin.Second {
			venues = append(venues, VenuePredictedFunding{
				Venue:   venue.First,
				Funding: venue.Second,
			})
		}
		result = append(result, CoinPredictedFundings{Coin: coin.First, Venues: venues})
	}
	return result, nil
}

// ExtraAgents retrieves extra agents associated with a user
func (i *Info) ExtraAgents(ctx context.Context, user string) ([]ExtraAgents, error) {
	payload := map[string]any{
		"type": "extraAgents",
		"user": user,
	}
	resp, err := i.client.post(ctx, "/info", payload)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch extra agents: %w", err)
	}
	var result []ExtraAgents
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal extra agents: %w", err)
	}
	return result, nil
}

// RecentTrades retrieves the latest trades of a coin.
func (i *Info) RecentTrades(ctx context.Context, coin string) ([]Trade, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "recentTrades",
		"coin": i.NameToCoin(coin),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch recent trades: %w", err)
	}

	var result []Trade
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal recent trades: %w", err)
	}
	return result, nil
}

// TwapHistory retrieves the TWAP orders of a user and their status changes.
func (i *Info) TwapHistory(ctx context.Context, user string) ([]WsTwapHistory, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "twapHistory",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch twap history: %w", err)
	}

	var result []WsTwapHistory
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal twap history: %w", err)
	}
	return result, nil
}

// QuerySubAccounts2 retrieves the sub-accounts of a user with one clearinghouse state per perp dex.
func (i *Info) QuerySubAccounts2(ctx context.Context, user string) ([]SubAccount2, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "subAccounts2",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch sub accounts: %w", err)
	}

	var result []SubAccount2
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal sub accounts: %w", err)
	}
	return result, nil
}

// ValidatorSummaries retrieves every validator with its stake and uptime.
func (i *Info) ValidatorSummaries(ctx context.Context) ([]ValidatorSummary, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "validatorSummaries",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch validator summaries: %w", err)
	}

	var result []ValidatorSummary
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal validator summaries: %w", err)
	}
	return result, nil
}

// LeadingVaults retrieves the vaults a user leads.
func (i *Info) LeadingVaults(ctx context.Context, user string) ([]LeadingVault, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "leadingVaults",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch leading vaults: %w", err)
	}

	var result []LeadingVault
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal leading vaults: %w", err)
	}
	return result, nil
}

// LegalCheck retrieves whether a user accepted the terms and may trade.
func (i *Info) LegalCheck(ctx context.Context, user string) (*LegalCheck, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "legalCheck",
		"user": user,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch legal check: %w", err)
	}

	var result LegalCheck
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal legal check: %w", err)
	}
	return &result, nil
}

// PreTransferCheck retrieves the fee and the state of user before source transfers to it.
func (i *Info) PreTransferCheck(
	ctx context.Context,
	user, source string,
) (*PreTransferCheck, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type":   "preTransferCheck",
		"user":   user,
		"source": source,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch pre transfer check: %w", err)
	}

	var result PreTransferCheck
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal pre transfer check: %w", err)
	}
	return &result, nil
}

// ExchangeStatus retrieves the server time and any special status of the exchange.
func (i *Info) ExchangeStatus(ctx context.Context) (*ExchangeStatus, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "exchangeStatus",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch exchange status: %w", err)
	}

	var result ExchangeStatus
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal exchange status: %w", err)
	}
	return &result, nil
}

// MaxMarketOrderNtls retrieves the largest market order notional per maximum leverage.
func (i *Info) MaxMarketOrderNtls(ctx context.Context) ([]Tuple2[int, string], error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "maxMarketOrderNtls",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch max market order notionals: %w", err)
	}

	var result []Tuple2[int, string]
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal max market order notionals: %w", err)
	}
	return result, nil
}

// UsdcRouting retrieves the routes USDC deposits and withdrawals take.
func (i *Info) UsdcRouting(ctx context.Context) (*UsdcRouting, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "usdcRouting",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch usdc routing: %w", err)
	}

	var result UsdcRouting
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal usdc routing: %w", err)
	}
	return &result, nil
}

// IsVip reports whether a user is a VIP.
func (i *Info) IsVip(ctx context.Context, user string) (bool, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "isVip",
		"user": user,
	})
	if err != nil {
		return false, fmt.Errorf("failed to fetch vip status: %w", err)
	}

	var result bool
	if err := json.Unmarshal(resp, &result); err != nil {
		return false, fmt.Errorf("failed to unmarshal vip status: %w", err)
	}
	return result, nil
}

// GossipRootIps retrieves the root IPs of the gossip network.
func (i *Info) GossipRootIps(ctx context.Context) ([]string, error) {
	resp, err := i.client.post(ctx, "/info", map[string]any{
		"type": "gossipRootIps",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch gossip root ips: %w", err)
	}

	var result []string
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal gossip root ips: %w", err)
	}
	return result, nil
}

// UserTwapSliceFillsByTime retrieves the TWAP slice fills of a user in a time range.
func (i *Info) UserTwapSliceFillsByTime(
	ctx context.Context,
	user string,
	startTime int64,
	endTime *int64,
) ([]TwapSliceFill, error) {
	resp, err := i.postTimeRangeRequest(
		ctx,
		"userTwapSliceFillsByTime",
		user,
		startTime,
		endTime,
		nil,
	)
	if err != nil {
		return nil, err
	}

	var result []TwapSliceFill
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user twap slice fills by time: %w", err)
	}
	return result, nil
}
