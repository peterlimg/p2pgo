package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	relayv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	ma "github.com/multiformats/go-multiaddr"
)

func main() {
	// ctx, cancel := context.WithCancel(context.Background())
	// defer cancel()

	h, err := libp2p.New(
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/9000",
			"/ip4/0.0.0.0/udp/9000/quic-v1",
		),
		libp2p.Transport(quic.NewTransport),
		libp2p.EnableRelayService(),
	)

	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Relay started: peer ID:", h.ID())

	for _, addr := range h.Addrs() {
		fmt.Printf(" %s/p2p/%s\n", addr, h.ID())
	}

	_, err = relayv2.New(h, relayv2.WithLimit(nil))
	if err != nil {
		log.Fatalf("failed to start relay service: %v\n", err)
	}

	// Key running till Ctrl+C
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)

	<-ch

	fmt.Println("Shutting down relay...")
	if err := h.Close(); err != nil {
		log.Fatal("Error closing host:", err)
	}

}

func dialExample(relayAddr string, h host.Host) error {
	maddr, err := ma.NewMultiaddr(relayAddr)
	if err != nil {
		return err
	}

	info, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return err
	}

	h.Peerstore().AddAddrs(info.ID, info.Addrs, peerstore.PermanentAddrTTL)
	return h.Connect(context.Background(), *info)
}
