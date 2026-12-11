package eth

import (
	"errors"
	"sync"

	"github.com/ethereum/go-ethereum/p2p"

	"github.com/bloXroute-Labs/gateway/v2/blockchain/eth/protocols/bsc"
	eth2 "github.com/bloXroute-Labs/gateway/v2/blockchain/eth/protocols/eth"
)

var (
	// errPeerAlreadyRegistered is returned if a peer is attempted to be added
	// to the peer set, but one with the same id already exists.
	errPeerAlreadyRegistered = errors.New("peer already registered")

	// errBscWithoutEth is returned if a peer attempts to connect only on the
	// bsc protocol without advertising the eth main protocol.
	errBscWithoutEth = errors.New("peer connected on bsc without compatible eth support")
)

type peerSet struct {
	peers   map[string]*eth2.Peer
	bscExts map[*p2p.Peer]*bsc.Peer // Keyed by connection, not node ID.
	lock    sync.RWMutex
}

func newPeerSet() *peerSet {
	return &peerSet{
		peers:   make(map[string]*eth2.Peer),
		bscExts: make(map[*p2p.Peer]*bsc.Peer),
	}
}

// register injects a new `eth` peer into the working set, or returns an error
// if the peer is already known.
func (ps *peerSet) register(peer *eth2.Peer) error {
	ps.lock.Lock()
	defer ps.lock.Unlock()

	id := peer.ID()
	if _, ok := ps.peers[id]; ok {
		return errPeerAlreadyRegistered
	}

	ps.peers[id] = peer

	return nil
}

func (ps *peerSet) registerBscExtension(peer *bsc.Peer) {
	ps.lock.Lock()
	defer ps.lock.Unlock()

	ps.bscExts[peer.Peer] = peer
}

func (ps *peerSet) unregisterBscExtension(peer *bsc.Peer) {
	ps.lock.Lock()
	defer ps.lock.Unlock()

	delete(ps.bscExts, peer.Peer)
}

func (ps *peerSet) unregister(id string) error {
	ps.lock.Lock()
	defer ps.lock.Unlock()

	if _, ok := ps.peers[id]; !ok {
		return errors.New("peer does not exist")
	}

	delete(ps.peers, id)

	return nil
}

func (ps *peerSet) get(id string) (*ethPeer, bool) {
	ps.lock.RLock()
	defer ps.lock.RUnlock()

	peer, ok := ps.peers[id]
	if !ok {
		return nil, false
	}
	return &ethPeer{Peer: peer, bscExt: ps.bscExts[peer.Peer]}, true
}

func (ps *peerSet) getAll() []ethPeer {
	ps.lock.RLock()
	defer ps.lock.RUnlock()

	peers := make([]ethPeer, 0, len(ps.peers))
	for _, peer := range ps.peers {
		peers = append(peers, ethPeer{Peer: peer, bscExt: ps.bscExts[peer.Peer]})
	}
	return peers
}
