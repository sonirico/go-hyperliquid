package hyperliquid

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

type Exchange struct {
	debug        bool
	client       *client
	privateKey   *ecdsa.PrivateKey
	vault        string
	accountAddr  string
	dex          string
	info         *Info
	expiresAfter *int64
	lastNonce    atomic.Int64

	l1Signer         L1ActionSigner
	userSignedSigner UserSignedActionSigner
	agentSigner      AgentSigner

	clientOpts []ClientOpt
	infoOpts   []InfoOpt
}

func NewExchange(
	ctx context.Context,
	privateKey *ecdsa.PrivateKey,
	baseURL string,
	meta *Meta,
	vaultAddr, accountAddr string,
	spotMeta *SpotMeta,
	perpDexs *MixedArray,
	opts ...ExchangeOpt,
) (*Exchange, error) {
	ex := &Exchange{
		privateKey:  privateKey,
		vault:       vaultAddr,
		accountAddr: accountAddr,
	}

	for _, opt := range opts {
		opt.Apply(ex)
	}

	if ex.debug {
		ex.clientOpts = append(ex.clientOpts, clientOptDebugMode())
		ex.infoOpts = append(ex.infoOpts, InfoOptDebugMode())
	}

	ex.client = newClient(baseURL, ex.clientOpts...)
	info, err := NewInfo(ctx, baseURL, true, meta, spotMeta, perpDexs, ex.infoOpts...)
	if err != nil {
		return nil, err
	}
	ex.info = info

	return ex, nil
}

// walletAddress returns the address of the private key, or the account address when the signers
// are injected and there is no key. It is empty when neither is set.
func (e *Exchange) walletAddress() string {
	if e.privateKey == nil {
		return e.accountAddr
	}
	return crypto.PubkeyToAddress(e.privateKey.PublicKey).Hex()
}

// nextNonce returns either the current timestamp in milliseconds or incremented by one to prevent duplicates
// Nonces must be within (T - 2 days, T + 1 day), where T is the unix millisecond timestamp on the block of the transaction.
// See https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/nonces-and-api-wallets#hyperliquid-nonces
func (e *Exchange) nextNonce() int64 {
	// it's possible that at exactly the same time a nextNonce is requested
	for {
		last := e.lastNonce.Load()
		candidate := time.Now().UnixMilli()

		if candidate <= last {
			candidate = last + 1
		}

		// Try to publish our candidate; if someone beat us, retry.
		if e.lastNonce.CompareAndSwap(last, candidate) {
			return candidate
		}
	}
}

func (e *Exchange) Info() *Info {
	return e.info
}

// PerpDex returns the configured builder perp dex name (e.g. "flx"), or empty string for default dex.
func (e *Exchange) PerpDex() string {
	return e.dex
}

// SetExpiresAfter sets the expiration time for actions
// If expiresAfter is nil, actions will not have an expiration time
// If expiresAfter is set, actions will include this expiration nonce
func (e *Exchange) SetExpiresAfter(expiresAfter *int64) {
	e.expiresAfter = expiresAfter
}

// SetLastNonce allows for resuming from a persisted nonce, e.g. the nonce was stored before a restart
// Only useful if a lot of increments happen for unique nonces. Most users do not need this.
func (e *Exchange) SetLastNonce(n int64) {
	e.lastNonce.Store(n)
}

func (e *Exchange) signL1Action(
	ctx context.Context,
	action any,
	vault string,
	ts int64,
	exp *int64,
	mainnet bool,
) (SignatureResult, error) {
	if e.l1Signer != nil {
		return e.l1Signer.SignL1Action(ctx, action, vault, ts, exp, mainnet)
	}
	return SignL1Action(e.privateKey, action, vault, ts, exp, mainnet)
}

func (e *Exchange) signUserSignedAction(
	ctx context.Context,
	action map[string]any,
	payloadTypes []apitypes.Type,
	primaryType string,
	mainnet bool,
) (SignatureResult, error) {
	if e.userSignedSigner != nil {
		return e.userSignedSigner.SignUserSignedAction(
			ctx,
			action,
			payloadTypes,
			primaryType,
			mainnet,
		)
	}
	return SignUserSignedAction(e.privateKey, action, payloadTypes, primaryType, mainnet)
}

func (e *Exchange) signAgent(
	ctx context.Context,
	agentAddress, agentName string,
	nonce int64,
	mainnet bool,
) (SignatureResult, error) {
	if e.agentSigner != nil {
		return e.agentSigner.SignAgent(ctx, agentAddress, agentName, nonce, mainnet)
	}
	return SignAgent(e.privateKey, agentAddress, agentName, nonce, mainnet)
}

// executeAction executes an action and unmarshals the response into the given result
func (e *Exchange) executeAction(ctx context.Context, action, result any) error {
	nonce := e.nextNonce()

	sig, err := e.signL1Action(
		ctx,
		action,
		e.vault,
		nonce,
		e.expiresAfter,
		e.client.baseURL == MainnetAPIURL,
	)
	if err != nil {
		return err
	}

	resp, err := e.postAction(ctx, action, sig, nonce, e.vault)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(resp, result); err != nil {
		return err
	}

	return nil
}

// actionError returns the server message when the body is a status err response
func actionError(resp []byte) error {
	var raw struct {
		Status   string          `json:"status"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(resp, &raw); err != nil || raw.Status != "err" {
		return nil
	}
	var msg string
	if err := json.Unmarshal(raw.Response, &msg); err != nil {
		return errors.New(string(raw.Response))
	}
	return errors.New(msg)
}

// actionResponse returns the raw response field of an ok body, or the server message of an err one
func actionResponse(resp []byte) (json.RawMessage, error) {
	if err := actionError(resp); err != nil {
		return nil, err
	}
	var raw struct {
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(resp, &raw); err != nil {
		return nil, err
	}
	return raw.Response, nil
}

// actionData returns the response.data string of an ok body, or the server message of an err one
func actionData(resp []byte) (string, error) {
	raw, err := actionResponse(resp)
	if err != nil {
		return "", err
	}
	var response struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", err
	}
	return response.Data, nil
}

func (e *Exchange) postAction(
	ctx context.Context,
	action any,
	signature SignatureResult,
	nonce int64,
	vault string,
) ([]byte, error) {
	payload := map[string]any{
		"action":    action,
		"nonce":     nonce,
		"signature": signature,
	}

	if e.vault != "" {
		if vault == "" {
			payload["vaultAddress"] = nil
		} else {
			payload["vaultAddress"] = vault
		}
	}

	// Add expiration time if set
	if e.expiresAfter != nil {
		payload["expiresAfter"] = *e.expiresAfter
	}

	return e.client.post(ctx, "/exchange", payload)
}
