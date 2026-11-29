package hyperliquid

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ethereum/go-ethereum/crypto"
)

type CreateOrderRequest struct {
	Coin          string
	IsBuy         bool
	Price         float64
	Size          float64
	ReduceOnly    bool
	OrderType     OrderType
	ClientOrderID *string
}

func (s *CreateOrderRequest) String() string {
	data, _ := json.Marshal(s)
	return string(data)
}

type OrderStatusResting struct {
	Oid      int64   `json:"oid"`
	ClientID *string `json:"cloid"`
	Status   string  `json:"status"`
}

type OrderStatusFilled struct {
	TotalSz  string  `json:"totalSz"`
	AvgPx    string  `json:"avgPx"`
	Oid      int     `json:"oid"`
	ClientID *string `json:"cloid,omitempty"`
}

type OrderStatus struct {
	Resting *OrderStatusResting `json:"resting,omitempty"`
	Filled  *OrderStatusFilled  `json:"filled,omitempty"`
	Error   *string             `json:"error,omitempty"`
	// Waiting is "waitingForFill" or "waitingForTrigger": the order was accepted
	// and has no oid yet. The API sends it as a bare string instead of an object.
	Waiting string `json:"-"`
}

func (s *OrderStatus) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &s.Waiting); err == nil {
		return nil
	}
	type plain OrderStatus
	return json.Unmarshal(data, (*plain)(s))
}

func (s OrderStatus) MarshalJSON() ([]byte, error) {
	if s.Waiting != "" {
		return json.Marshal(s.Waiting)
	}
	type plain OrderStatus
	return json.Marshal(plain(s))
}

func (s *OrderStatus) String() string {
	data, _ := json.Marshal(s)
	return string(data)
}

type OrderResponse struct {
	Statuses []OrderStatus
}

func newOrderTypeWire(o CreateOrderRequest) (OrderWireType, error) {
	if o.OrderType.Limit != nil {
		return OrderWireType{
			Limit: &OrderWireTypeLimit{
				Tif: o.OrderType.Limit.Tif,
			},
		}, nil
	}

	if o.OrderType.Trigger != nil {
		// Same rule as the limit price and size above: a trigger price that
		// cannot be wired is an error, not a "0". A stop-loss sent with
		// triggerPx 0 never fires.
		triggerPxWire, err := floatToWire(o.OrderType.Trigger.TriggerPx)
		if err != nil {
			return OrderWireType{}, fmt.Errorf("failed to wire trigger price: %w", err)
		}

		return OrderWireType{
			Trigger: &OrderWireTypeTrigger{
				TriggerPx: triggerPxWire,
				IsMarket:  o.OrderType.Trigger.IsMarket,
				Tpsl:      o.OrderType.Trigger.Tpsl,
			},
		}, nil
	}

	return OrderWireType{}, nil
}

func newCreateOrderAction(
	e *Exchange,
	orders []CreateOrderRequest,
	info *BuilderInfo,
	grouping OrderGrouping,
) (OrderAction, error) {
	orderRequests := make([]OrderWire, len(orders))
	for i, order := range orders {
		priceWire, err := floatToWire(order.Price)
		if err != nil {
			return OrderAction{}, fmt.Errorf("failed to wire price for order %d: %w", i, err)
		}

		sizeWire, err := floatToWire(order.Size)
		if err != nil {
			return OrderAction{}, fmt.Errorf("failed to wire size for order %d: %w", i, err)
		}

		asset, ok := e.info.CoinToAsset(order.Coin)
		if !ok {
			return OrderAction{}, fmt.Errorf("coin %s not found in info", order.Coin)
		}

		orderTypeWire, err := newOrderTypeWire(order)
		if err != nil {
			return OrderAction{}, fmt.Errorf("order %d: %w", i, err)
		}

		orderWire := OrderWire{
			Asset:      asset,
			IsBuy:      order.IsBuy,
			LimitPx:    priceWire,
			Size:       sizeWire,
			ReduceOnly: order.ReduceOnly,
			OrderType:  orderTypeWire,
		}

		// Normalize cloid to match Python SDK format (hex WITH 0x prefix)
		normalizedCloid, err := normalizeCloid(order.ClientOrderID)
		if err != nil {
			return OrderAction{}, fmt.Errorf("invalid cloid for order %d: %w", i, err)
		}
		orderWire.Cloid = normalizedCloid

		orderRequests[i] = orderWire
	}

	res := OrderAction{
		Type:     "order",
		Orders:   orderRequests,
		Grouping: grouping,
		Builder:  info,
	}

	return res, nil
}

func (e *Exchange) Order(
	ctx context.Context,
	req CreateOrderRequest,
	builder *BuilderInfo,
) (result OrderStatus, err error) {
	resp, err := e.BulkOrders(ctx, []CreateOrderRequest{req}, builder, NewOrderGroupingNA())
	if err != nil {
		return
	}

	if !resp.Ok {
		err = fmt.Errorf("failed to create order: %s", resp.Err)
		return
	}

	data := resp.Data
	if len(data.Statuses) == 0 {
		err = fmt.Errorf("no status for order: %s", resp.Err)
		return
	}

	return data.Statuses[0], nil
}

func (e *Exchange) BulkOrders(
	ctx context.Context,
	orders []CreateOrderRequest,
	builder *BuilderInfo,
	grouping OrderGrouping,
) (result *APIResponse[OrderResponse], err error) {
	action, err := newCreateOrderAction(e, orders, builder, grouping)
	if err != nil {
		return nil, err
	}
	err = e.executeAction(ctx, action, &result)
	if err != nil {
		return nil, err
	}

	if result != nil {
		// check if any of the statuses has an error set
		for _, s := range result.Data.Statuses {
			if s.Error != nil {
				return result, fmt.Errorf("%s", *s.Error)
			}
		}
	}

	return
}

// ModifyOrderRequest identifies an order by either exchange-provided Oid or client-provided Cloid.
// Exactly one of Oid or Cloid must be non-nil.
type ModifyOrderRequest struct {
	Oid   *int64
	Cloid *Cloid
	Order CreateOrderRequest
}

func newModifyOrderAction(
	e *Exchange,
	modifyRequest ModifyOrderRequest,
) (ModifyAction, error) {
	var wireOid any
	switch {
	case modifyRequest.Oid != nil && modifyRequest.Cloid != nil:
		return ModifyAction{}, fmt.Errorf("modify request must specify only one of Oid or Cloid")
	case modifyRequest.Oid != nil:
		wireOid = *modifyRequest.Oid
	case modifyRequest.Cloid != nil:
		cloidRaw := modifyRequest.Cloid.ToRaw()
		normalized, err := normalizeCloid(&cloidRaw)
		if err != nil {
			return ModifyAction{}, fmt.Errorf("invalid cloid for modify request: %w", err)
		}
		wireOid = *normalized
	default:
		return ModifyAction{}, fmt.Errorf("modify request must specify either Oid or Cloid")
	}

	priceWire, err := floatToWire(modifyRequest.Order.Price)
	if err != nil {
		return ModifyAction{}, fmt.Errorf("failed to wire price: %w", err)
	}

	sizeWire, err := floatToWire(modifyRequest.Order.Size)
	if err != nil {
		return ModifyAction{}, fmt.Errorf("failed to wire size: %w", err)
	}

	asset, ok := e.info.CoinToAsset(modifyRequest.Order.Coin)
	if !ok {
		return ModifyAction{}, fmt.Errorf("coin %s not found in info", modifyRequest.Order.Coin)
	}

	orderTypeWire, err := newOrderTypeWire(modifyRequest.Order)
	if err != nil {
		return ModifyAction{}, err
	}

	order := OrderWire{
		Asset:      asset,
		IsBuy:      modifyRequest.Order.IsBuy,
		LimitPx:    priceWire,
		Size:       sizeWire,
		ReduceOnly: modifyRequest.Order.ReduceOnly,
		OrderType:  orderTypeWire,
	}

	// Normalize cloid to match Python SDK format (hex WITH 0x prefix)
	normalizedCloid, err := normalizeCloid(modifyRequest.Order.ClientOrderID)
	if err != nil {
		return ModifyAction{}, fmt.Errorf("invalid cloid: %w", err)
	}
	order.Cloid = normalizedCloid

	return ModifyAction{
		Type:  "modify",
		Oid:   wireOid,
		Order: order,
	}, nil
}

func newModifyOrdersAction(
	e *Exchange,
	modifyRequests []ModifyOrderRequest,
) (BatchModifyAction, error) {
	modifies := make([]ModifyAction, len(modifyRequests))
	for i, req := range modifyRequests {
		modify, err := newModifyOrderAction(e, req)
		if err != nil {
			return BatchModifyAction{}, fmt.Errorf("failed to create modify request %d: %w", i, err)
		}
		modify.Type = ""
		modifies[i] = modify
	}

	return BatchModifyAction{
		Type:     "batchModify",
		Modifies: modifies,
	}, nil
}

// ModifyOrder modifies an existing order
func (e *Exchange) ModifyOrder(
	ctx context.Context,
	req ModifyOrderRequest,
) (result OrderStatus, err error) {
	resp := APIResponse[OrderResponse]{}
	action, err := newModifyOrderAction(e, req)
	if err != nil {
		return result, fmt.Errorf("failed to create modify action: %w", err)
	}

	err = e.executeAction(ctx, action, &resp)
	if err != nil {
		err = fmt.Errorf("failed to modify order: %w", err)
		return
	}

	if !resp.Ok {
		err = fmt.Errorf("failed to modify order: %s", resp.Err)
		return
	}

	data := resp.Data
	if len(data.Statuses) == 0 {
		err = fmt.Errorf("no status for modified order: %s", resp.Err)
		return
	}

	return data.Statuses[0], nil
}

// BulkModifyOrders modifies multiple orders
func (e *Exchange) BulkModifyOrders(
	ctx context.Context,
	modifyRequests []ModifyOrderRequest,
) ([]OrderStatus, error) {
	resp := APIResponse[OrderResponse]{}
	action, err := newModifyOrdersAction(e, modifyRequests)
	if err != nil {
		return nil, fmt.Errorf("failed to create bulk modify action: %w", err)
	}

	err = e.executeAction(ctx, action, &resp)
	if err != nil {
		return nil, fmt.Errorf("failed to modify orders: %w", err)
	}

	if !resp.Ok {
		return nil, fmt.Errorf("failed to modify orders: %s", resp.Err)
	}

	data := resp.Data
	if len(data.Statuses) == 0 {
		return nil, fmt.Errorf("no status for modified order: %s", resp.Err)
	}

	return data.Statuses, nil
}

// MarketOpen opens a market position
func (e *Exchange) MarketOpen(
	ctx context.Context,
	name string,
	isBuy bool,
	sz float64,
	px *float64,
	slippage float64,
	cloid *string,
	builder *BuilderInfo,
) (res OrderStatus, err error) {
	slippagePrice, err := e.SlippagePrice(ctx, name, isBuy, slippage, px)
	if err != nil {
		return
	}

	orderType := OrderType{
		Limit: &LimitOrderType{Tif: TifIoc},
	}

	return e.Order(ctx, CreateOrderRequest{
		Coin:          name,
		IsBuy:         isBuy,
		Size:          sz,
		Price:         slippagePrice,
		OrderType:     orderType,
		ReduceOnly:    false,
		ClientOrderID: cloid,
	}, builder)
}

// MarketClose closes a position
func (e *Exchange) MarketClose(
	ctx context.Context,
	coin string,
	sz *float64,
	px *float64,
	slippage float64,
	cloid *string,
	builder *BuilderInfo,
) (OrderStatus, error) {
	// Same precedence as the Python SDK: orders on a vault are signed for the vault, so its
	// position is the one to close, then the account address, then the signer's own wallet.
	address := e.vault
	if address == "" {
		address = e.accountAddr
	}
	if address == "" && e.privateKey != nil {
		address = crypto.PubkeyToAddress(e.privateKey.PublicKey).Hex()
	}

	userState, err := e.info.UserState(ctx, address, e.dex)
	if err != nil {
		return OrderStatus{}, err
	}

	for _, assetPos := range userState.AssetPositions {
		pos := assetPos.Position
		if coin != pos.Coin {
			continue
		}

		szi, err := parseFloatStrict(pos.Szi)
		if err != nil {
			return OrderStatus{}, fmt.Errorf(
				"invalid position size %q for coin %s: %w",
				pos.Szi,
				coin,
				err,
			)
		}
		var size float64
		if sz != nil {
			size = *sz
		} else {
			size = abs(szi)
		}

		isBuy := szi < 0

		slippagePrice, err := e.SlippagePrice(ctx, coin, isBuy, slippage, px)
		if err != nil {
			return OrderStatus{}, err
		}

		orderType := OrderType{
			Limit: &LimitOrderType{Tif: TifIoc},
		}

		return e.Order(ctx, CreateOrderRequest{
			Coin:          coin,
			IsBuy:         isBuy,
			Size:          size,
			Price:         slippagePrice,
			OrderType:     orderType,
			ReduceOnly:    true,
			ClientOrderID: cloid,
		}, builder)
	}

	return OrderStatus{}, fmt.Errorf("position not found for coin: %s", coin)
}
