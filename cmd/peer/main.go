package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	autonat "github.com/libp2p/go-libp2p/p2p/host/autonat"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	ma "github.com/multiformats/go-multiaddr"
)

const protoID = "/example/holepunch/1.0.0"

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: peer <replay-multiaddr>")
		os.Exit(1)
	}

	relayAddr := os.Args[1]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	relayMaddr, err := ma.NewMultiaddr(relayAddr)
	if err != nil {
		panic(err)
	}

	relayInfo, err := peer.AddrInfoFromP2pAddr(relayMaddr)
	if err != nil {
		panic(err)
	}

	h, err := libp2p.New(
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/udp/0/quic-v1",
			"/ip4/0.0.0.0/tcp/0",
		),
		libp2p.Transport(quic.NewTransport),
		libp2p.EnableNATService(),
		libp2p.EnableAutoRelayWithStaticRelays([]peer.AddrInfo{*relayInfo}),
		libp2p.EnableHolePunching(),
	)
	if err != nil {
		log.Fatal("failed to create host:", err)
	}

	fmt.Printf("Peer started. ID: %v\n", h.ID())

	for _, addr := range h.Addrs() {
		fmt.Printf("  listening on %s\n", addr)
	}

	// Register simple stream handler
	h.SetStreamHandler(protoID, handleStream)

	// AutoNAT service requires a separate dialer network; we only need the client.
	_, err = autonat.New(h)
	if err != nil {
		log.Fatal("Auto NAT could no be started:", err)
	}

	if err := connectToRelay(ctx, h, relayAddr); err != nil {
		log.Fatal("failed to connect to relay:", err)
	}

	fmt.Println("Connected to peer. You can now share your /p2p/ address with another peer.")

	// Show our full relay address (so anther peer can dial us through the relay)
	for _, addr := range h.Addrs() {
		full := addr.Encapsulate(ma.StringCast(fmt.Sprintf("/p2p/%s", h.ID())))
		fmt.Println("Advertise this address to other peers:")
		fmt.Println(" ", full)
	}

	// Optional: allow manual dialing of another peer via stdin
	go func() {
		reader := bufio.NewReader(os.Stdin)
		for {
			fmt.Printf("Enter remote peer multiaddr (or empty to skip):")
			text, _ := reader.ReadString('\n')
			text = trim(text)
			if text == "" {
				continue
			}

			if err := dialPeer(ctx, h, text); err != nil {
				log.Println("failed to dial peer:", err)
			}
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	<-ch

	fmt.Println("Shutting down...")
	_ = h.Close()
}

func connectToRelay(ctx context.Context, h host.Host, relayAddr string) error {
	maddr, err := ma.NewMultiaddr(relayAddr)
	if err != nil {
		return err
	}

	info, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return err
	}

	h.Peerstore().AddAddrs(info.ID, info.Addrs, peerstore.PermanentAddrTTL)
	fmt.Println("Dialing relay:", info.ID)

	return h.Connect(ctx, *info)
}

func dialPeer(ctx context.Context, h host.Host, addr string) error {
	maddr, err := ma.NewMultiaddr(addr)
	if err != nil {
		return err
	}

	info, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return err
	}

	fmt.Println("Dialing peer:", info.ID)
	if err := h.Connect(ctx, *info); err != nil {
		return err
	}

	// Open a stream - if direct hole punch works, this will end up direct QUIC
	s, err := h.NewStream(ctx, info.ID, protoID)
	if err != nil {
		return err
	}

	fmt.Println("Opened stream to peer. Type messages:")
	go readLoop(s)

	reader := bufio.NewReader(os.Stdin)
	for {
		text, _ := reader.ReadString('\n')
		_, err = s.Write([]byte(text))
		if err != nil {
			fmt.Printf("write failed: %v", err)
			return err
		}
	}
}

func handleStream(s network.Stream) {
	conn := s.Conn()

	remote := conn.RemoteMultiaddr().String()
	local := conn.LocalMultiaddr().String()

	fmt.Println("New stream from:", conn.RemotePeer())
	fmt.Println("Local addr :", local)
	fmt.Println("Remote addr:", remote)

	if strings.Contains(remote, "/p2p-circuit") {
		fmt.Println("Connection type: RELAYED")
	} else {
		fmt.Println("Connection type: DIRECT")
	}

	if strings.Contains(remote, "/quic") {
		fmt.Println("Transport   : QUIC")
	} else if strings.Contains(remote, "/tcp") {
		fmt.Println("Transport   : TCP")
	}

	go readLoop(s)
}

func readLoop(s network.Stream) {
	defer s.Close()
	buf := make([]byte, 1024)
	for {
		n, err := s.Read(buf)
		if err != nil {
			fmt.Println("read failed:", err)
			return
		}
		fmt.Printf("[from %s] %s\n", s.Conn().RemotePeer(), string(buf[:n]))
	}
}

func trim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
