package eth

import (
	"context"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/eth/protocols/eth"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/stretchr/testify/require"

	"github.com/bloXroute-Labs/gateway/v2/blockchain"
	bxcommoneth "github.com/bloXroute-Labs/gateway/v2/blockchain/common"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/core"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/eth/protocols/bsc"
	eth2 "github.com/bloXroute-Labs/gateway/v2/blockchain/eth/protocols/eth"
	"github.com/bloXroute-Labs/gateway/v2/blockchain/network"
	"github.com/bloXroute-Labs/gateway/v2/test/bxmock"
)

func TestBSCPeerCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name         string
		capBeforeETH bool
		capAfterETH  bool
	}{
		{name: "geth capability before status", capBeforeETH: true},
		{name: "reth capability after status", capAfterETH: true},
		{name: "no capability"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()

			cfg, err := network.NewEthereumPreset("BSC-Mainnet")
			require.NoError(t, err)
			bridge := blockchain.NewBxBridge(Converter{}, false)
			h := &handler{config: &cfg, chain: core.NewChain(ctx, cfg.IgnoreBlockTimeout), bridge: bridge, peers: newPeerSet()}
			block := bxmock.NewEthBlock(1, common.Hash{})
			h.chain.AddBlock(bxcommoneth.NewBlockInfo(block, block.Difficulty()), core.BSBlockchain, true)

			key, err := crypto.GenerateKey()
			require.NoError(t, err)
			tx := bxmock.NewSignedEthTx(ethtypes.LegacyTxType, 1, key, big.NewInt(network.BSCMainnetChainID))
			txs, err := rlp.EncodeToRawList([]*ethtypes.Transaction{tx})
			require.NoError(t, err)

			ethReady, bscReady := make(chan struct{}), make(chan struct{})
			blocks := make(chan bsc.BlocksByRangePacket, 1)
			peerErrors := make(chan error, 2)
			remoteProtocol := func(name string, version uint, length uint64, run func(p2p.MsgReadWriter) error) p2p.Protocol {
				return p2p.Protocol{Name: name, Version: version, Length: length, Run: func(_ *p2p.Peer, rw p2p.MsgReadWriter) error {
					err := run(rw)
					select {
					case peerErrors <- fmt.Errorf("%s/%d: %w", name, version, err):
					case <-ctx.Done():
					}
					return err
				}}
			}

			remoteETH := remoteProtocol("eth", uint(eth2.ETH68), 17, func(rw p2p.MsgReadWriter) error {
				if tc.capBeforeETH {
					// Older geth waits for a BSC capability exchange before sending Status.
					select {
					case <-bscReady:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				status := &eth2.StatusPacket68{ProtocolVersion: eth2.ETH68, NetworkID: cfg.Network, TD: cfg.TotalDifficulty, Head: cfg.Head, Genesis: cfg.Genesis}
				if err := p2p.Send(rw, eth.StatusMsg, status); err != nil {
					return err
				}
				if err := p2p.ExpectMsg(rw, eth.StatusMsg, nil); err != nil {
					return err
				}
				if err := p2p.Send(rw, eth2.UpgradeStatusMsg, &eth2.UpgradeStatusPacket{}); err != nil {
					return err
				}
				for _, code := range []uint64{eth2.UpgradeStatusMsg, eth.NewPooledTransactionHashesMsg} {
					if err := p2p.ExpectMsg(rw, code, nil); err != nil {
						return err
					}
				}
				close(ethReady)
				if err := p2p.Send(rw, eth.TransactionsMsg, &eth.TransactionsPacket{RawList: txs}); err != nil {
					return err
				}
				<-ctx.Done()
				return ctx.Err()
			})

			remoteBSC := remoteProtocol(bsc.ProtocolName, bsc.Bsc2, 4, func(rw p2p.MsgReadWriter) error {
				capability := &bsc.CapPacket{ProtocolVersion: bsc.Bsc2, Extra: rlp.RawValue{0x00}}
				if tc.capBeforeETH {
					if err := p2p.Send(rw, bsc.BscCapMsg, capability); err != nil {
						return err
					}
				}
				if err := p2p.ExpectMsg(rw, bsc.BscCapMsg, capability); err != nil {
					return err
				}
				close(bscReady)
				select {
				case <-ethReady:
				case <-ctx.Done():
					return ctx.Err()
				}
				if tc.capAfterETH {
					if err := p2p.Send(rw, bsc.BscCapMsg, capability); err != nil {
						return err
					}
				}
				const requestID = 1
				if err := p2p.Send(rw, bsc.GetBlocksByRangeMsg, &bsc.GetBlocksByRangePacket{RequestId: requestID, StartBlockHash: block.Hash(), Count: 1}); err != nil {
					return err
				}
				msg, err := rw.ReadMsg()
				if err != nil {
					return err
				}
				if msg.Code != bsc.BlocksByRangeMsg {
					return fmt.Errorf("expected block range response, got code %d", msg.Code)
				}
				var response bsc.BlocksByRangePacket
				if err := msg.Decode(&response); err != nil {
					return err
				}
				if response.RequestId != requestID {
					return fmt.Errorf("expected request ID %d, got %d", requestID, response.RequestId)
				}
				blocks <- response
				<-ctx.Done()
				return ctx.Err()
			})

			protocols := eth2.MakeProtocols(ctx, (*ethHandler)(h), cfg.Network)
			extensions := bsc.MakeProtocols(ctx, (*bscHandler)(h))
			ethReceived := make(chan struct{})
			if tc.capAfterETH {
				// Exercise late attachment: ETH must be live before the extension runs.
				for i := range extensions {
					run := extensions[i].Run
					extensions[i].Run = func(p *p2p.Peer, rw p2p.MsgReadWriter) error {
						select {
						case <-ethReceived:
							return run(p, rw)
						case <-ctx.Done():
							return ctx.Err()
						}
					}
				}
			}
			protocols = append(protocols, extensions...)
			gw := startBSCPeeringServer(t, protocols)
			remote := startBSCPeeringServer(t, []p2p.Protocol{remoteETH, remoteBSC})
			remote.AddPeer(gw.Self())

			txCh, blockCh := bridge.ReceiveNodeTransactions(), blocks
			for txCh != nil || blockCh != nil {
				select {
				case got := <-txCh:
					require.Len(t, got.Transactions, 1)
					require.Equal(t, NewSHA256Hash(tx.Hash()), got.Transactions[0].Hash())
					txCh = nil
					close(ethReceived)
				case got := <-blockCh:
					require.Len(t, got.Blocks, 1)
					require.Equal(t, block.Hash(), got.Blocks[0].Header.Hash())
					blockCh = nil
				case err := <-peerErrors:
					t.Fatal(err)
				case <-ctx.Done():
					t.Fatal("timed out exchanging ETH transactions and BSC blocks")
				}
			}
			require.Equal(t, &bscPeerInfo{Version: bsc.Bsc2}, (*bscHandler)(h).PeerInfo(remote.Self().ID()))
		})
	}
}

func startBSCPeeringServer(t *testing.T, protocols []p2p.Protocol) *p2p.Server {
	t.Helper()
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	srv := &p2p.Server{Config: p2p.Config{
		PrivateKey:  key,
		MaxPeers:    2,
		NoDiscovery: true,
		ListenAddr:  "127.0.0.1:0",
		Protocols:   protocols,
	}}
	require.NoError(t, srv.Start())
	t.Cleanup(srv.Stop)
	return srv
}
