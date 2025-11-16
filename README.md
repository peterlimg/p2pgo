# p2pgo

This repo bundles two small binaries that showcase libp2p hole punching over QUIC:

- `cmd/relay`: a static relay and hole‑punch coordinator listening on TCP/UDP 9000
- `cmd/peer`: a client that connects to the relay, advertises its relay address, and can manually dial other peers

The instructions below explain how to run the relay and peer locally, then how to place the peers inside Docker containers to test hole punching while they sit behind their own NATs.

## Prerequisites

- Go 1.24+ (the module targets Go 1.24.6)
- Docker (optional, for the containerized experiments)

## Running the relay

```bash
GOLOG_LOG_LEVEL=info go run ./cmd/relay
```

The relay prints one multiaddr per bound transport. Share the relay’s `/p2p/<relayID>` address with any peers that need to connect through it, for example:

```
/ip4/127.0.0.1/tcp/9000/p2p/12D3KooW...
/ip4/127.0.0.1/udp/9000/quic-v1/p2p/12D3KooW...
```

Leave this process running.

## Running a peer on the host

From another terminal, run:

```bash
go run ./cmd/peer "/ip4/127.0.0.1/udp/9000/quic-v1/p2p/<relayID>"
```

Replace `<relayID>` with the actual relay peer ID printed earlier. The peer will:

1. Start a libp2p host with UDP QUIC and TCP listeners.
2. Connect to the relay and enable hole punching.
3. Print its own relay address (e.g. `/ip4/127.0.0.1/udp/<random>/quic-v1/p2p/<peerID>`).
4. Allow you to dial another peer by pasting their multiaddr into the prompt.

You can run a second peer on the host and connect them via the relay to exercise hole punching.

## Building a peer Docker image

The repo includes `Dockerfile.peer`, which builds a static peer binary and sets it as the entrypoint:

```bash
docker build -t peer -f Dockerfile.peer .
```

When you run the container, pass the relay multiaddr as the first argument. Because the relay runs on the host, make it reachable inside the container:

```bash
docker run --rm -it --add-host host.docker.internal:host-gateway \
  peer "/dns4/host.docker.internal/udp/9000/quic-v1/p2p/<relayID>"
```

## Hole punching tests across isolated networks

To prove that hole punching actually happens, ensure the peers cannot directly reach each other:

1. **Create two isolated Docker networks:**
   ```bash
   docker network create peer_a_net
   docker network create peer_b_net
   ```
2. **Run one peer per network:**
   ```bash
   docker run --rm -it --network peer_a_net --add-host host.docker.internal:host-gateway \
     peer "/dns4/host.docker.internal/udp/9000/quic-v1/p2p/<relayID>"

   docker run --rm -it --network peer_b_net --add-host host.docker.internal:host-gateway \
     peer "/dns4/host.docker.internal/udp/9000/quic-v1/p2p/<relayID>"
   ```
   Each peer prints two addresses; only the relay address is shared across networks.
3. **Exchange relay addresses** (copy/paste from the terminal output) and dial them in the opposite peer’s prompt.

Initially the stream is relayed, but once the libp2p hole punching succeeds you will see a log line in `cmd/peer` indicating a `DIRECT` QUIC connection. Enable verbose logging to watch the negotiation:

```bash
GOLOG_LOG_LEVEL=autorelay,holepunch,relay=debug docker run ...
```

For stronger isolation you can repeat the experiment on two different machines (or VMs) as long as both can reach the relay but not each other directly.

## Troubleshooting tips

- **“peer id mismatch”**: restart the relay and make sure the `/p2p/<relayID>` portion of the multiaddr matches the relay currently running.
- **Dial timeouts in Docker**: `127.0.0.1` always points to the container itself. Use `/dns4/host.docker.internal/...` (with `--add-host host.docker.internal:host-gateway`) or the container’s real bridge IP when sharing addresses.
- **AutoNAT errors**: `cmd/peer` already limits AutoNAT to the client role—ensure you didn’t re-enable service mode unless you provide an independent dialer.

With those steps you can run the relay, start peers on the host or in containers, and validate that libp2p’s hole punching succeeds in a realistic NAT scenario.
