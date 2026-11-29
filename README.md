# NetProbe

Browser-based WebSocket network diagnostic tool. Measures latency, jitter, download throughput, and upload throughput from any browser — no client software required.

## Structure

```
netprobe/
├── docker-compose.yml
├── server/
│   ├── main.go        # Go WebSocket server
│   ├── go.mod
│   ├── go.sum
│   └── Dockerfile
└── static/
    └── index.html     # Self-contained browser client
```

## Quick start

```bash
docker compose up -d --build
```

Then open **http://your-host:8765** in a browser.

## Testing an endpoint

Deploy this stack on each host you want to test, then from any browser:

1. Open the page hosted on **any** instance (or locally)
2. Enter the WebSocket URL of the **target** endpoint: `ws://target-host:8765/ws`
3. Click **Connect**, then **Run Test**

The client page and the test server are independent — the page just needs to reach the server over WebSocket.

## What it measures

| Metric    | Method                                                        |
|-----------|---------------------------------------------------------------|
| Latency   | Round-trip time of timestamped ping/pong frames               |
| Jitter    | Mean absolute deviation between successive RTT samples        |
| Download  | Server streams binary frames; client measures receive rate    |
| Upload    | Client streams binary frames; server acks; client times it    |

## Configuration

| Option          | Default | Notes                                  |
|-----------------|---------|----------------------------------------|
| Payload size    | 4 MB    | Larger = more accurate throughput      |
| Ping count      | 20      | More pings = better jitter estimate    |
| Ping interval   | 100 ms  | Lower = finer jitter resolution        |

## Port

Default: **8765**. Change via the `PORT` environment variable in `docker-compose.yml`.

## Notes

- The Go server is intentionally minimal — it is not the bottleneck
- `CheckOrigin` is set to allow all origins; restrict this if exposing publicly
- For TLS/WSS, put nginx or Caddy in front as a reverse proxy
