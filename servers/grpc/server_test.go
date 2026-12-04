package grpc

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	sdnmessage "github.com/bloXroute-Labs/bxcommon-go/v2/sdnsdk/message"
	bxtypes "github.com/bloXroute-Labs/bxcommon-go/v2/types"

	pb "github.com/bloXroute-Labs/gateway/v2/protobuf"
	"github.com/bloXroute-Labs/gateway/v2/test"
	"github.com/bloXroute-Labs/gateway/v2/types"
)

func TestGRPCServer_RaceConditionOnShutdown(t *testing.T) {
	port := test.NextTestPort()
	s, _ := testGRPCServer(t, port, "", "")
	go s.Run()

	test.WaitServerStarted(t, fmt.Sprintf("0.0.0.0:%v", port))

	s.Shutdown()
}

func TestDiagnosticsRequireLoopbackPeer(t *testing.T) {
	const validAuth = "encoded-credentials"
	s := &Server{encodedAuth: validAuth}
	remote := peer.NewContext(metadata.NewIncomingContext(t.Context(), metadata.Pairs(
		"authorization", validAuth, "x-forwarded-for", "127.0.0.1",
	)), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1)}})
	ipv4 := peer.NewContext(t.Context(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}})
	ipv6 := peer.NewContext(t.Context(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv6loopback}})
	cases := []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"remote with credentials and forwarded loopback", remote, codes.PermissionDenied},
		{"missing peer", t.Context(), codes.PermissionDenied},
		{"IPv4 loopback without credentials", ipv4, codes.OK},
		{"IPv6 loopback without credentials", ipv6, codes.OK},
	}
	const reply = "diagnostic data"
	handler := func(context.Context, interface{}) (interface{}, error) {
		return reply, nil
	}
	for _, method := range []string{
		pb.Gateway_Status_FullMethodName, pb.Gateway_Peers_FullMethodName,
		pb.Gateway_Subscriptions_FullMethodName, pb.Gateway_TxStoreSummary_FullMethodName,
		pb.Gateway_Version_FullMethodName,
	} {
		info := &grpc.UnaryServerInfo{FullMethod: method}
		for _, tc := range cases {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				res, err := s.authenticate(tc.ctx, nil, info, handler)
				require.Equal(t, tc.code, status.Code(err), "%v", err)
				if tc.code == codes.OK {
					require.Equal(t, reply, res)
				} else {
					require.Nil(t, res)
				}
			})
		}
	}
}

func TestRetrieveOriginalSenderAccountID_NoMetadata(t *testing.T) {
	accountModel := &sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{
			AccountID: bxtypes.BloxrouteAccountID,
		},
	}
	ctx := context.Background()

	_, err := retrieveOriginalSenderAccountID(ctx, accountModel)

	require.NotNil(t, err)
}

func TestRetrieveOriginalSenderAccountID_BloxrouteAccountID(t *testing.T) {
	accountModel := &sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{
			AccountID: bxtypes.AccountID(bxtypes.BloxrouteAccountID),
		},
	}
	ctx := createMockContextWithMetadata(testGatewayAccountID)

	accountID, err := retrieveOriginalSenderAccountID(ctx, accountModel)

	require.Nil(t, err)

	expectedAccountID := bxtypes.AccountID(testGatewayAccountID)

	require.Equal(t, expectedAccountID, *accountID)
}

func TestRetrieveOriginalSenderAccountID_NonBloxrouteAccountID(t *testing.T) {
	accountModel := &sdnmessage.Account{
		AccountInfo: sdnmessage.AccountInfo{
			AccountID: bxtypes.AccountID(testGatewayAccountID),
		},
	}
	ctx := createMockContextWithMetadata(testGatewayAccountID2)

	accountID, err := retrieveOriginalSenderAccountID(ctx, accountModel)

	require.Nil(t, err)

	expectedAccountID := bxtypes.AccountID(testGatewayAccountID)

	require.Equal(t, expectedAccountID, *accountID)
}

// Mocking the context metadata for testing.
func createMockContextWithMetadata(accountIDHeaderVal string) context.Context {
	md := metadata.Pairs(types.OriginalSenderAccountIDHeaderKey, accountIDHeaderVal)
	return metadata.NewIncomingContext(context.Background(), md)
}
