package types

import (
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	"github.com/OffchainLabs/prysm/v7/consensus-types/interfaces"
	ethpb "github.com/OffchainLabs/prysm/v7/proto/prysm/v1alpha1"
	"github.com/OffchainLabs/prysm/v7/runtime/version"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"

	log "github.com/bloXroute-Labs/bxcommon-go/v2/logger"
	"github.com/bloXroute-Labs/bxcommon-go/v2/types"

	"github.com/bloXroute-Labs/gateway/v2/blockchain/bdn"
	bxethcommon "github.com/bloXroute-Labs/gateway/v2/blockchain/common"
)

// NewBeaconBlockNotification creates beacon block notification
func NewBeaconBlockNotification(block interfaces.ReadOnlySignedBeaconBlock) (BlockNotification, error) {
	genericBlock, err := bdn.PbGenericBlock(block)
	if err != nil {
		return nil, err
	}

	switch block.Version() {
	case version.Deneb:
		blk := genericBlock.GetDeneb().GetBlock()

		hash, err := blk.GetBlock().HashTreeRoot()
		if err != nil {
			return nil, err
		}

		return &DenebBlockNotification{
			Hash:                   hex.EncodeToString(hash[:]),
			SignedBeaconBlockDeneb: blk,
		}, nil
	case version.Electra:
		blk := genericBlock.GetElectra().GetBlock()

		hash, err := blk.GetBlock().HashTreeRoot()
		if err != nil {
			return nil, err
		}

		return &ElectraBlockNotification{
			Hash:                     hex.EncodeToString(hash[:]),
			SignedBeaconBlockElectra: blk,
		}, nil
	case version.Fulu:
		blk := genericBlock.GetFulu().GetBlock()

		hash, err := blk.GetBlock().HashTreeRoot()
		if err != nil {
			return nil, err
		}

		return &FuluBlockNotification{
			Hash:                  hex.EncodeToString(hash[:]),
			SignedBeaconBlockFulu: blk,
		}, nil
	default:
		return nil, fmt.Errorf("not supported %s", version.String(block.Version()))
	}
}

// ElectraBlockNotification represents Electra beacon block notification
type ElectraBlockNotification struct {
	*ethpb.SignedBeaconBlockElectra

	Hash string `json:"hash"`

	notificationType types.FeedType
	source           *NodeEndpoint
}

// WithFields returns notification with specified fields
func (e *ElectraBlockNotification) WithFields(fields []string) Notification {
	block := ElectraBlockNotification{}
	for _, param := range fields {
		switch param {
		case "hash":
			block.Hash = e.Hash
		case "header":
			if block.SignedBeaconBlockElectra == nil {
				block.SignedBeaconBlockElectra = &ethpb.SignedBeaconBlockElectra{}
			}

			if block.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
			block.Block.ProposerIndex = e.GetBlock().GetProposerIndex()
			block.Block.ParentRoot = e.GetBlock().GetParentRoot()
			block.Block.StateRoot = e.GetBlock().GetStateRoot()
		case "slot":
			if block.SignedBeaconBlockElectra == nil {
				block.SignedBeaconBlockElectra = &ethpb.SignedBeaconBlockElectra{}
			}

			if block.SignedBeaconBlockElectra.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
		case "body":
			if block.SignedBeaconBlockElectra == nil {
				block.SignedBeaconBlockElectra = &ethpb.SignedBeaconBlockElectra{}
			}

			if block.SignedBeaconBlockElectra.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Body = e.GetBlock().GetBody()
		}
	}

	return &block
}

// Filters -
func (e *ElectraBlockNotification) Filters() (map[string]interface{}, error) {
	return nil, nil
}

// LocalRegion -
func (e *ElectraBlockNotification) LocalRegion() bool {
	return false
}

// GetHash returns block hash
func (e *ElectraBlockNotification) GetHash() string {
	return e.Hash
}

// NotificationType returns feed name
func (e *ElectraBlockNotification) NotificationType() types.FeedType {
	return e.notificationType
}

// SetNotificationType sets feed name
func (e *ElectraBlockNotification) SetNotificationType(feedType types.FeedType) {
	e.notificationType = feedType
}

// SetSource sets source endpoint
func (e *ElectraBlockNotification) SetSource(endpoint *NodeEndpoint) {
	e.source = endpoint
}

// IsNil returns true if nil
func (e *ElectraBlockNotification) IsNil() bool {
	return e == nil
}

// Clone clones notification
func (e *ElectraBlockNotification) Clone() BlockNotification {
	n := *e
	return &n
}

// DenebBlockNotification represents Deneb beacon block notification
type DenebBlockNotification struct {
	*ethpb.SignedBeaconBlockDeneb

	Hash string `json:"hash"`

	notificationType types.FeedType
	source           *NodeEndpoint
}

// WithFields returns notification with specified fields
func (e *DenebBlockNotification) WithFields(fields []string) Notification {
	block := DenebBlockNotification{}
	for _, param := range fields {
		switch param {
		case "hash":
			block.Hash = e.Hash
		case "header":
			if block.SignedBeaconBlockDeneb == nil {
				block.SignedBeaconBlockDeneb = &ethpb.SignedBeaconBlockDeneb{}
			}

			if block.Block == nil {
				block.Block = &ethpb.BeaconBlockDeneb{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
			block.Block.ProposerIndex = e.GetBlock().GetProposerIndex()
			block.Block.ParentRoot = e.GetBlock().GetParentRoot()
			block.Block.StateRoot = e.GetBlock().GetStateRoot()
		case "slot":
			if block.SignedBeaconBlockDeneb == nil {
				block.SignedBeaconBlockDeneb = &ethpb.SignedBeaconBlockDeneb{}
			}

			if block.SignedBeaconBlockDeneb.Block == nil {
				block.Block = &ethpb.BeaconBlockDeneb{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
		case "body":
			if block.SignedBeaconBlockDeneb == nil {
				block.SignedBeaconBlockDeneb = &ethpb.SignedBeaconBlockDeneb{}
			}

			if block.SignedBeaconBlockDeneb.Block == nil {
				block.Block = &ethpb.BeaconBlockDeneb{}
			}

			block.Block.Body = e.GetBlock().GetBody()
		}
	}

	return &block
}

// Filters converts filters as field value map
func (e *DenebBlockNotification) Filters() (map[string]interface{}, error) {
	return nil, nil
}

// LocalRegion -
func (e *DenebBlockNotification) LocalRegion() bool {
	return false
}

// GetHash returns block hash
func (e *DenebBlockNotification) GetHash() string {
	return e.Hash
}

// SetNotificationType - set feed name
func (e *DenebBlockNotification) SetNotificationType(feedName types.FeedType) {
	e.notificationType = feedName
}

// NotificationType - feed name
func (e *DenebBlockNotification) NotificationType() types.FeedType {
	return e.notificationType
}

// SetSource - source blockchain node endpoint
func (e *DenebBlockNotification) SetSource(source *NodeEndpoint) {
	e.source = source
}

// Source - source blockchain node endpoint
func (e *DenebBlockNotification) Source() *NodeEndpoint {
	return e.source
}

// IsNil returns true if nil
func (e *DenebBlockNotification) IsNil() bool {
	return e == nil
}

// Clone clones notification
func (e *DenebBlockNotification) Clone() BlockNotification {
	n := *e
	return &n
}

// FuluBlockNotification represents Fulu beacon block notification
type FuluBlockNotification struct {
	*ethpb.SignedBeaconBlockFulu

	Hash string `json:"hash"`

	notificationType types.FeedType
	source           *NodeEndpoint
}

// WithFields returns notification with specified fields
func (e *FuluBlockNotification) WithFields(fields []string) Notification {
	block := FuluBlockNotification{}
	for _, param := range fields {
		switch param {
		case "hash":
			block.Hash = e.Hash
		case "header":
			if block.SignedBeaconBlockFulu == nil {
				block.SignedBeaconBlockFulu = &ethpb.SignedBeaconBlockFulu{}
			}

			if block.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
			block.Block.ProposerIndex = e.GetBlock().GetProposerIndex()
			block.Block.ParentRoot = e.GetBlock().GetParentRoot()
			block.Block.StateRoot = e.GetBlock().GetStateRoot()
		case "slot":
			if block.SignedBeaconBlockFulu == nil {
				block.SignedBeaconBlockFulu = &ethpb.SignedBeaconBlockFulu{}
			}

			if block.SignedBeaconBlockFulu.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Slot = e.GetBlock().GetSlot()
		case "body":
			if block.SignedBeaconBlockFulu == nil {
				block.SignedBeaconBlockFulu = &ethpb.SignedBeaconBlockFulu{}
			}

			if block.SignedBeaconBlockFulu.Block == nil {
				block.Block = &ethpb.BeaconBlockElectra{}
			}

			block.Block.Body = e.GetBlock().GetBody()
		}
	}

	return &block
}

// Filters -
func (e *FuluBlockNotification) Filters() (map[string]interface{}, error) {
	return nil, nil
}

// LocalRegion -
func (e *FuluBlockNotification) LocalRegion() bool {
	return false
}

// GetHash returns block hash
func (e *FuluBlockNotification) GetHash() string {
	return e.Hash
}

// NotificationType returns feed name
func (e *FuluBlockNotification) NotificationType() types.FeedType {
	return e.notificationType
}

// SetNotificationType sets feed name
func (e *FuluBlockNotification) SetNotificationType(feedType types.FeedType) {
	e.notificationType = feedType
}

// SetSource sets source endpoint
func (e *FuluBlockNotification) SetSource(endpoint *NodeEndpoint) {
	e.source = endpoint
}

// IsNil returns true if nil
func (e *FuluBlockNotification) IsNil() bool {
	return e == nil
}

// Clone clones notification
func (e *FuluBlockNotification) Clone() BlockNotification {
	n := *e
	return &n
}

// EthBlockNotification - represents a single block
type EthBlockNotification struct {
	BlockHash        *ethcommon.Hash `json:"hash,omitempty"`
	Block            *bxethcommon.Block
	Header           *Header                  `json:"header,omitempty"`
	Transactions     []map[string]interface{} `json:"transactions,omitempty"`
	Uncles           []Header                 `json:"uncles,omitempty"`
	ValidatorInfo    []*FutureValidatorInfo   `json:"future_validator_info,omitempty"`
	Withdrawals      ethtypes.Withdrawals     `json:"withdrawals,omitempty"`
	RawTransactions  [][]byte                 `json:"raw_transactions,omitempty"`
	notificationType types.FeedType
	source           *NodeEndpoint
	rawTxsMu         *sync.RWMutex
	txsMu            *sync.RWMutex
	rawTxsCache      *[][]byte
	txsWithoutSender []map[string]interface{}
	// lazy is set when the block was built without its transactions: they are decoded from the
	// raw encodings on first use, once, and shared by every copy of the notification.
	lazy *lazyTxs
}

// lazyTxs decodes a block's transactions from their raw encodings on first use.
type lazyTxs struct {
	once sync.Once
	raw  [][]byte
	txs  []*ethtypes.Transaction
	err  error
}

func (l *lazyTxs) get() ([]*ethtypes.Transaction, error) {
	l.once.Do(func() {
		txs := make([]*ethtypes.Transaction, 0, len(l.raw))
		for i, raw := range l.raw {
			var tx ethtypes.Transaction
			if err := tx.UnmarshalBinary(raw); err != nil {
				l.err = fmt.Errorf("transaction %d of %d: %w", i+1, len(l.raw), err)
				// decoded once per block, so this logs once however many subscribers ask
				log.Errorf("failed to decode block transactions: %v", l.err)
				return
			}
			txs = append(txs, &tx)
		}
		l.txs = txs
	})
	return l.txs, l.err
}

// NewEthBlockNotification creates ETH block notification
func NewEthBlockNotification(blockchainNetwork string, hash ethcommon.Hash, block *bxethcommon.Block, info []*FutureValidatorInfo) (*EthBlockNotification, error) {
	if hash == (ethcommon.Hash{}) {
		return nil, errors.New("empty block hash")
	}
	ethUncles := make([]Header, 0, len(block.Uncles()))
	for _, uncle := range block.Uncles() {
		ethUncle := ConvertEthHeaderToBlockNotificationHeader(blockchainNetwork, uncle)
		ethUncles = append(ethUncles, *ethUncle)
	}
	return &EthBlockNotification{
		BlockHash:     &hash,
		Block:         block,
		Header:        ConvertEthHeaderToBlockNotificationHeader(blockchainNetwork, block.Header()),
		Uncles:        ethUncles,
		ValidatorInfo: info,
		Withdrawals:   block.Withdrawals(),
		// to parse raw transactions and transactions separately, we need to lock the mutexes
		rawTxsMu:    &sync.RWMutex{},
		txsMu:       &sync.RWMutex{},
		rawTxsCache: new([][]byte),
	}, nil
}

// SeedRawTransactions stores pre-encoded canonical transactions, so subscribers do not re-encode them
func (ethBlockNotification *EthBlockNotification) SeedRawTransactions(raw [][]byte) {
	if ethBlockNotification.rawTxsCache == nil {
		return
	}

	ethBlockNotification.rawTxsMu.Lock()
	defer ethBlockNotification.rawTxsMu.Unlock()
	*ethBlockNotification.rawTxsCache = raw
}

// SeedLazyTransactions makes the notification carry its transactions as canonical raw encodings
// only, for a Block built without its transactions: the raw encodings are served as they are and
// the transactions are decoded on first use, once. A consumer that only wants raw transactions
// then never pays for decoding them. It must be called before the notification is shared.
func (ethBlockNotification *EthBlockNotification) SeedLazyTransactions(raw [][]byte) {
	ethBlockNotification.SeedRawTransactions(raw)
	ethBlockNotification.lazy = &lazyTxs{raw: raw}
}

// blockTransactions returns the block's transactions, decoding them first when they are lazy.
func (ethBlockNotification *EthBlockNotification) blockTransactions() ([]*ethtypes.Transaction, error) {
	if ethBlockNotification.lazy != nil {
		return ethBlockNotification.lazy.get()
	}
	if ethBlockNotification.Block == nil {
		return nil, nil
	}
	return ethBlockNotification.Block.Transactions(), nil
}

// TransactionsDecodeError reports why the block's transactions could not be decoded, decoding
// them first if they are lazy. It is nil when the transactions decode, or are not lazy. A block
// that fails here has no parsed transactions, so a consumer of them should drop the block
// rather than pass it on looking empty; its raw transactions are still served.
func (ethBlockNotification *EthBlockNotification) TransactionsDecodeError() error {
	if ethBlockNotification.lazy == nil {
		return nil
	}
	_, err := ethBlockNotification.lazy.get()
	return err
}

// IncludesParsedTransactions reports whether a block feed's includes ask for decoded
// transactions, as opposed to raw ones.
func IncludesParsedTransactions(includes []string) bool {
	for _, include := range includes {
		if include == "transactions" || include == "transactions_without_sender" {
			return true
		}
	}
	return false
}

// GetTransactions returns a shallow copy of the transactions slice
func (ethBlockNotification *EthBlockNotification) GetTransactions() []map[string]interface{} {
	return ethBlockNotification.parseTransactions(true)
}

// GetTransactionsWithoutSender returns the transactions like GetTransactions, but without "from":
// it does not recover each transaction's sender, which costs an ecrecover per transaction.
func (ethBlockNotification *EthBlockNotification) GetTransactionsWithoutSender() []map[string]interface{} {
	return ethBlockNotification.parseTransactions(false)
}

func (ethBlockNotification *EthBlockNotification) parseRawTransactions() [][]byte {
	ethBlockNotification.rawTxsMu.Lock()
	defer ethBlockNotification.rawTxsMu.Unlock()
	if ethBlockNotification.RawTransactions != nil {
		return ethBlockNotification.RawTransactions
	}

	if ethBlockNotification.rawTxsCache != nil && *ethBlockNotification.rawTxsCache != nil {
		ethBlockNotification.RawTransactions = *ethBlockNotification.rawTxsCache
		return ethBlockNotification.RawTransactions
	}

	rawTransactions := make([][]byte, 0)
	if ethBlockNotification.Block != nil {
		for _, tx := range ethBlockNotification.Block.Transactions() {
			rawTx, err := tx.MarshalBinary()
			if err != nil {
				log.Errorf("failed to marshal transaction: %v", err)
				return nil
			}
			rawTransactions = append(rawTransactions, rawTx)
		}
	} else {
		log.Errorf("block is nil, cannot parse raw transactions for block hash: %s", ethBlockNotification.GetHash())
	}

	ethBlockNotification.RawTransactions = rawTransactions
	if ethBlockNotification.rawTxsCache != nil {
		*ethBlockNotification.rawTxsCache = rawTransactions
	}

	return rawTransactions
}

// GetRawTransactions returns raw transactions
func (ethBlockNotification *EthBlockNotification) GetRawTransactions() [][]byte {
	ethBlockNotification.rawTxsMu.RLock()
	defer ethBlockNotification.rawTxsMu.RUnlock()
	return ethBlockNotification.RawTransactions
}

func (ethBlockNotification *EthBlockNotification) parseTransactionsWithSenders(senders map[string]Sender) []map[string]interface{} {
	ethBlockNotification.txsMu.Lock()
	defer ethBlockNotification.txsMu.Unlock()
	if ethBlockNotification.Block != nil || ethBlockNotification.lazy != nil {
		blockTxs, err := ethBlockNotification.blockTransactions()
		if err != nil {
			return nil // logged once, by the decode
		}
		ethTxs := make([]map[string]interface{}, 0)
		for _, tx := range blockTxs {
			if sender, ok := senders[tx.Hash().String()]; ok {
				txFields, err := parseFieldsFromTx(tx, false)
				if err != nil {
					log.Errorf("failed to parse fields from txs: %v", err)
					return nil
				}
				txFields["from"] = sender.String()
				ethTxs = append(ethTxs, txFields)
			} else {
				txFields, err := parseFieldsFromTx(tx, true)
				if err != nil {
					log.Errorf("failed to parse fields from txs: %v", err)
					return nil
				}
				ethTxs = append(ethTxs, txFields)
			}
		}
		ethBlockNotification.Transactions = ethTxs
		return ethTxs
	}
	return nil
}

func (ethBlockNotification *EthBlockNotification) parseTransactions(includeFrom bool) []map[string]interface{} {
	ethBlockNotification.txsMu.Lock()
	defer ethBlockNotification.txsMu.Unlock()

	// Separate caches, or the first caller decides whether "from" is there for everyone. Without a
	// Block the raw path always includes it, so both variants share Transactions.
	hasBlockTxs := ethBlockNotification.Block != nil || ethBlockNotification.lazy != nil
	cache := &ethBlockNotification.Transactions
	if !includeFrom && hasBlockTxs {
		cache = &ethBlockNotification.txsWithoutSender
	}
	if *cache != nil {
		return *cache
	}

	if hasBlockTxs {
		blockTxs, err := ethBlockNotification.blockTransactions()
		if err != nil {
			return nil // logged once, by the decode
		}
		ethTxs := make([]map[string]interface{}, 0)

		for _, tx := range blockTxs {
			txFields, err := parseFieldsFromTx(tx, includeFrom)
			if err != nil {
				log.Errorf("failed to parse fields from txs: %v", err)
				return nil
			}
			ethTxs = append(ethTxs, txFields)
		}

		*cache = ethTxs
		return ethTxs
	}

	ethTxsFromRaw, err := ethBlockNotification.parseTransactionsFromRaw()
	if err != nil {
		log.Errorf("failed to parse transactions from raw: %v", err)
		return nil
	}

	*cache = ethTxsFromRaw
	return ethTxsFromRaw
}

func (ethBlockNotification *EthBlockNotification) parseTransactionsFromRaw() ([]map[string]any, error) {
	rawTxs := ethBlockNotification.GetRawTransactions()
	ethTxs := make([]map[string]any, 0)

	for _, rawTx := range rawTxs {
		var tx ethtypes.Transaction
		err := tx.UnmarshalBinary(rawTx)
		if err != nil {
			return nil, err
		}

		ethTxFields, err := parseFieldsFromTx(&tx, true)
		if err != nil {
			return nil, err
		}
		ethTxs = append(ethTxs, ethTxFields)
	}

	return ethTxs, nil
}

func parseFieldsFromTx(tx *ethtypes.Transaction, includeFrom bool) (map[string]any, error) {
	ethTx := NewEthTransaction(tx, EmptySender)
	var fields map[string]interface{}
	if includeFrom {
		var err error
		fields, err = ethTx.Fields(AllFieldsWithFrom)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		fields, err = ethTx.Fields(AllFields)
		if err != nil {
			return nil, err
		}
	}
	txType, err := ethTx.Type()
	if err != nil {
		return nil, err
	}
	if txType >= ethtypes.DynamicFeeTxType {
		fields["gasPrice"] = fields["maxFeePerGas"]
	}

	return fields, nil
}

// FutureValidatorInfo - represents information about the validator information of the second block after the current block
type FutureValidatorInfo struct {
	BlockHeight uint64 `json:"block_height"`
	WalletID    string `json:"wallet_id"`
	Accessible  bool   `json:"accessible"`
}

// Header - represents Ethereum block header
type Header struct {
	ParentHash       ethcommon.Hash     `json:"parentHash"`
	Sha3Uncles       ethcommon.Hash     `json:"sha3Uncles"`
	Miner            *ethcommon.Address `json:"miner"`
	StateRoot        ethcommon.Hash     `json:"stateRoot"`
	TransactionsRoot ethcommon.Hash     `json:"transactionsRoot"`
	ReceiptsRoot     ethcommon.Hash     `json:"receiptsRoot"`
	LogsBloom        string             `json:"logsBloom"`
	Difficulty       string             `json:"difficulty"`
	Number           string             `json:"number"`
	GasLimit         string             `json:"gasLimit"`
	GasUsed          string             `json:"gasUsed"`
	Timestamp        string             `json:"timestamp"`
	MilliTimestamp   string             `json:"milliTimestamp"`
	ExtraData        string             `json:"extraData"`
	MixHash          ethcommon.Hash     `json:"mixHash"`
	Nonce            string             `json:"nonce"`
	BaseFee          *int               `json:"baseFeePerGas,omitempty"`
	WithdrawalsHash  *ethcommon.Hash    `json:"withdrawalsRoot,omitempty"`
	BlobGasUsed      string             `json:"blobGasUsed,omitempty"`
	ExcessBlobGas    string             `json:"excessBlobGas,omitempty"`
	ParentBeaconRoot *ethcommon.Hash    `json:"parentBeaconBlockRoot,omitempty"`
	RequestsHash     *ethcommon.Hash    `json:"requestsHash,omitempty"`
	hexNumber        uint64
}

// GetNumber returns the block number from the header in uint64
func (h *Header) GetNumber() uint64 {
	return h.hexNumber
}

// ConvertEthHeaderToBlockNotificationHeader converts Ethereum header to bloxroute Ethereum Header
func ConvertEthHeaderToBlockNotificationHeader(blockchainNetwork string, ethHeader *ethtypes.Header) *Header {
	var blobGasUsed, excessBlobGas string
	var parentBeaconRoot *ethcommon.Hash
	if ethHeader.BlobGasUsed != nil {
		blobGasUsed = hexutil.EncodeUint64(*ethHeader.BlobGasUsed)
	}
	if ethHeader.ExcessBlobGas != nil {
		excessBlobGas = hexutil.EncodeUint64(*ethHeader.ExcessBlobGas)
	}
	if ethHeader.ParentBeaconRoot != nil {
		parentBeaconRoot = ethHeader.ParentBeaconRoot
	}

	// BSC related field from BEP-520
	// In ETH MixDigest is Randao instead
	milliseconds := uint64(0)
	if (blockchainNetwork == types.BSCMainnet || blockchainNetwork == types.BSCTestnet) && ethHeader.MixDigest != (ethcommon.Hash{}) {
		milliseconds = uint256.NewInt(0).SetBytes32(ethHeader.MixDigest[:]).Uint64()
	}
	milliTimestamp := ethHeader.Time*1000 + milliseconds

	newHeader := Header{
		ParentHash:       ethHeader.ParentHash,
		Sha3Uncles:       ethHeader.UncleHash,
		Miner:            &ethHeader.Coinbase,
		StateRoot:        ethHeader.Root,
		TransactionsRoot: ethHeader.TxHash,
		ReceiptsRoot:     ethHeader.ReceiptHash,
		LogsBloom:        fmt.Sprintf("0x%v", hex.EncodeToString(ethHeader.Bloom.Bytes())),
		Difficulty:       hexutil.EncodeBig(ethHeader.Difficulty),
		hexNumber:        ethHeader.Number.Uint64(),
		Number:           hexutil.EncodeBig(ethHeader.Number),
		GasLimit:         hexutil.EncodeUint64(ethHeader.GasLimit),
		GasUsed:          hexutil.EncodeUint64(ethHeader.GasUsed),
		Timestamp:        hexutil.EncodeUint64(ethHeader.Time),
		MilliTimestamp:   hexutil.EncodeUint64(milliTimestamp),
		ExtraData:        hexutil.Encode(ethHeader.Extra),
		MixHash:          ethHeader.MixDigest,
		Nonce:            fmt.Sprintf("0x%016s", hexutil.EncodeUint64(ethHeader.Nonce.Uint64())[2:]),
		WithdrawalsHash:  ethHeader.WithdrawalsHash,
		BlobGasUsed:      blobGasUsed,
		ExcessBlobGas:    excessBlobGas,
		ParentBeaconRoot: parentBeaconRoot,
		RequestsHash:     ethHeader.RequestsHash,
	}
	if ethHeader.BaseFee != nil {
		baseFee := int(ethHeader.BaseFee.Int64())
		newHeader.BaseFee = &baseFee
	}
	return &newHeader
}

// WithFields returns notification with specified fields
func (ethBlockNotification *EthBlockNotification) WithFields(fields []string) Notification {
	block := EthBlockNotification{
		txsMu:       ethBlockNotification.txsMu,
		rawTxsMu:    ethBlockNotification.rawTxsMu,
		rawTxsCache: ethBlockNotification.rawTxsCache,
		Block:       ethBlockNotification.Block,
		lazy:        ethBlockNotification.lazy,
	}

	for _, param := range fields {
		switch param {
		case "hash":
			block.BlockHash = ethBlockNotification.BlockHash
		case "header":
			block.Header = ethBlockNotification.Header
		case "transactions":
			block.Transactions = ethBlockNotification.parseTransactions(true)
		case "transactions_without_sender":
			block.Transactions = ethBlockNotification.parseTransactions(false)
		case "raw_transactions":
			block.RawTransactions = ethBlockNotification.parseRawTransactions()
		case "uncles":
			block.Uncles = ethBlockNotification.Uncles
		case "future_validator_info":
			block.ValidatorInfo = ethBlockNotification.ValidatorInfo
		case "withdrawals":
			block.Withdrawals = ethBlockNotification.Withdrawals
		}
	}
	return &block
}

// GetTxs returns transactions with senders
func (ethBlockNotification *EthBlockNotification) GetTxs(senders map[string]Sender) []map[string]interface{} {
	return ethBlockNotification.parseTransactionsWithSenders(senders)
}

// Filters converts filters as field value map
func (ethBlockNotification *EthBlockNotification) Filters() (map[string]interface{}, error) {
	return nil, nil
}

// LocalRegion -
func (ethBlockNotification *EthBlockNotification) LocalRegion() bool {
	return false
}

// GetHash returns block hash
func (ethBlockNotification *EthBlockNotification) GetHash() string {
	return ethBlockNotification.BlockHash.Hex()
}

// SetNotificationType - set feed name
func (ethBlockNotification *EthBlockNotification) SetNotificationType(feedName types.FeedType) {
	ethBlockNotification.notificationType = feedName
}

// NotificationType - feed name
func (ethBlockNotification *EthBlockNotification) NotificationType() types.FeedType {
	return ethBlockNotification.notificationType
}

// SetSource - source blockchain node endpoint
func (ethBlockNotification *EthBlockNotification) SetSource(source *NodeEndpoint) {
	ethBlockNotification.source = source
}

// Source - source blockchain node endpoint
func (ethBlockNotification *EthBlockNotification) Source() *NodeEndpoint {
	return ethBlockNotification.source
}

// IsNil return true if nil
func (ethBlockNotification *EthBlockNotification) IsNil() bool {
	return ethBlockNotification == nil
}

// Clone clones notification
func (ethBlockNotification *EthBlockNotification) Clone() BlockNotification {
	n := *ethBlockNotification
	return &n
}

// GetRawTxByIndex return rawTransaction data by given index
func (ethBlockNotification *EthBlockNotification) GetRawTxByIndex(index int) []byte {
	raws := ethBlockNotification.parseRawTransactions()
	if index < 0 || index >= len(raws) {
		log.Errorf("failed to find raw transaction by index: %d, block hash %s", index, ethBlockNotification.GetHash())
		return []byte{}
	}
	return raws[index]
}
