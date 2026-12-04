package nodes

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bloXroute-Labs/bxcommon-go/v2/sdnsdk"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/bloXroute-Labs/gateway/v2/metrics"

	"github.com/bloXroute-Labs/bxcommon-go/v2/cert"
	"github.com/bloXroute-Labs/bxcommon-go/v2/clock"
	log "github.com/bloXroute-Labs/bxcommon-go/v2/logger"
	sdnmessage "github.com/bloXroute-Labs/bxcommon-go/v2/sdnsdk/message"
	bxtypes "github.com/bloXroute-Labs/bxcommon-go/v2/types"

	"github.com/bloXroute-Labs/gateway/v2"
	"github.com/bloXroute-Labs/gateway/v2/blockchain"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/beacon"
	bxcommoneth "github.com/bloXroute-Labs/gateway/v2/blockchain/common"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/eth"
	ethtest "github.com/bloXroute-Labs/gateway/v2/blockchain/eth/test"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/network"
	"github.com/bloXroute-Labs/gateway/v2/bxmessage"
	"github.com/bloXroute-Labs/gateway/v2/config"
	"github.com/bloXroute-Labs/gateway/v2/connections"
	"github.com/bloXroute-Labs/gateway/v2/connections/handler"
	pb "github.com/bloXroute-Labs/gateway/v2/protobuf"
	"github.com/bloXroute-Labs/gateway/v2/rpc"
	"github.com/bloXroute-Labs/gateway/v2/servers"
	"github.com/bloXroute-Labs/gateway/v2/services"
	"github.com/bloXroute-Labs/gateway/v2/services/account"
	"github.com/bloXroute-Labs/gateway/v2/services/feed"
	"github.com/bloXroute-Labs/gateway/v2/services/loggers"
	"github.com/bloXroute-Labs/gateway/v2/test"
	"github.com/bloXroute-Labs/gateway/v2/test/bxmock"
	"github.com/bloXroute-Labs/gateway/v2/test/mock"
	"github.com/bloXroute-Labs/gateway/v2/types"
)

var (
	networkNum           bxtypes.NetworkNum = 5
	blockchainIPEndpoint                    = types.NodeEndpoint{IP: "123.45.6.78", Port: 8001}
	blockchainNetworks                      = sdnmessage.BlockchainNetworks{5: bxmock.MockNetwork(networkNum, "Ethereum", "Mainnet", 0)}
)

func setup(t *testing.T, numPeers int) (blockchain.Bridge, *gateway) {
	nm := sdnmessage.NodeModel{
		NodeType:             "EXTERNAL_GATEWAY",
		AccountID:            "gateway-test-account",
		BlockchainNetworkNum: networkNum,
		ExternalIP:           "172.0.0.1",
	}
	ctl := gomock.NewController(t)
	sdn := mock.NewMockSDNHTTP(ctl)
	sdn.EXPECT().NodeID().Return(bxtypes.NodeID("node_id")).AnyTimes()
	sdn.EXPECT().FetchAllBlockchainNetworks().Return(nil).AnyTimes()
	sdn.EXPECT().FetchCustomerAccountModel(gomock.Any()).Return(sdnmessage.Account{}, nil).AnyTimes()
	sdn.EXPECT().MinTxAge().Return(time.Millisecond).AnyTimes()
	sdn.EXPECT().NetworkNum().Return(networkNum).AnyTimes()
	sdn.EXPECT().NodeModel().Return(&nm).AnyTimes()
	sdn.EXPECT().AccountModel().Return(sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{AccountID: nm.AccountID},
	}).AnyTimes()
	sdn.EXPECT().Networks().Return(&blockchainNetworks).AnyTimes()
	sdn.EXPECT().FindNetwork(gomock.Any()).DoAndReturn(func(bxtypes.NetworkNum) (*sdnmessage.BlockchainNetwork, error) {
		return (blockchainNetworks)[5], nil
	}).AnyTimes()

	logConfig := log.Config{
		AppName:      "gateway-test",
		FileName:     "test-logfile",
		FileLevel:    log.TraceLevel,
		ConsoleLevel: log.TraceLevel,
		MaxSize:      100,
		MaxBackups:   2,
		MaxAge:       1,
	}
	txTraceLog := config.TxTraceLog{
		Enabled:        true,
		MaxFileSize:    100,
		MaxBackupFiles: 3,
	}

	bxConfig := &config.Bx{
		NoStats:    true,
		Config:     &logConfig,
		NodeType:   bxtypes.ExternalGateway,
		TxTraceLog: &txTraceLog,
		GRPC:       &config.GRPC{Enabled: true},
	}

	bridge := blockchain.NewBxBridge(eth.Converter{}, true)
	blockchainPeers, blockchainPeersInfo := ethtest.GenerateBlockchainPeersInfo(numPeers)
	node, _ := NewGateway(
		context.Background(),
		bxConfig,
		bridge,
		eth.NewEthWSManager(blockchainPeersInfo,
			eth.NewMockWSProvider,
			bxgateway.WSProviderTimeout,
			false),
		beacon.NewBlobSidecarCacheManager(1606824023),
		blockchainPeers,
		"",
		sdn,
		nil,
		0,
		false,
		false,
	)

	g := node.(*gateway)

	if numPeers != 0 {
		// Required for TxReceipts feed
		g.wsManager.UpdateNodeSyncStatus(blockchainPeers[0], blockchain.Synced)
	}

	g.setupTxStore()
	g.txTrace = loggers.NewTxTrace(nil)
	g.setSyncWithRelay()
	g.feedManager = feed.NewManager(g.sdn, services.NewNoOpSubscriptionServices(),
		g.sdn.AccountModel(), g.stats, networkNum, true, &metrics.NoOpExporter{}, types.AllFeedTypes, 1)

	go g.feedManager.Start(g.context)

	return bridge, g
}

func newBP() (*services.BxTxStore, services.BlockProcessor) {
	txStore := services.NewBxTxStore(time.Minute, blockchainNetworks, time.Minute, services.NewEmptyShortIDAssigner(), services.NewHashHistory("seenTxs", time.Minute), nil, 30*time.Minute, services.NoOpBloomFilter{}, services.NewNoOpBlockCompressorStorage(), false)
	bp := services.NewBlockProcessor(&txStore)
	return &txStore, bp
}

func addRelayConn(g *gateway) (*connections.MockTLS, *handler.Relay) {
	mockTLS := connections.NewMockTLS("1.1.1.1", 1800, "", bxtypes.RelayProxy, "")
	relayConn := handler.NewRelay(g,
		func() (connections.Socket, error) {
			return mockTLS, nil
		},
		&cert.SSLCerts{}, "1.1.1.1", 1800, "", bxtypes.RelayProxy, g.sdn.Networks(), true, true, sdnsdk.LocalInitiatedPort, clock.RealClock{},
		false)

	// set connection as established and ready for broadcast
	_ = relayConn.Connect()
	hello := bxmessage.Hello{
		NodeID:   "1234",
		Protocol: relayConn.Protocol(),
	}
	b, _ := hello.Pack(relayConn.Protocol())
	msg := bxmessage.NewMessageBytes(b, time.Now())
	relayConn.ProcessMessage(msg)

	// advance ack message
	ackBytes, err := mockTLS.MockAdvanceSent()
	if err != nil {
		panic(err)
	}
	var ack bxmessage.Ack
	err = ack.Unpack(ackBytes, relayConn.Protocol())
	if err != nil {
		panic(err)
	}

	// advance sync req
	syncReqBytes, err := mockTLS.MockAdvanceSent()
	if err != nil {
		panic(err)
	}
	var syncReq bxmessage.SyncReq
	err = syncReq.Unpack(syncReqBytes, relayConn.Protocol())
	if err != nil {
		panic(err)
	}

	return mockTLS, relayConn
}

func processEthTxOnBridge(t *testing.T, bridge blockchain.Bridge, ethTx *ethtypes.Transaction, blockchainPeer types.NodeEndpoint) {
	bdnTx, err := bridge.TransactionBlockchainToBDN(ethTx)
	assert.NoError(t, err)

	// send transactions over bridge from blockchain connection
	txs := []*types.BxTransaction{bdnTx}
	err = bridge.SendTransactionsToBDN(txs, blockchainPeer)
	assert.NoError(t, err)
}

func assertTransactionSentToRelay(t *testing.T, ethTx *ethtypes.Transaction, ethTxBytes []byte, relayTLS *connections.MockTLS, relayConn *handler.Relay) {
	msgBytes, err := relayTLS.MockAdvanceSent()
	if err != nil {
		assert.FailNow(t, "no messages sent on relay connection")
	}

	// transaction is broadcast to relays
	var sentTx bxmessage.Tx
	err = sentTx.Unpack(msgBytes, relayConn.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethTx.Hash().Bytes(), sentTx.Hash().Bytes())
	if ethTx.Type() == ethtypes.LegacyTxType {
		assert.Equal(t, ethTxBytes, sentTx.Content())
	} else {
		// first two bytes for tx type thus gets dropped
		assert.Equal(t, ethTxBytes, sentTx.Content()[2:])
	}
}

func assertNoTransactionSentToRelay(t *testing.T, relayTLS *connections.MockTLS) {
	_, err := relayTLS.MockAdvanceSent()
	assert.NotNil(t, err)
}

func assertNoBlockSentToRelay(t *testing.T, relayTLS *connections.MockTLS) {
	_, err := relayTLS.MockAdvanceSent()
	assert.NotNil(t, err)
}

func TestGateway_HandleBridgeTransactionsRequest(t *testing.T) {
	bridge, g := setup(t, 1)
	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	requestID := uuid.New().String()
	tx, content := bxmock.NewSignedEthTxBytes(ethtypes.BlobTxType, 1, nil, big.NewInt(network.EthMainnetChainID))

	hash := types.SHA256Hash(tx.Hash())
	txResult := g.TxStore.Add(types.SHA256Hash(tx.Hash()), content, 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)

	err := bridge.RequestTransactionsFromBDN(requestID, types.SHA256HashList{hash})
	require.NoError(t, err)

	resp := <-bridge.ReceiveRequestedTransactionsFromBDN()

	require.Equal(t, requestID, resp.RequestID)
	require.Equal(t, []*types.BxTransaction{txResult.Transaction}, resp.Transactions)
}

func TestGateway_PushBlockchainConfig(t *testing.T) {
	networkID := bxtypes.NetworkID(1)
	td := "40000"
	// ttd := "500000000000000"
	hash := "0xd4e56740f876aef8c010b86a40d5f56745a118d0906a34e69aec8c0db1cb8fa3"

	bridge, g := setup(t, 1)

	var blockchainNetwork sdnmessage.BlockchainNetwork
	blockchainNetwork.DefaultAttributes.NetworkID = networkID
	blockchainNetwork.DefaultAttributes.ChainDifficulty = td
	// blockchainNetwork.DefaultAttributes.TerminalTotalDifficulty = ttd
	blockchainNetwork.DefaultAttributes.GenesisHash = hash

	(*g.sdn.Networks())[5] = &blockchainNetwork

	var ethConfig network.EthConfig
	wg := sync.WaitGroup{}
	wg.Add(1)

	go func() {
		defer wg.Done()
		ethConfig = <-bridge.ReceiveNetworkConfigUpdates()
	}()

	err := g.pushBlockchainConfig()
	assert.NoError(t, err)

	wg.Wait()
	assert.NotNil(t, ethConfig)

	expectedTD, _ := new(big.Int).SetString("40000", 16)
	expectedTTD := big.NewInt(math.MaxInt)
	expectedHash := common.HexToHash(hash)

	assert.Equal(t, uint64(networkID), ethConfig.Network)
	assert.Equal(t, expectedTD, ethConfig.TotalDifficulty)
	assert.Equal(t, expectedTTD, ethConfig.TerminalTotalDifficulty)
	assert.Equal(t, expectedHash, ethConfig.Genesis)
	assert.Equal(t, expectedHash, ethConfig.Head)
}

func TestGateway_HandleTransactionFromBlockchain_SeenInBloomFilter(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	bf, err := services.NewBloomFilter(context.Background(), clock.RealClock{}, time.Hour, "", 1e6, 1000)
	defer func() { _ = os.Remove("bloom") }()
	require.NoError(t, err)

	g.TxStore = services.NewEthTxStore(g.clock, 30*time.Minute, 10*time.Minute,
		services.NewEmptyShortIDAssigner(), services.NewHashHistory("seenTxs", 30*time.Minute), nil,
		*g.sdn.Networks(), bf, services.NewNoOpBlockCompressorStorage(), false, nil)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, 1, nil, big.NewInt(network.EthMainnetChainID))
	txHash := ethTx.Hash().String()
	txHash = txHash[2:]
	assert.Equal(t, false, g.pendingTxs.Exists(txHash))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS, relayConn)
	assert.Equal(t, true, g.pendingTxs.Exists(txHash))

	// Bloom filter is adding asynchronously, so wait a bit
	time.Sleep(time.Millisecond)

	// create empty TxStore to make sure transaction is ignored due to bloom_filter
	g.TxStore = services.NewEthTxStore(g.clock, 30*time.Minute, 10*time.Minute,
		services.NewEmptyShortIDAssigner(), services.NewHashHistory("seenTxs", 30*time.Minute), nil,
		*g.sdn.Networks(), bf, services.NewNoOpBlockCompressorStorage(), false, nil)

	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertNoTransactionSentToRelay(t, mockTLS)

	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly received txs when tx was from only blockchain peer")
	default:
	}
}

func TestGateway_HandleTransactionFromBlockchain(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, 1, nil, big.NewInt(network.EthMainnetChainID))
	txHash := ethTx.Hash().String()
	txHash = txHash[2:]
	assert.Equal(t, false, g.pendingTxs.Exists(txHash))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS, relayConn)
	assert.Equal(t, true, g.pendingTxs.Exists(txHash))

	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly received txs when tx was from only blockchain peer")
	default:
	}
}

func TestGateway_HandleTransactionFromInboundBlockchain(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, 1, nil, big.NewInt(network.EthMainnetChainID))
	txHash := ethTx.Hash().String()
	txHash = txHash[2:]
	g.blockchainPeers[0].Dynamic = true
	assert.Equal(t, false, g.pendingTxs.Exists(txHash))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS, relayConn)
	assert.Equal(t, false, g.pendingTxs.Exists(txHash))

	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly received txs when tx was from only blockchain peer")
	default:
	}
}

func TestGateway_HandleTransactionFromBlockchain_MultiNode(t *testing.T) {
	bridge, g := setup(t, 2)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, 1, nil, big.NewInt(network.EthMainnetChainID))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS, relayConn)

	bdnTxs := <-bridge.ReceiveBDNTransactions()
	assert.Equal(t, 1, len(bdnTxs.Transactions))
	assert.Equal(t, g.blockchainPeers[0], bdnTxs.PeerEndpoint)

	bdnTx := bdnTxs.Transactions[0]
	assert.Equal(t, ethTx.Hash().Bytes(), bdnTx.Hash().Bytes())
}

func TestGateway_HandleTransactionFromBlockchain_TwoRelays(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS1, relayConn1 := addRelayConn(g)
	mockTLS2, relayConn2 := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, 1, nil, big.NewInt(network.EthMainnetChainID))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])

	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS1, relayConn1)
	assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS2, relayConn2)
}

func TestGateway_HandleTransactionFromBlockchain_BurstLimit(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	mockClock := &clock.MockClock{}
	g.accountID = "foobar"
	g.burstLimiter = services.NewAccountBurstLimiter(mockClock)
	limit := sdnmessage.BDNServiceLimit(50)

	account := mockAccountBurstRateLimit(g, limit)
	g.burstLimiter.Register(account)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	for i := uint64(1); i <= uint64(limit); i++ {
		ethTx, ethTxBytes := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, i, nil, big.NewInt(network.EthMainnetChainID))
		processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
		assertTransactionSentToRelay(t, ethTx, ethTxBytes, mockTLS, relayConn)
	}

	ethTx, _ := bxmock.NewSignedEthTxBytes(ethtypes.DynamicFeeTxType, uint64(limit+1), nil, big.NewInt(network.EthMainnetChainID))
	processEthTxOnBridge(t, bridge, ethTx, g.blockchainPeers[0])
	assertNoTransactionSentToRelay(t, mockTLS)

	countLimitUnpaid := g.bdnStats.BurstLimitedTransactionsUnpaid()
	assert.Equal(t, countLimitUnpaid, uint16(1))
	countLimitPaid := g.bdnStats.BurstLimitedTransactionsPaid()
	assert.Equal(t, countLimitPaid, uint16(0))
}

func TestGateway_HandleTransactionFromRPC_BurstLimitPaid(t *testing.T) {
	_, g := setup(t, 1)

	mockClock := &clock.MockClock{}
	g.accountID = "foobar"
	g.burstLimiter = services.NewAccountBurstLimiter(mockClock)
	limit := sdnmessage.BDNServiceLimit(50)

	account := mockAccountBurstRateLimit(g, limit)
	g.burstLimiter.Register(account)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	for i := uint64(1); i <= uint64(limit); i++ {
		_, txMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, i, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
		txMessage.SetFlags(types.TFPaidTx)
		err := g.HandleMsg(txMessage, connections.NewRPCConn(account.AccountID, "", networkNum, bxtypes.Websocket), connections.RunForeground)
		assert.NoError(t, err)
	}

	_, txMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, uint64(limit+1), nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	txMessage.SetFlags(types.TFPaidTx)
	err := g.HandleMsg(txMessage, connections.NewRPCConn(account.AccountID, "", networkNum, bxtypes.Websocket), connections.RunForeground)
	assert.NoError(t, err)
	test.WaitUntilTrueOrFail(t, func() bool {
		return g.bdnStats.BurstLimitedTransactionsPaid() == uint16(1)
	})
}

func TestGateway_HandleTransactionFromRPC_BurstLimitUnpaid(t *testing.T) {
	_, g := setup(t, 1)

	mockClock := &clock.MockClock{}
	g.accountID = "foobar"
	g.burstLimiter = services.NewAccountBurstLimiter(mockClock)
	limit := sdnmessage.BDNServiceLimit(50)

	account := mockAccountBurstRateLimit(g, limit)
	g.burstLimiter.Register(account)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	for i := uint64(1); i <= uint64(limit); i++ {
		_, txMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, i, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
		txMessage.SetFlags(types.TFDeliverToNode)
		err := g.HandleMsg(txMessage, connections.NewRPCConn(account.AccountID, "", networkNum, bxtypes.Websocket), connections.RunForeground)
		assert.NoError(t, err)
	}

	for i := uint64(1); i <= uint64(5); i++ {
		_, txMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, uint64(limit)+i, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
		txMessage.SetFlags(types.TFDeliverToNode)
		err := g.HandleMsg(txMessage, connections.NewRPCConn(account.AccountID, "", networkNum, bxtypes.Websocket), connections.RunForeground)
		assert.NoError(t, err)
	}
	test.WaitUntilTrueOrFail(t, func() bool {
		return g.bdnStats.BurstLimitedTransactionsUnpaid() == uint16(5)
	})
}

func TestGateway_HandleBlockConfirmationFromBackend(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, _ := addRelayConn(g)
	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	g.BxConfig.SendConfirmation = true

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, err := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	assert.NoError(t, err)

	bridge.SendConfirmedBlockToGateway(bxBlock, types.NodeEndpoint{IP: "1.1.1.1", Port: 1800})

	_, err = mockTLS.MockAdvanceSent()
	assert.NoError(t, err)
}

func TestGateway_HandleNoActiveBlockchainPeers(t *testing.T) {
	t.Run("no limit", func(t *testing.T) {
		bridge, g := setup(t, 0)
		sdn := mock.NewMockSDNHTTP(gomock.NewController(t))
		sdn.EXPECT().AccountModel().Return(sdnmessage.Account{
			MinAllowedNodes: sdnmessage.BDNMinAllowedNodesService{
				BDNQuotaService: sdnmessage.BDNQuotaService{
					MsgQuota: sdnmessage.BDNService{
						Limit: 0,
					},
				},
			},
		}).Times(1)
		g.sdn = sdn

		ctx, cancel := context.WithCancel(context.Background())
		errC := make(chan error, 1)

		go func() {
			errC <- g.handleBridgeMessages(ctx)
		}()

		timeout := time.After(time.Millisecond * 10)

	loop:
		for {
			select {
			case <-timeout:
				t.Fatal("timeout waiting for no active blockchain peers alert to be handled")
				return
			default:
				err := bridge.SendNoActiveBlockchainPeersAlert()
				if err != nil {
					time.Sleep(time.Millisecond)
					continue
				}
				break loop
			}
		}

		cancel()

		timeout = time.After(time.Millisecond * 10)

		select {
		case err := <-errC:
			require.NoError(t, err)
		case <-timeout:
			t.Fatal("timeout waiting for no active blockchain peers alert to be handled")
		}
	})

	t.Run("with limit", func(t *testing.T) {
		bridge, g := setup(t, 0)
		sdn := mock.NewMockSDNHTTP(gomock.NewController(t))
		sdn.EXPECT().AccountModel().Return(sdnmessage.Account{
			MinAllowedNodes: sdnmessage.BDNMinAllowedNodesService{
				BDNQuotaService: sdnmessage.BDNQuotaService{
					MsgQuota: sdnmessage.BDNService{
						Limit: 1,
					},
				},
			},
		}).Times(1)
		g.sdn = sdn

		errC := make(chan error, 1)

		go func() {
			errC <- g.handleBridgeMessages(context.Background())
		}()

		timeout := time.After(time.Millisecond * 10)

	loop:
		for {
			select {
			case <-timeout:
				t.Fatal("timeout waiting for no active blockchain peers alert to be handled")
				return
			default:
				err := bridge.SendNoActiveBlockchainPeersAlert()
				if err != nil {
					time.Sleep(time.Millisecond)
					continue
				}
				break loop
			}
		}

		timeout = time.After(time.Millisecond * 10)

		select {
		case err := <-errC:
			require.ErrorIs(t, err, errNoBlockchainNodeConnection)
		case <-timeout:
			t.Fatal("timeout waiting for no active blockchain peers alert to be handled")
		}
	})
}

func TestGateway_HandleTransactionHashesFromBlockchain(t *testing.T) {
	bridge, g := setup(t, 1)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	peerID := "go-ethereum-1"
	hashes := []types.SHA256Hash{
		types.GenerateSHA256Hash(),
		types.GenerateSHA256Hash(),
		types.GenerateSHA256Hash(),
		types.GenerateSHA256Hash(),
	}

	// hash 0 should be skipped since no content available
	g.TxStore.Add(hashes[0], types.TxContent{}, 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)
	g.TxStore.Add(hashes[1], types.TxContent{1, 2, 3}, types.ShortIDEmpty, networkNum, false, 0, time.Now(), 0, types.EmptySender)

	err := bridge.AnnounceTransactionHashes(peerID, hashes, types.NodeEndpoint{})
	assert.NoError(t, err)

	request := <-bridge.ReceiveTransactionHashesRequest()

	assert.Equal(t, len(hashes)-2, len(request.Hashes))
	assert.Equal(t, hashes[2], request.Hashes[0])
	assert.Equal(t, hashes[3], request.Hashes[1])

	assert.Equal(t, peerID, request.PeerID)
}

func TestGateway_HandleTransactionFromRPC(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	ethTx, txMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 1, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	txMessage.SetFlags(types.TFDeliverToNode)

	err := g.HandleMsg(txMessage, connections.NewRPCConn("", "", networkNum, bxtypes.Websocket), connections.RunForeground)
	assert.NoError(t, err)

	// transaction should be broadcast both to blockchain node and BDN
	txsSentToBlockchain := <-bridge.ReceiveBDNTransactions()
	assert.Equal(t, 1, len(txsSentToBlockchain.Transactions))
	txSentToBlockchain := txsSentToBlockchain.Transactions[0]

	msgBytes, err := mockTLS.MockAdvanceSent()
	assert.NoError(t, err)

	var txSentToBDN bxmessage.Tx
	err = txSentToBDN.Unpack(msgBytes, relayConn.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethTx.Hash().Bytes(), txSentToBDN.Hash().Bytes())
	assert.Equal(t, txSentToBlockchain.Hash(), txSentToBDN.Hash())
}

func TestGateway_HandleTransactionFromRelay(t *testing.T) {
	bridge, g := setup(t, 1)
	_, relayConn1 := addRelayConn(g)
	mockTLS2, _ := addRelayConn(g)

	deliveredEthTx, deliveredTxMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 1, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	deliveredTxMessage.SetFlags(types.TFDeliverToNode)

	err := g.HandleMsg(deliveredTxMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoTransactionSentToRelay(t, mockTLS2)

	bdnTxs := <-bridge.ReceiveBDNTransactions()
	assert.Equal(t, 1, len(bdnTxs.Transactions))
	assert.Equal(t, types.NodeEndpoint{IP: relayConn1.GetPeerIP(), Port: int(relayConn1.GetPeerPort())}, bdnTxs.PeerEndpoint)

	bdnTx := bdnTxs.Transactions[0]
	assert.Equal(t, deliveredEthTx.Hash().Bytes(), bdnTx.Hash().Bytes())

	_, undeliveredTxMessage := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 1, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))

	err = g.HandleMsg(undeliveredTxMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)

	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly received txs when TFDeliverToNode not set")
	default:
	}
}

func TestGateway_DisconnectFromRelay(t *testing.T) {
	_, g := setup(t, 1)
	_, relayConn1 := addRelayConn(g)
	assert.Equal(t, g.Connections[0].GetPeerIP(), relayConn1.GetPeerIP())
	err := g.disconnectRelay(relayConn1.GetPeerIP())
	assert.NoError(t, err)
	assert.Equal(t, len(g.Connections), 0)
}

func TestGateway_ReprocessTransactionFromRelay(t *testing.T) {
	bridge, g := setup(t, 1)
	_, relayConn1 := addRelayConn(g)
	mockTLS2, _ := addRelayConn(g)

	// send new tx
	ethTx, ethTxMsg := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 1, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	resentTxMessage := ethTxMsg.Clone()
	err := g.HandleMsg(ethTxMsg, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoTransactionSentToRelay(t, mockTLS2)

	hash, _ := types.NewSHA256HashFromString(ethTx.Hash().String())
	_, exists := g.TxStore.Get(hash)
	assert.True(t, exists)

	// reprocess resent tx
	resentTxMessage.SetFlags(types.TFDeliverToNode)
	err = g.HandleMsg(resentTxMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)

	bdnTxs := <-bridge.ReceiveBDNTransactions()
	assert.Equal(t, 1, len(bdnTxs.Transactions))
	assert.Equal(t, types.NodeEndpoint{IP: relayConn1.GetPeerIP(), Port: int(relayConn1.GetPeerPort())}, bdnTxs.PeerEndpoint)

	bdnTx := bdnTxs.Transactions[0]
	assert.Equal(t, ethTx.Hash().Bytes(), bdnTx.Hash().Bytes())

	// only reprocess once
	resentTxMessage = ethTxMsg.Clone()
	err = g.HandleMsg(resentTxMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly reprocessed tx more than once")
	default:
	}
}

func TestGateway_HandleTransactionFromRelayBlocksOnly(t *testing.T) {
	bridge, g := setup(t, 1)
	_, relayConn := addRelayConn(g)
	g.BxConfig.BlocksOnly = true

	_, freeTx := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 1, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	freeTx.SetFlags(types.TFDeliverToNode)

	_, paidTx := bxmock.NewSignedEthTxMessage(ethtypes.LegacyTxType, 2, nil, networkNum, 0, big.NewInt(network.EthMainnetChainID))
	paidTx.SetFlags(types.TFPaidTx | types.TFDeliverToNode)

	err := g.HandleMsg(paidTx, relayConn, connections.RunForeground)
	assert.NoError(t, err)

	select {
	case <-bridge.ReceiveBDNTransactions():
		assert.Fail(t, "unexpectedly received txs when --blocks-only set")
	default:
	}
}

func TestGateway_HandleBlockFromBlockchain(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	g.BxConfig.WebsocketEnabled = true
	s1, _ := g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s2, _ := g.feedManager.Subscribe(bxtypes.TxReceiptsFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s3, _ := g.feedManager.Subscribe(bxtypes.NewBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s4, _ := g.feedManager.Subscribe(bxtypes.OnBlockFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)

	feedChan := subscribeAll(s1.FeedChan, s2.FeedChan, s3.FeedChan, s4.FeedChan)

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, err := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	assert.NoError(t, err)

	// send block over bridge from blockchain connection
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)
	assert.Equal(t, int(ethBlock.Size()), bxBlock.Size())

	msgBytes, err := mockTLS.MockAdvanceSent()
	assert.NoError(t, err)

	// block is broadcast to relays
	var sentBroadcast bxmessage.Broadcast
	err = sentBroadcast.Unpack(msgBytes, relayConn.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethBlock.Hash().Bytes(), sentBroadcast.Hash().Bytes())
	assert.Equal(t, networkNum, sentBroadcast.GetNetworkNum())
	assert.Equal(t, 0, len(sentBroadcast.ShortIDs()))

	// try sending block again
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)

	// times out, nothing sent (already processed)
	msgBytes, err = mockTLS.MockAdvanceSent()
	assert.NotNil(t, err, "unexpected bytes %v", string(msgBytes))

	expectFeedNotificationCount(t, feedChan, 4)
}

func TestGateway_HandleBlockFromInboundBlockchain(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	g.BxConfig.WebsocketEnabled = true
	s1, _ := g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s2, _ := g.feedManager.Subscribe(bxtypes.TxReceiptsFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s3, _ := g.feedManager.Subscribe(bxtypes.OnBlockFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)

	feedChan := subscribeAll(s1.FeedChan, s2.FeedChan, s3.FeedChan)

	blockchainIPEndpoint = types.NodeEndpoint{IP: "127.0.0.1", Port: 8001, Dynamic: true}
	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, err := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	assert.NoError(t, err)

	// send block over bridge from blockchain connection
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)
	assert.Equal(t, int(ethBlock.Size()), bxBlock.Size())

	msgBytes, err := mockTLS.MockAdvanceSent()
	assert.NoError(t, err)

	// block is broadcast to relays
	var sentBroadcast bxmessage.Broadcast
	err = sentBroadcast.Unpack(msgBytes, relayConn.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethBlock.Hash().Bytes(), sentBroadcast.Hash().Bytes())
	assert.Equal(t, networkNum, sentBroadcast.GetNetworkNum())
	assert.Equal(t, 0, len(sentBroadcast.ShortIDs()))

	// try sending block again
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)

	// times out, nothing sent (already processed)
	msgBytes, err = mockTLS.MockAdvanceSent()
	assert.NotNil(t, err, "unexpected bytes %v", string(msgBytes))
	expectFeedNotificationCount(t, feedChan, 3)
}

func TestGateway_HandleBlockFromBlockchain_TwoRelays(t *testing.T) {
	bridge, g := setup(t, 1)
	mockTLS1, relayConn1 := addRelayConn(g)
	mockTLS2, relayConn2 := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, err := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	assert.NoError(t, err)

	// send block over bridge from blockchain connection
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)
	assert.Equal(t, int(ethBlock.Size()), bxBlock.Size())

	msgBytes1, err := mockTLS1.MockAdvanceSent()
	assert.NoError(t, err)
	msgBytes2, err := mockTLS2.MockAdvanceSent()
	assert.NoError(t, err)

	// block is broadcast to relays
	var sentBlock1 bxmessage.Broadcast
	var sentBlock2 bxmessage.Broadcast
	err = sentBlock1.Unpack(msgBytes1, relayConn1.Protocol())
	assert.NoError(t, err)
	err = sentBlock2.Unpack(msgBytes2, relayConn2.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethBlock.Hash().Bytes(), sentBlock1.Hash().Bytes())
	assert.Equal(t, networkNum, sentBlock1.GetNetworkNum())
	assert.Equal(t, 0, len(sentBlock1.ShortIDs()))

	assert.Equal(t, ethBlock.Hash().Bytes(), sentBlock2.Hash().Bytes())
	assert.Equal(t, networkNum, sentBlock2.GetNetworkNum())
	assert.Equal(t, 0, len(sentBlock2.ShortIDs()))

	// try sending block again
	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)

	// times out, nothing sent (already processed)
	msgBytes1, err = mockTLS1.MockAdvanceSent()
	assert.NotNil(t, err, "unexpected bytes %v", string(msgBytes1))
	msgBytes2, err = mockTLS2.MockAdvanceSent()
	assert.NotNil(t, err, "unexpected bytes %v", string(msgBytes2))
}

func TestGateway_HandleBlockFromRelay(t *testing.T) {
	bridge, g := setup(t, 1)
	g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	_, relayConn1 := addRelayConn(g)
	mockTLS2, _ := addRelayConn(g)

	// separate service instance, to avoid already processed errors
	txStore, bp := newBP()

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, _ := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))

	// compress a transaction
	bxTransaction, _ := bridge.TransactionBlockchainToBDN(ethBlock.Transactions()[0])
	txStore.Add(bxTransaction.Hash(), bxTransaction.Content(), 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)
	g.TxStore.Add(bxTransaction.Hash(), bxTransaction.Content(), 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)

	broadcastMessage, _, err := bp.BxBlockToBroadcast(bxBlock, networkNum, g.sdn.MinTxAge())
	assert.NoError(t, err)

	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoBlockSentToRelay(t, mockTLS2)
	time.Sleep(1 * time.Millisecond)

	receivedBxBlock := <-bridge.ReceiveEthBlockFromBDN()
	if receivedBxBlock == nil {
		t.FailNow()
	}
	assert.Equal(t, bxBlock.Hash(), receivedBxBlock.Hash())
	assert.Equal(t, bxBlock.Header, receivedBxBlock.Header)
	assert.Equal(t, bxBlock.Trailer, receivedBxBlock.Trailer)
	assert.True(t, bxBlock.Equals(receivedBxBlock))

	assert.Equal(t, bxBlock.Size(), receivedBxBlock.Size())

	// duplicate, no processing
	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)

	select {
	case <-bridge.ReceiveEthBlockFromBDN():
		assert.Fail(t, "unexpectedly processed block again")
	default:
	}
}

func TestGateway_HandleBeaconBlockFromRelay(t *testing.T) {
	bridge, g := setup(t, 1)
	g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	g.feedManager.Subscribe(bxtypes.TxReceiptsFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	_, relayConn1 := addRelayConn(g)
	mockTLS2, _ := addRelayConn(g)

	// separate service instance, to avoid already processed errors
	txStore, bp := newBP()

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})

	bxBlock, _ := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, ethBlock.Difficulty()))

	// compress a transaction
	bxTransaction, _ := bridge.TransactionBlockchainToBDN(ethBlock.Transactions()[0])
	txStore.Add(bxTransaction.Hash(), bxTransaction.Content(), 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)
	g.TxStore.Add(bxTransaction.Hash(), bxTransaction.Content(), 1, networkNum, false, 0, time.Now(), 0, types.EmptySender)

	broadcastMessage, _, err := bp.BxBlockToBroadcast(bxBlock, networkNum, g.sdn.MinTxAge())
	assert.NoError(t, err)

	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoBlockSentToRelay(t, mockTLS2)
	time.Sleep(1 * time.Millisecond)

	select {
	case receivedBxBlock := <-bridge.ReceiveEthBlockFromBDN():
		if receivedBxBlock == nil {
			t.FailNow()
		}

		assert.Equal(t, bxBlock.Hash(), receivedBxBlock.Hash())
		assert.Equal(t, bxBlock.Header, receivedBxBlock.Header)
		assert.Equal(t, bxBlock.Trailer, receivedBxBlock.Trailer)
		assert.True(t, bxBlock.Equals(receivedBxBlock))
		assert.Equal(t, bxBlock.Size(), receivedBxBlock.Size())
	case <-bridge.ReceiveBeaconBlockFromBDN():
		assert.Fail(t, "unexpectedly processed beacon block")
	default:
		assert.Fail(t, "eth block expected")
	}

	// duplicate, no processing
	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)

	assertNoBlockSentToRelay(t, mockTLS2)
	time.Sleep(1 * time.Millisecond)

	select {
	case <-bridge.ReceiveBeaconBlockFromBDN():
		assert.Fail(t, "unexpectedly processed block again")
	case <-bridge.ReceiveEthBlockFromBDN():
		assert.Fail(t, "unexpectedly processed eth block")
	default:
	}

	// beacon block after eth block is not treated as duplicate
	beaconBlock := bxmock.NewDenebBeaconBlock(t, ethBlock)
	bxBlock, err = bridge.BlockBlockchainToBDN(beacon.NewWrappedReadOnlySignedBeaconBlock(beaconBlock))
	assert.Nil(t, err)

	broadcastMessage, _, err = bp.BxBlockToBroadcast(bxBlock, networkNum, g.sdn.MinTxAge())
	assert.NoError(t, err)

	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoBlockSentToRelay(t, mockTLS2)
	time.Sleep(1 * time.Millisecond)

	select {
	case receivedBxBlock := <-bridge.ReceiveBeaconBlockFromBDN():
		if receivedBxBlock == nil {
			t.FailNow()
		}

		assert.Equal(t, bxBlock.Hash(), receivedBxBlock.Hash())
		assert.Nil(t, bxBlock.Header)
		assert.Equal(t, bxBlock.Trailer, receivedBxBlock.Trailer)
		assert.True(t, bxBlock.Equals(receivedBxBlock))
		assert.Equal(t, bxBlock.Size(), receivedBxBlock.Size())
	case <-bridge.ReceiveEthBlockFromBDN():
		assert.Fail(t, "unexpectedly processed block again")
	default:
		assert.Fail(t, "beacon block expected")
	}

	// on other hand same beacon block is duplicate
	err = g.HandleMsg(broadcastMessage, relayConn1, connections.RunForeground)
	assert.NoError(t, err)
	assertNoBlockSentToRelay(t, mockTLS2)
	time.Sleep(1 * time.Millisecond)

	select {
	case <-bridge.ReceiveEthBlockFromBDN():
		assert.Fail(t, "unexpectedly processed eth block")
	case <-bridge.ReceiveBeaconBlockFromBDN():
		assert.Fail(t, "unexpectedly processed beacon block")
	default:
	}
}

func TestGateway_ValidateHeightBDNBlocksWithNode(t *testing.T) {
	bridge, g := setup(t, 1)
	s1, _ := g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s2, _ := g.feedManager.Subscribe(bxtypes.TxReceiptsFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s3, _ := g.feedManager.Subscribe(bxtypes.OnBlockFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s4, _ := g.feedManager.Subscribe(bxtypes.NewBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)

	feedManagerChan := subscribeAll(s1.FeedChan, s2.FeedChan, s3.FeedChan, s4.FeedChan)

	g.BxConfig.WebsocketEnabled = true

	// block from node
	heightFromNode := 10
	expectFeedNotification(t, bridge, feedManagerChan, g, false, heightFromNode, heightFromNode, 0)

	// skip 1st too far ahead block from BDN
	tooFarAheadHeight := heightFromNode + bxgateway.BDNBlocksMaxBlocksAway + 1
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight, heightFromNode, 1)

	// skip 2nd too far ahead block from BDN
	offset := 5
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, heightFromNode, 2)

	// skip 3rd too far ahead block from BDN
	offset++
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, heightFromNode, 3)

	// should publish block from BDN after 3 skipped, clear best height, clear skip count
	offset++
	expectFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, 0, 0)

	// block from node - set bestBlockHeight
	offset++
	bestBlockHeight := tooFarAheadHeight + offset
	expectFeedNotification(t, bridge, feedManagerChan, g, false, tooFarAheadHeight+offset, bestBlockHeight, 0)

	// skip 1st too far ahead block from BDN
	tooFarAheadHeight = tooFarAheadHeight + offset + bxgateway.BDNBlocksMaxBlocksAway + 1
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight, bestBlockHeight, 1)

	// skip 2nd too far ahead block from BDN
	offset = 1
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, bestBlockHeight, 2)

	// skip 3rd too far block from BDN
	offset++
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, bestBlockHeight, 3)

	// old block from BDN - skip
	tooOldHeight := bestBlockHeight - bxgateway.BDNBlocksMaxBlocksAway - 1
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooOldHeight, bestBlockHeight, 3)

	// publish 4th too far ahead block, clear best height and skipped block count
	offset++
	expectFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, 0, 0)

	// block from node - set bestBlockHeight
	expectFeedNotification(t, bridge, feedManagerChan, g, false, bestBlockHeight+1, bestBlockHeight+1, 0)

	// skip 1st too far ahead block from BDN
	offset++
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarAheadHeight+offset, bestBlockHeight+1, 1)

	// block from node - set bestBlockHeight and clear skipped block count
	expectFeedNotification(t, bridge, feedManagerChan, g, false, bestBlockHeight+2, bestBlockHeight+2, 0)
}

func TestGateway_ValidateHeightBDNBlocksWithoutNode(t *testing.T) {
	bridge, g := setup(t, 1)
	s1, _ := g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s2, _ := g.feedManager.Subscribe(bxtypes.TxReceiptsFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s3, _ := g.feedManager.Subscribe(bxtypes.OnBlockFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)

	feedManagerChan := subscribeAll(s1.FeedChan, s2.FeedChan, s3.FeedChan)

	g.BxConfig.WebsocketEnabled = true
	g.blockchainPeers = []types.NodeEndpoint{}

	// first block from BDN (no blockchain node)
	heightFromNode := 10
	expectFeedNotification(t, bridge, feedManagerChan, g, true, heightFromNode, heightFromNode, 0)

	// skip 1st too far block from BDN
	tooFarHeight := heightFromNode + bxgateway.BDNBlocksMaxBlocksAway + 1
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarHeight, heightFromNode, 1)

	// skip 2nd too far block from BDN
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarHeight+5, heightFromNode, 2)

	// skip 3rd too far block from BDN
	expectNoFeedNotification(t, bridge, feedManagerChan, g, true, tooFarHeight+6, heightFromNode, 3)

	// should publish block from BDN after 3 skipped, reset best height, clear skip count
	expectFeedNotification(t, bridge, feedManagerChan, g, true, tooFarHeight+7, tooFarHeight+7, 0)
}

func TestGateway_TestNoTxReceiptsWithoutSubscription(t *testing.T) {
	// The test checks that there is no TxReceipts feed notification when there is no corresponding subscription
	bridge, g := setup(t, 1)
	s1, _ := g.feedManager.Subscribe(bxtypes.BDNBlocksFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)
	s2, _ := g.feedManager.Subscribe(bxtypes.OnBlockFeed, bxtypes.WebSocketFeed, nil, types.ClientInfo{}, types.ReqOptions{}, false)

	feedManagerChan := subscribeAll(s1.FeedChan, s2.FeedChan)

	g.BxConfig.WebsocketEnabled = true
	g.blockchainPeers = []types.NodeEndpoint{}

	ethBlock := bxmock.NewEthBlock(uint64(10), common.Hash{})
	bxBlock, _ := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	err := g.publishBlock(bxBlock, nil, nil, false)
	assert.NoError(t, err)

	expectedNotifications := map[bxtypes.FeedType]struct{}{
		bxtypes.BDNBlocksFeed: {},
		bxtypes.OnBlockFeed:   {},
	}

	// TxReceipts and OnBlock runs in goroutine
	ticker := time.NewTicker(3 * time.Second)

	// It is neccessary to have FailNow to not wait until timeout when something goes wrong
	for len(expectedNotifications) > 0 {
		select {
		case notification := <-feedManagerChan:
			if _, ok := expectedNotifications[notification.NotificationType()]; ok {
				delete(expectedNotifications, notification.NotificationType())
				continue
			}
			assert.FailNowf(t, "not expected feed notification", string(notification.NotificationType()))
		case <-ticker.C:
			assert.FailNowf(t, "did not receive expected feed notifications", fmt.Sprintf("%v", expectedNotifications))
		}
	}
}

func TestGateway_Status(t *testing.T) {
	port := test.NextTestPort()
	bridge, g := setup(t, 1)
	g.BxConfig.GRPC.Port = port
	accService := account.NewNoOpService()
	g.clientHandler = servers.NewClientHandler(&g.Bx, g.BxConfig, g, g.sdn, accService, g.bridge,
		g.blockchainPeers, services.NewNoOpSubscriptionServices(), g.wsManager, g.bdnStats,
		g.timeStarted, g.gatewayPublicKey, g.feedManager, g.stats, g.TxStore,
		false, "", "", nil,
	)

	go g.clientHandler.ManageServers(context.Background(), g.BxConfig.ManageWSServer)
	defer g.clientHandler.Stop()

	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	ethBlock := bxmock.NewEthBlock(10, common.Hash{})
	bxBlock, err := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	assert.NoError(t, err)

	err = bridge.SendBlockToBDN(bxBlock, blockchainIPEndpoint)
	assert.NoError(t, err)
	assert.Equal(t, int(ethBlock.Size()), bxBlock.Size())

	msgBytes, err := mockTLS.MockAdvanceSent()
	assert.NoError(t, err)

	var sentBroadcast bxmessage.Broadcast
	err = sentBroadcast.Unpack(msgBytes, relayConn.Protocol())
	assert.NoError(t, err)

	assert.Equal(t, ethBlock.Hash().Bytes(), sentBroadcast.Hash().Bytes())
	assert.Equal(t, networkNum, sentBroadcast.GetNetworkNum())
	assert.Equal(t, 0, len(sentBroadcast.ShortIDs()))

	g.timeStarted = time.Now()

	timeNodeConnected := time.Now().Format(time.RFC3339)
	endpoints, stats := createPeerData(timeNodeConnected)
	for _, endpoint := range endpoints {
		g.bdnStats.SetNodeStats(endpoint.IPPort(), stats[endpoint.IPPort()])
	}
	bxStatus := blockchain.BxStatus{Endpoints: endpoints}
	err = g.bridge.SubscribeStatus(false).SendBlockchainStatusResponse(bxStatus)
	assert.NoError(t, err)

	clientConfig := config.NewGRPC("127.0.0.1", port, "", "")
	statusResp, err := rpc.GatewayCall(clientConfig, func(ctx context.Context, client pb.GatewayClient) (interface{}, error) {
		return client.Status(context.Background(), &pb.StatusRequest{})
	})
	require.NoError(t, err)
	rsp, ok := statusResp.(*pb.StatusResponse)
	require.True(t, ok)
	require.NotNil(t, rsp)
	require.Equal(t, string(g.sdn.NodeModel().AccountID), rsp.GetAccountInfo().GetAccountId())
	require.Equal(t, rsp.GatewayInfo.IpAddress, "172.0.0.1")
	require.Empty(t, rsp.GatewayInfo.StartupParams, "diagnostics must not expose raw startup arguments")

	for _, endpoint := range endpoints {
		var (
			expected = stats[endpoint.IPPort()]
			nodeInfo = rsp.Nodes[ipport(endpoint.IP, endpoint.Port)]
		)

		require.NotNil(t, expected)
		require.NotNil(t, nodeInfo)
		require.NotNil(t, nodeInfo.NodePerformance)
		require.Equal(t, nodeInfo.ConnectedAt, timeNodeConnected)

		actual := nodeInfo.NodePerformance

		require.Equal(t, uint32(expected.NewBlocksReceivedFromBlockchainNode), actual.NewBlocksReceivedFromBlockchainNode)
		require.Equal(t, uint32(expected.NewBlocksReceivedFromBdn), actual.NewBlocksReceivedFromBdn)
		require.Equal(t, expected.NewBlocksSeen, actual.NewBlocksSeen)
		require.Equal(t, expected.NewBlockMessagesFromBlockchainNode, actual.NewBlockMessagesFromBlockchainNode)
		require.Equal(t, expected.NewBlockAnnouncementsFromBlockchainNode, actual.NewBlockAnnouncementsFromBlockchainNode)
		require.Equal(t, expected.NewTxReceivedFromBlockchainNode, actual.NewTxReceivedFromBlockchainNode)
		require.Equal(t, expected.NewTxReceivedFromBdn, actual.NewTxReceivedFromBdn)
		require.Equal(t, expected.TxSentToNode, actual.TxSentToNode)
		require.Equal(t, expected.DuplicateTxFromNode, actual.DuplicateTxFromNode)
		require.Equal(t, expected.Dynamic, nodeInfo.Dynamic)
		require.Equal(t, expected.IsConnected, nodeInfo.IsConnected)
	}
}

func TestGateway_ConnectionStatus(t *testing.T) {
	_, g := setup(t, 1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		for blockchainConnectionStatus := range g.bridge.ReceiveBlockchainConnectionStatus() {
			g.bdnStats.SetBlockchainConnectionStatus(blockchainConnectionStatus)
			wg.Done()
		}
	}()

	g.timeStarted = time.Now()

	err := g.bridge.SendBlockchainConnectionStatus(blockchain.ConnectionStatus{IsConnected: true, PeerEndpoint: types.NodeEndpoint{IP: "123.45.6.78", Port: 1234}})
	assert.NoError(t, err)
	wg.Wait()
	require.True(t, g.bdnStats.NodeStats()["123.45.6.78 1234"].IsConnected)
}


func createPeerData(timeNodeConnected string) ([]*types.NodeEndpoint, map[string]*bxmessage.BdnPerformanceStatsData) {
	endpoints := []*types.NodeEndpoint{
		{
			IP:          "192.168.10.20",
			Port:        30303,
			PublicKey:   "pubkey1",
			Dynamic:     true,
			ConnectedAt: timeNodeConnected,
		},
		{
			IP:          "192.168.10.21",
			Port:        30304,
			PublicKey:   "pubkey2",
			Dynamic:     false,
			ConnectedAt: timeNodeConnected,
		},
		{
			IP:          "192.168.10.22",
			Port:        30305,
			PublicKey:   "pubkey3",
			Dynamic:     true,
			ConnectedAt: timeNodeConnected,
		},
	}

	stats := map[string]*bxmessage.BdnPerformanceStatsData{
		endpoints[0].IPPort(): {
			NewBlocksReceivedFromBlockchainNode:     20,
			NewBlocksReceivedFromBdn:                30,
			NewBlocksSeen:                           10,
			NewBlockMessagesFromBlockchainNode:      10,
			NewBlockAnnouncementsFromBlockchainNode: 20,
			NewTxReceivedFromBlockchainNode:         40,
			NewTxReceivedFromBdn:                    50,
			TxSentToNode:                            100,
			DuplicateTxFromNode:                     50,
			Dynamic:                                 true,
		},
		endpoints[1].IPPort(): {
			NewBlocksReceivedFromBlockchainNode:     21,
			NewBlocksReceivedFromBdn:                31,
			NewBlocksSeen:                           11,
			NewBlockMessagesFromBlockchainNode:      11,
			NewBlockAnnouncementsFromBlockchainNode: 21,
			NewTxReceivedFromBlockchainNode:         41,
			NewTxReceivedFromBdn:                    51,
			TxSentToNode:                            101,
			DuplicateTxFromNode:                     51,
			Dynamic:                                 false,
		},
		endpoints[2].IPPort(): {
			NewBlocksReceivedFromBlockchainNode:     22,
			NewBlocksReceivedFromBdn:                32,
			NewBlocksSeen:                           12,
			NewBlockMessagesFromBlockchainNode:      12,
			NewBlockAnnouncementsFromBlockchainNode: 22,
			NewTxReceivedFromBlockchainNode:         42,
			NewTxReceivedFromBdn:                    52,
			TxSentToNode:                            102,
			DuplicateTxFromNode:                     52,
			Dynamic:                                 true,
		},
	}

	return endpoints, stats
}

func TestGateway_SendStatsOnInterval(t *testing.T) {
	_, g := setup(t, 1)
	done := make(chan bool)
	go func() {
		g.sendStats()
		done <- true
	}()

	select {
	case <-done:
		// sendStats returned successfully
	case <-time.After(5 * time.Second):
		t.Fatal("sendStats did not return within the expected time")
	}
}

func TestValidatorsList(t *testing.T) {
	t.Run("with turn length", func(t *testing.T) {
		// |---Extra Vanity---|---Validators Number and Validators Bytes---|---Turn Length---|---Empty---|---Extra Seal---|
		extraData := "0xd983010209846765746889676f312e31392e3131856c696e75780000a6bf97c1152465176c461afb316ebc773c61faee85a6515daa8a923564c6ffd37fb2fe9f118ef88092e8762c7addb526ab7eb1e772baef85181f892c731be0c1891a50e6b06262c816295e26495cef6f69dfa69911d9d8e4f3bbadb89b977cf58294f7239d515e15b24cfeb82494056cf691eaf729b165f32c9757c429dba5051155903067e56ebe3698678e912d4c407bbe49438ed859fe965b140dcf1aab71a993c1f7f6929d1fe2a17b4e14614ef9fc5bdc713d6631d675403fbeefac55611bf612700b1b65f4744861b80b0f7d6ab03f349bbafec1551819b8be1efea2fc46ca749aa184248a459464eec1a21e7fc7b71a053d9644e9bb8da4853b8f872cd7c1d6b324bf1922829830646ceadfb658d3de009a61dd481a114a2e761c554b641742c973867899d300000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000069c77a677c40c7fbea129d4b171a39b7a8ddabfab2317f59d86abfaf690850223d90e9e7593d91a29331dfc2f84d5adecc75fc39ecab4632c1b4400a3dd1e1298835bcca70f657164e5b75689b64b7fd1fa275f334f28e1896a26afa1295da81418593bd12814463d9f6e45c36a0e47eb4cd3e5b6af29c41e2a3a5636430155a466e216585af3ba772b61c6014342d914470ec7ac2975be345796c2b81db0422a5fd08e40db1fc2368d2245e4b18b1d0b85c921aaaafd2e341760e29fc613edd39f71254614e2055c3287a517ae2f5b9e386cd1b50a4550696d957cb4900f03ab84f83ff2df44193496793b847f64e9d6db1b3953682bb95edd096eb1e69bbd357c200992ca78050d0cbe180cfaa018e8b6c8fd93d6f4cea42bbb345dbc6f0dfdb5bec73a8a257074e82b881cfa06ef3eb4efeca060c2531359abd0eab8af1e3edfa2025fca464ac9c3fd123f6c24a0d78869485a6f79b60359f141df90a0c745125b131caaffd12000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000b218c5d6af1f979ac42bc68d98a5a0d796c6ab01000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000b4dd66d7c2c7e57f628210187192fb89d4b99dd4000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000be807dddb074639cd9fa61b47676c064fc50d62cb1f2c71577def3144fabeb75a8a1c8cb5b51d1d1b4a05eec67988b8685008baa17459ec425dbaebc852f496dc92196cdcc8e6d00c17eb431350c6c50d8b8f05176b90b11b3a3d4feb825ae9702711566df5dbf38e82add4dd1b573b95d2466fa6501ccb81e9d26a352b96150ccbf7b697fd0a419d1d6bf74282782b0b3eb1413c901d6ecf02e8e28000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000e2d3a739effcd3a99387d015e260eefac72ebea1956c470ddff48cb49300200b5f83497f3a3ccb3aeb83c5edd9818569038e61d197184f4aa6939ea5e9911e3e98ac6d21e9ae3261a475a27bb1028f140bc2a7c843318afd000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ea0a6e3c511bbd10f4519ece37dc24887e11b55db2d4c6283c44a1c7bd503aaba7666e9f0c830e0ff016c1c750a5e48757a713d0836b1cabfd5c281b1de3b77d1c192183ee226379db83cffc681495730c11fdde79ba4c0c000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ef0274e31810c9df02f98fafde0f841f4e66a1cd00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000004e99f701bb14cb7dfb68b90bd3e6d1ca656964630de71beffc7f33f7f08ec99d336ec51ad9fad0ac84ae77ca2e8ad9512acc56e0d7c93f3c2ce7de1b69149a5a400"

		data, err := hexutil.Decode(extraData)
		require.NoError(t, err)

		validatorList, err := bscExtractValidatorListFromBlock(data)
		require.NoError(t, err)

		require.Equal(t, 21, len(validatorList.Validators))
		require.Equal(t, uint8(4), validatorList.TurnLength)
	})

	t.Run("without turn length", func(t *testing.T) {
		// |---Extra Vanity---|---Validators Number and Validators Bytes---|---Empty---|---Extra Seal---|
		extraData := "0xd983010209846765746889676f312e31392e3131856c696e75780000a6bf97c1152465176c461afb316ebc773c61faee85a6515daa8a923564c6ffd37fb2fe9f118ef88092e8762c7addb526ab7eb1e772baef85181f892c731be0c1891a50e6b06262c816295e26495cef6f69dfa69911d9d8e4f3bbadb89b977cf58294f7239d515e15b24cfeb82494056cf691eaf729b165f32c9757c429dba5051155903067e56ebe3698678e912d4c407bbe49438ed859fe965b140dcf1aab71a993c1f7f6929d1fe2a17b4e14614ef9fc5bdc713d6631d675403fbeefac55611bf612700b1b65f4744861b80b0f7d6ab03f349bbafec1551819b8be1efea2fc46ca749aa184248a459464eec1a21e7fc7b71a053d9644e9bb8da4853b8f872cd7c1d6b324bf1922829830646ceadfb658d3de009a61dd481a114a2e761c554b641742c973867899d300000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000069c77a677c40c7fbea129d4b171a39b7a8ddabfab2317f59d86abfaf690850223d90e9e7593d91a29331dfc2f84d5adecc75fc39ecab4632c1b4400a3dd1e1298835bcca70f657164e5b75689b64b7fd1fa275f334f28e1896a26afa1295da81418593bd12814463d9f6e45c36a0e47eb4cd3e5b6af29c41e2a3a5636430155a466e216585af3ba772b61c6014342d914470ec7ac2975be345796c2b81db0422a5fd08e40db1fc2368d2245e4b18b1d0b85c921aaaafd2e341760e29fc613edd39f71254614e2055c3287a517ae2f5b9e386cd1b50a4550696d957cb4900f03ab84f83ff2df44193496793b847f64e9d6db1b3953682bb95edd096eb1e69bbd357c200992ca78050d0cbe180cfaa018e8b6c8fd93d6f4cea42bbb345dbc6f0dfdb5bec73a8a257074e82b881cfa06ef3eb4efeca060c2531359abd0eab8af1e3edfa2025fca464ac9c3fd123f6c24a0d78869485a6f79b60359f141df90a0c745125b131caaffd12000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000b218c5d6af1f979ac42bc68d98a5a0d796c6ab01000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000b4dd66d7c2c7e57f628210187192fb89d4b99dd4000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000be807dddb074639cd9fa61b47676c064fc50d62cb1f2c71577def3144fabeb75a8a1c8cb5b51d1d1b4a05eec67988b8685008baa17459ec425dbaebc852f496dc92196cdcc8e6d00c17eb431350c6c50d8b8f05176b90b11b3a3d4feb825ae9702711566df5dbf38e82add4dd1b573b95d2466fa6501ccb81e9d26a352b96150ccbf7b697fd0a419d1d6bf74282782b0b3eb1413c901d6ecf02e8e28000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000e2d3a739effcd3a99387d015e260eefac72ebea1956c470ddff48cb49300200b5f83497f3a3ccb3aeb83c5edd9818569038e61d197184f4aa6939ea5e9911e3e98ac6d21e9ae3261a475a27bb1028f140bc2a7c843318afd000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ea0a6e3c511bbd10f4519ece37dc24887e11b55db2d4c6283c44a1c7bd503aaba7666e9f0c830e0ff016c1c750a5e48757a713d0836b1cabfd5c281b1de3b77d1c192183ee226379db83cffc681495730c11fdde79ba4c0c000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ef0274e31810c9df02f98fafde0f841f4e66a1cd000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000e99f701bb14cb7dfb68b90bd3e6d1ca656964630de71beffc7f33f7f08ec99d336ec51ad9fad0ac84ae77ca2e8ad9512acc56e0d7c93f3c2ce7de1b69149a5a400"

		data, err := hexutil.Decode(extraData)
		require.NoError(t, err)

		validatorList, err := bscExtractValidatorListFromBlock(data)
		require.NoError(t, err)

		require.Equal(t, 21, len(validatorList.Validators))
		require.Equal(t, uint8(1), validatorList.TurnLength)
	})
}

func expectNoFeedNotification(t *testing.T, bridge blockchain.Bridge, feedsChan <-chan types.Notification, g *gateway, isBDNBlock bool, blockHeight int, expectedBestBlockHeight int, expectedSkipBlockCount int) {
	ethBlock := bxmock.NewEthBlock(uint64(blockHeight), common.Hash{})
	bxBlock, _ := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	err := g.publishBlock(bxBlock, nil, nil, !isBDNBlock)
	assert.NoError(t, err)

	select {
	case <-feedsChan:
		assert.Fail(t, "received unexpected feed notification")
	default:
	}
	assert.Equal(t, int64(expectedBestBlockHeight), g.bestBlockHeight.Load())
	assert.Equal(t, int64(expectedSkipBlockCount), g.bdnBlocksSkipCount.Load())
}

func expectFeedNotification(t *testing.T, bridge blockchain.Bridge, feedsChan <-chan types.Notification, g *gateway, isBDNBlock bool, blockHeight int, expectedBestBlockHeight int, expectedSkipBlockCount int) {
	ethBlock := bxmock.NewEthBlock(uint64(blockHeight), common.Hash{})
	bxBlock, _ := bridge.BlockBlockchainToBDN(bxcommoneth.NewBlockInfo(ethBlock, nil))
	err := g.publishBlock(bxBlock, nil, nil, !isBDNBlock)
	assert.NoError(t, err)

	expectedNotifications := map[bxtypes.FeedType]struct{}{
		bxtypes.BDNBlocksFeed:  {},
		bxtypes.TxReceiptsFeed: {},
		bxtypes.OnBlockFeed:    {},
	}

	if !isBDNBlock {
		expectedNotifications[bxtypes.NewBlocksFeed] = struct{}{}
	}

	// TxReceipts and OnBlock runs in goroutine
	ticker := time.NewTicker(3 * time.Second)

	// it is necessary to have FailNow to not wait until timeout when something goes wrong
	for len(expectedNotifications) > 0 {
		select {
		case notification := <-feedsChan:
			if _, ok := expectedNotifications[notification.NotificationType()]; ok {
				delete(expectedNotifications, notification.NotificationType())
				continue
			}
			assert.FailNowf(t, "not expected feed notification", string(notification.NotificationType()))
		case <-ticker.C:
			assert.FailNowf(t, "did not receive expected feed notifications", fmt.Sprintf("%v", expectedNotifications))
		}
	}

	assert.Equal(t, int64(expectedBestBlockHeight), g.bestBlockHeight.Load())
	assert.Equal(t, int64(expectedSkipBlockCount), g.bdnBlocksSkipCount.Load())
}

func expectFeedNotificationCount(t *testing.T, feedChan <-chan types.Notification, expCount int) {
	count := 0
	func() {
		for {
			select {
			case <-feedChan:
				count++
			default:
				return
			}
		}
	}()
	assert.Equal(t, expCount, count, "did not receive expected feed notifications, got: %d expected %d", count, expCount)
}

func mockAccountBurstRateLimit(g *gateway, limit sdnmessage.BDNServiceLimit) *sdnmessage.Account {
	return &sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{
			AccountID: g.accountID,
		},
		UnpaidTransactionBurstLimit: sdnmessage.BDNQuotaService{
			ExpireDate: bxtypes.NewISODate(time.Now().Add(12 * time.Hour)),
			MsgQuota: sdnmessage.BDNService{
				Limit:             limit,
				BehaviorLimitFail: sdnmessage.BehaviorBlock,
			},
		},
		PaidTransactionBurstLimit: sdnmessage.BDNQuotaService{
			ExpireDate: bxtypes.NewISODate(time.Now().Add(12 * time.Hour)),
			MsgQuota: sdnmessage.BDNService{
				Limit:             limit,
				BehaviorLimitFail: sdnmessage.BehaviorBlock,
			},
		},
	}
}

func subscribeAll(cs ...<-chan types.Notification) <-chan types.Notification {
	out := make(chan types.Notification)
	var wg sync.WaitGroup
	wg.Add(len(cs))
	for _, c := range cs {
		go func(c <-chan types.Notification) {
			for v := range c {
				out <- v
			}
			wg.Done()
		}(c)
	}
	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}

type mockSubscriptionServices struct {
	services.NoOpSubscriptionServices
	subscribeCalled bool
}

func (m *mockSubscriptionServices) SendSubscribeNotification(_ *sdnmessage.SubscriptionModel) (bool, string, chan *sdnmessage.SubscriptionPermissionMessage) {
	m.subscribeCalled = true
	return true, "", nil
}

func TestGateway_Subscribe_BloxrouteAccountID_SkipsPermissionCheck(t *testing.T) {
	_, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	mockSubServices := &mockSubscriptionServices{}
	g.feedManager = feed.NewManager(g.sdn, mockSubServices,
		g.sdn.AccountModel(), g.stats, networkNum, true, &metrics.NoOpExporter{}, types.AllFeedTypes, 1)
	go g.feedManager.Start(g.context)

	ci := types.ClientInfo{AccountID: bxtypes.BloxrouteAccountID}
	result, err := g.feedManager.Subscribe(bxtypes.NewBlocksFeed, bxtypes.WebSocketFeed, nil, ci, types.ReqOptions{}, false)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Nil(t, result.PermissionRespChan)
	assert.False(t, mockSubServices.subscribeCalled)
	_ = mockTLS
	_ = relayConn
}

func TestGateway_Subscribe_NonBloxrouteAccountID_CallsPermissionCheck(t *testing.T) {
	_, g := setup(t, 1)
	mockTLS, relayConn := addRelayConn(g)

	go func() {
		err := g.handleBridgeMessages(context.Background())
		assert.NoError(t, err)
	}()

	mockSubServices := &mockSubscriptionServices{}
	g.feedManager = feed.NewManager(g.sdn, mockSubServices,
		g.sdn.AccountModel(), g.stats, networkNum, true, &metrics.NoOpExporter{}, types.AllFeedTypes, 1)
	go g.feedManager.Start(g.context)

	ci := types.ClientInfo{AccountID: "some-other-account"}
	result, err := g.feedManager.Subscribe(bxtypes.NewBlocksFeed, bxtypes.WebSocketFeed, nil, ci, types.ReqOptions{}, false)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.True(t, mockSubServices.subscribeCalled)
	_ = mockTLS
	_ = relayConn
}

func ipport(ip string, port int) string { return fmt.Sprintf("%s:%d", ip, port) }
