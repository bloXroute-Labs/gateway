package grpc

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/sync/errgroup"

	log "github.com/bloXroute-Labs/bxcommon-go/v2/logger"
	sdnmessage "github.com/bloXroute-Labs/bxcommon-go/v2/sdnsdk/message"
	bxtypes "github.com/bloXroute-Labs/bxcommon-go/v2/types"

	"github.com/bloXroute-Labs/gateway/v2"
	"github.com/bloXroute-Labs/gateway/v2/blockchain"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/eth"
	ethtest "github.com/bloXroute-Labs/gateway/v2/blockchain/eth/test"
	"github.com/bloXroute-Labs/gateway/v2/bxmessage"
	"github.com/bloXroute-Labs/gateway/v2/config"
	"github.com/bloXroute-Labs/gateway/v2/metrics"
	pb "github.com/bloXroute-Labs/gateway/v2/protobuf"
	"github.com/bloXroute-Labs/gateway/v2/rpc"
	"github.com/bloXroute-Labs/gateway/v2/services"
	"github.com/bloXroute-Labs/gateway/v2/services/account"
	"github.com/bloXroute-Labs/gateway/v2/services/feed"
	"github.com/bloXroute-Labs/gateway/v2/services/statistics"
	"github.com/bloXroute-Labs/gateway/v2/test"
	"github.com/bloXroute-Labs/gateway/v2/test/bxmock"
	"github.com/bloXroute-Labs/gateway/v2/test/mock"
	"github.com/bloXroute-Labs/gateway/v2/types"
	"github.com/bloXroute-Labs/gateway/v2/version"
)

const (
	networkNum                bxtypes.NetworkNum = 5
	testGatewayAccountID                         = "user"
	testGatewaySecretHash                        = "password"
	testGatewayUserAuthHeader                    = "dXNlcjpwYXNzd29yZA==" // encoded testGatewayAccountID and testGatewaySecretHash
	testGatewayAccountID2                        = "user2"
	testLoopbackHost                             = "127.0.0.1"
)

var (
	testAccountModel = sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{
			AccountID: bxtypes.AccountID(testGatewayAccountID),
			TierName:  testGatewaySecretHash,
		},
	}
	blockchainNetworks = sdnmessage.BlockchainNetworks{5: bxmock.MockNetwork(networkNum, "Ethereum", "Mainnet", 0)}
)

func testGRPCServer(t *testing.T, port int, user string, password string) (*Server, *feed.Manager) {
	nm := sdnmessage.NodeModel{
		NodeType:             "EXTERNAL_GATEWAY",
		BlockchainNetworkNum: networkNum,
		ExternalIP:           "172.0.0.1",
	}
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
	serverConfig := config.NewGRPC("0.0.0.0", port, user, password)
	cfg := &config.Bx{
		Host:       "0.0.0.0",
		NoStats:    true,
		Config:     &logConfig,
		NodeType:   bxtypes.ExternalGateway,
		TxTraceLog: &txTraceLog,
		GRPC:       serverConfig,
	}

	stats := statistics.NoStats{}

	ctl := gomock.NewController(t)
	sdn := mock.NewMockSDNHTTP(ctl)
	sdn.EXPECT().AccountModel().Return(testAccountModel).AnyTimes()
	sdn.EXPECT().NodeID().Return(bxtypes.NodeID("node_id")).AnyTimes()
	sdn.EXPECT().NodeModel().Return(&nm).AnyTimes()
	sdn.EXPECT().Networks().Return(&blockchainNetworks).AnyTimes()
	sdn.EXPECT().NetworkNum().Return(networkNum).AnyTimes()

	bridge := blockchain.NewBxBridge(eth.Converter{}, true)
	blockchainPeers, blockchainPeersInfo := ethtest.GenerateBlockchainPeersInfo(1)

	wsManager := eth.NewEthWSManager(blockchainPeersInfo, eth.NewMockWSProvider, bxgateway.WSProviderTimeout, false)
	wsManager.UpdateNodeSyncStatus(blockchainPeers[0], blockchain.Synced) // required for TxReceipts feed

	bx := mock.NewMockConnector(ctl)

	feedMngr := feed.NewManager(sdn, services.NewNoOpSubscriptionServices(),
		sdnmessage.Account{}, stats, bxtypes.NetworkNum(5), true, &metrics.NoOpExporter{}, types.AllFeedTypes, 1)

	grpcServer := NewGRPCServer(
		cfg,
		stats,
		bxmock.MockBxListener{},
		sdn,
		account.NewNoOpService(),
		bridge,
		blockchainPeers,
		wsManager,
		bxmessage.NewBDNStats(blockchainPeers),
		time.Now(),
		"",
		bx,
		feedMngr,
		nil,
		false,
		services.NewSenderExtractor(),
	)

	return grpcServer, feedMngr
}

func start(ctx context.Context, t *testing.T, serverAddress string, grpcServer *Server, manager *feed.Manager) func() error {
	eg, gCtx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		return grpcServer.Run()
	})
	eg.Go(func() error {
		manager.Start(gCtx)
		return nil
	})

	test.WaitServerStarted(t, serverAddress)

	return eg.Wait
}

func startAuthTestServer(t *testing.T, port int, testServer *Server, feedMngr *feed.Manager) {
	t.Helper()
	wait := start(t.Context(), t, fmt.Sprintf("0.0.0.0:%v", port), testServer, feedMngr)
	t.Cleanup(func() {
		testServer.Shutdown()
		require.NoError(t, wait())
	})
}

func TestServerAuth(t *testing.T) {
	port := test.NextTestPort()
	testServer, feedMngr := testGRPCServer(t, port, "local-user", "local-password")
	startAuthTestServer(t, port, testServer, feedMngr)

	grpcConfig := config.NewGRPC(testLoopbackHost, port, "", "")
	res, err := rpc.GatewayCall(grpcConfig, func(ctx context.Context, client pb.GatewayClient) (interface{}, error) {
		return client.Version(ctx, &pb.VersionRequest{})
	})
	require.NoError(t, err)
	reply, ok := res.(*pb.VersionReply)
	require.True(t, ok)
	require.Equal(t, version.BuildVersion, reply.GetVersion())

	disconnect := func(ctx context.Context, client pb.GatewayClient) (interface{}, error) {
		return client.DisconnectInboundPeer(ctx, &pb.DisconnectInboundPeerRequest{PeerIp: testLoopbackHost, PeerPort: 30303})
	}
	_, err = rpc.GatewayCall(grpcConfig, disconnect)
	require.ErrorContains(t, err, "no auth information was provided")
	_, err = rpc.GatewayCall(config.NewGRPC(testLoopbackHost, port, "local-user", "local-password"), disconnect)
	require.NoError(t, err)
}

