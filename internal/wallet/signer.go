package wallet

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// EIP712Domain constants for Hyperliquid.
const (
	ExchangeDomainName              = "Exchange"
	ExchangeDomainVersion           = "1"
	ExchangeDomainChainID           = 1337 // Chain ID for signing domain (not a real chain)
	HyperliquidSignTransactionName  = "HyperliquidSignTransaction"
	HyperliquidSignTransactionChain = 421614
	VerifyingContractAddress        = "0x0000000000000000000000000000000000000000"
	SignatureChainID                = "0x66eee"
)

// TypedDataPayload is the EIP-712 typed data payload sent to the frontend for signing.
type TypedDataPayload struct {
	Types       apitypes.Types          `json:"types"`
	PrimaryType string                  `json:"primaryType"`
	Domain      apitypes.TypedDataDomain `json:"domain"`
	Message     map[string]interface{}  `json:"message"`
}

// OrderSigningPayload contains all the fields needed to construct a signed order.
type OrderSigningPayload struct {
	Coin       string  `json:"coin"`
	IsBuy      bool    `json:"is_buy"`
	Price      float64 `json:"price"`
	Size       float64 `json:"size"`
	ReduceOnly bool    `json:"reduce_only"`
	OrderType  string  `json:"order_type"` // "limit" | "market"
}

// CancelSigningPayload contains fields for a cancel order signing.
type CancelSigningPayload struct {
	Coin    string `json:"coin"`
	OrderID int64  `json:"order_id"`
}

// SignatureResult holds the components of an ECDSA signature.
type SignatureResult struct {
	R string `json:"r"`
	S string `json:"s"`
	V int    `json:"v"`
}

// Signer builds EIP-712 typed data payloads for Hyperliquid exchange actions.
// The frontend WalletConnect SDK uses these payloads to request eth_signTypedData_v4
// from MetaMask or another wallet provider.
type Signer struct {
	network string
}

// NewSigner creates a new Signer for the given network ("testnet" or "mainnet").
func NewSigner(network string) *Signer {
	return &Signer{network: network}
}

// IsMainnet returns true if configured for mainnet.
func (s *Signer) IsMainnet() bool {
	return s.network == "mainnet"
}

// BuildOrderTypedData builds an EIP-712 typed data payload for order signing.
// This constructs the phantom Agent EIP-712 payload that Hyperliquid requires.
//
// The flow:
//  1. This builds the typed data JSON
//  2. The frontend sends it to MetaMask via eth_signTypedData_v4
//  3. The signature is returned to the backend
//  4. The backend injects it into the /exchange API request
func (s *Signer) BuildOrderTypedData(actionHash []byte) (*TypedDataPayload, error) {
	isMainnet := s.IsMainnet()
	source := "b" // testnet
	if isMainnet {
		source = "a" // mainnet
	}

	phantomAgent := map[string]interface{}{
		"source":       source,
		"connectionId": actionHash,
	}

	chainID := math.HexOrDecimal256(*big.NewInt(ExchangeDomainChainID))

	payload := &TypedDataPayload{
		Types: apitypes.Types{
			"EIP712Domain": []apitypes.Type{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
			},
			"Agent": []apitypes.Type{
				{Name: "source", Type: "string"},
				{Name: "connectionId", Type: "bytes32"},
			},
		},
		PrimaryType: "Agent",
		Domain: apitypes.TypedDataDomain{
			Name:              ExchangeDomainName,
			Version:           ExchangeDomainVersion,
			ChainId:           &chainID,
			VerifyingContract: VerifyingContractAddress,
		},
		Message: phantomAgent,
	}

	return payload, nil
}

// BuildUserSignedTypedData builds an EIP-712 typed data payload for user-signed actions
// (transfers, agent approval, etc.). These use a different domain than L1 actions.
func (s *Signer) BuildUserSignedTypedData(
	action map[string]interface{},
	payloadTypes []apitypes.Type,
	primaryType string,
) (*TypedDataPayload, error) {
	isMainnet := s.IsMainnet()

	action["signatureChainId"] = SignatureChainID
	if isMainnet {
		action["hyperliquidChain"] = "Mainnet"
	} else {
		action["hyperliquidChain"] = "Testnet"
	}

	chainID := math.HexOrDecimal256(*big.NewInt(HyperliquidSignTransactionChain))

	types := apitypes.Types{
		"EIP712Domain": []apitypes.Type{
			{Name: "name", Type: "string"},
			{Name: "version", Type: "string"},
			{Name: "chainId", Type: "uint256"},
			{Name: "verifyingContract", Type: "address"},
		},
	}
	types[primaryType] = payloadTypes

	payload := &TypedDataPayload{
		Types:       types,
		PrimaryType: primaryType,
		Domain: apitypes.TypedDataDomain{
			Name:              HyperliquidSignTransactionName,
			Version:           ExchangeDomainVersion,
			ChainId:           &chainID,
			VerifyingContract: VerifyingContractAddress,
		},
		Message: action,
	}

	return payload, nil
}

// BuildAgentApprovalTypedData builds typed data for approving an agent.
func (s *Signer) BuildAgentApprovalTypedData(agentAddress, agentName string, nonce int64) (*TypedDataPayload, error) {
	action := map[string]interface{}{
		"agentAddress": agentAddress,
		"agentName":    agentName,
		"nonce":        nonce,
	}

	payloadTypes := []apitypes.Type{
		{Name: "hyperliquidChain", Type: "string"},
		{Name: "agentAddress", Type: "address"},
		{Name: "agentName", Type: "string"},
		{Name: "nonce", Type: "uint64"},
	}

	return s.BuildUserSignedTypedData(action, payloadTypes, "HyperliquidTransaction:ApproveAgent")
}

// BuildUsdTransferTypedData builds typed data for a USD transfer action.
func (s *Signer) BuildUsdTransferTypedData(destination string, amount string, nonce int64) (*TypedDataPayload, error) {
	action := map[string]interface{}{
		"destination": destination,
		"amount":      amount,
		"time":        big.NewInt(nonce),
	}

	payloadTypes := []apitypes.Type{
		{Name: "hyperliquidChain", Type: "string"},
		{Name: "destination", Type: "string"},
		{Name: "amount", Type: "string"},
		{Name: "time", Type: "uint64"},
	}

	return s.BuildUserSignedTypedData(action, payloadTypes, "HyperliquidTransaction:UsdSend")
}

// ComputeActionHash computes the keccak256 action hash for L1 signing.
// This matches the actionHash function in go-hyperliquid's signing.go.
// msgpackData is the msgpack-serialized action bytes.
// vaultAddress is the vault address (empty string for no vault).
// nonce is the timestamp-based nonce.
func ComputeActionHash(msgpackData []byte, vaultAddress string, nonce int64) []byte {
	data := make([]byte, len(msgpackData))
	copy(data, msgpackData)

	// Append nonce as 8 bytes big-endian
	nonceBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(nonceBytes, uint64(nonce))
	data = append(data, nonceBytes...)

	// Append vault address flag + address bytes
	if vaultAddress == "" {
		data = append(data, 0x00)
	} else {
		data = append(data, 0x01)
		addr := strings.TrimPrefix(vaultAddress, "0x")
		addrBytes, _ := hex.DecodeString(addr)
		data = append(data, addrBytes...)
	}

	hash := crypto.Keccak256(data)
	return hash
}

// SignWithPrivateKey signs an EIP-712 typed data payload with a private key.
// This is used when the backend holds the key directly (not via WalletConnect).
func SignWithPrivateKey(privateKey *ecdsa.PrivateKey, typedData apitypes.TypedData) (*SignatureResult, error) {
	domainSeparator, err := typedData.HashStruct("EIP712Domain", typedData.Domain.Map())
	if err != nil {
		return nil, fmt.Errorf("hash domain: %w", err)
	}

	typedDataHash, err := typedData.HashStruct(typedData.PrimaryType, typedData.Message)
	if err != nil {
		return nil, fmt.Errorf("hash typed data: %w", err)
	}

	rawData := []byte{0x19, 0x01}
	rawData = append(rawData, domainSeparator...)
	rawData = append(rawData, typedDataHash...)
	msgHash := crypto.Keccak256Hash(rawData)

	signature, err := crypto.Sign(msgHash.Bytes(), privateKey)
	if err != nil {
		return nil, fmt.Errorf("sign message: %w", err)
	}

	r := new(big.Int).SetBytes(signature[:32])
	sVal := new(big.Int).SetBytes(signature[32:64])
	v := int(signature[64]) + 27

	return &SignatureResult{
		R: hexutil.EncodeBig(r),
		S: hexutil.EncodeBig(sVal),
		V: v,
	}, nil
}

// ToJSON serializes the typed data payload to a JSON string for the frontend.
func (p *TypedDataPayload) ToJSON() (string, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal typed data: %w", err)
	}
	return string(data), nil
}

// ParseSignature parses a JSON signature result from the frontend.
func ParseSignature(sigJSON string) (*SignatureResult, error) {
	var result SignatureResult
	if err := json.Unmarshal([]byte(sigJSON), &result); err != nil {
		return nil, fmt.Errorf("parse signature: %w", err)
	}
	if result.R == "" || result.S == "" {
		return nil, fmt.Errorf("invalid signature: missing r or s components")
	}
	return &result, nil
}

// FormatFloat formats a float64 to a string for Hyperliquid API compatibility.
func FormatFloat(value float64) string {
	// Hyperliquid expects strings without trailing zeros and no scientific notation
	if value == float64(int64(value)) {
		return fmt.Sprintf("%.1f", value)
	}
	return strings.TrimRight(fmt.Sprintf("%.6f", value), "0")
}

// BuildCancelActionHash computes the action hash for a cancel action.
func BuildCancelActionHash(assetID int, orderID int64, vaultAddress string, nonce int64) []byte {
	// This builds the msgpack equivalent of a cancel action
	// In practice, msgpack encoding would be used; here we build a simplified representation
	var buf bytes.Buffer

	// Mimic msgpack encoding of a CancelAction
	// map with 3 entries: type, dex, cancels
	buf.WriteByte(0x83) // fixmap with 3 entries

	// "type" -> "cancel"
	buf.WriteByte(0xa4) // fixstr len 4
	buf.WriteString("type")
	buf.WriteByte(0xa6) // fixstr len 6
	buf.WriteString("cancel")

	// "dex" -> ""
	buf.WriteByte(0xa3) // fixstr len 3
	buf.WriteString("dex")
	buf.WriteByte(0xa0) // empty string

	// "cancels" -> array of 1
	buf.WriteByte(0xa7) // fixstr len 7
	buf.WriteString("cancels")
	buf.WriteByte(0x91) // fixarray len 1

	// cancel item: map with 2 entries: a, o
	buf.WriteByte(0x82) // fixmap with 2 entries

	// "a" -> assetID
	buf.WriteByte(0xa1) // fixstr len 1
	buf.WriteString("a")
	// Encode assetID as msgpack integer
	encodeMsgpackInt(&buf, int64(assetID))

	// "o" -> orderID
	buf.WriteByte(0xa1) // fixstr len 1
	buf.WriteString("o")
	encodeMsgpackInt(&buf, orderID)

	return ComputeActionHash(buf.Bytes(), vaultAddress, nonce)
}

// encodeMsgpackInt writes a msgpack-encoded integer to the buffer.
func encodeMsgpackInt(buf *bytes.Buffer, val int64) {
	switch {
	case val >= 0 && val <= 127:
		buf.WriteByte(byte(val))
	case val >= -32 && val <= -1:
		buf.WriteByte(byte(val))
	case val >= -128 && val <= 127:
		buf.WriteByte(0xd0)
		buf.WriteByte(byte(val))
	case val >= -32768 && val <= 32767:
		buf.WriteByte(0xd1)
		binary.Write(buf, binary.BigEndian, int16(val))
	case val >= -2147483648 && val <= 2147483647:
		buf.WriteByte(0xd2)
		binary.Write(buf, binary.BigEndian, int32(val))
	default:
		buf.WriteByte(0xd3)
		binary.Write(buf, binary.BigEndian, val)
	}
}
