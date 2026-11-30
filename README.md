# NetProbe

A browser-based network test you can host yourself. NetProbe measures **latency, jitter, download and upload throughput** between any browser and a small server you run on your own machine or network. Nothing to install on the client. Open the page and click **Run Test**.

It's handy for checking a LAN, Wi-Fi, a VPN or a reverse proxy, or for comparing two hosts, without relying on a public speed-test service.

- One small container (about 16 MB) serves both the web page and the WebSocket test endpoint
- Live progress bar and running speed figures during the download and upload phases
- Payloads from 1 MB to 4 GB
- Works directly over `http://` / `ws://` or behind a TLS reverse proxy over `https://` / `wss://`

## Quick start

```bash
git clone https://github.com/l0cut15/netprobe.git
cd netprobe
docker compose up -d --build
```

Open **http://your-host:8765** and click **Connect**, then **Run Test**.

The WebSocket URL is filled in automatically from the address you opened the page on, so you normally don't need to change it.

## Using it behind a reverse proxy (HTTPS)

Browsers only allow `wss://` (secure WebSocket) connections from an `https://` page, so for HTTPS, put NetProbe behind a reverse proxy such as Nginx Proxy Manager, nginx, Caddy or Traefik. Proxy **one hostname to port 8765**. The page is served at `/` and the WebSocket at `/ws` on the same host, and the page connects to `wss://<that-host>/ws` by itself.

Your proxy has to pass WebSocket upgrades through:

- **Nginx Proxy Manager:** enable *Websockets Support* on the proxy host.
- **nginx:**

  ```nginx
  location / {
      proxy_pass http://netprobe-host:8765;
      proxy_http_version 1.1;
      proxy_set_header Upgrade $http_upgrade;
      proxy_set_header Connection "upgrade";
      proxy_set_header Host $host;
      proxy_read_timeout 300s;   # large tests can run for a while
      proxy_buffering off;
  }
  ```

- **Caddy:** `reverse_proxy netprobe-host:8765` (WebSockets work out of the box).

Results through a proxy include the proxy's own TLS and forwarding overhead. To measure the raw network path, test against `http://your-host:8765` directly as well.

## Testing between hosts

The page and the test server don't have to be on the same machine. Run NetProbe on each host you want to test, open the page from any of them, type the WebSocket URL of the **target** host (e.g. `ws://other-host:8765/ws`) and click **Connect**.

## What it measures

| Metric   | How                                                                                     |
|----------|-----------------------------------------------------------------------------------------|
| Latency  | Average round-trip time of timestamped ping/pong messages                               |
| Jitter   | Average absolute difference between consecutive round-trip times                        |
| Download | Server streams the payload as 64 KB binary frames; the browser times how fast they arrive |
| Upload   | Browser streams the payload; the server acknowledges each frame; timed until all are acked |

Download and upload run one after the other over a single WebSocket connection, so the figures are single-stream TCP throughput, the way one browser connection sees it.

## Test settings (in the page)

| Setting       | Default | Range                    | Notes                                             |
|---------------|---------|--------------------------|---------------------------------------------------|
| Payload size  | 400 MB  | 1 MB, 400 MB, 1 GB, 2 GB, 4 GB | Larger payloads give steadier figures on fast links |
| Ping count    | 20      | 5–100                    | More pings give a better jitter estimate          |
| Ping interval | 100 ms  | 20–2000 ms               |                                                   |

**Abort** stops a test at any time. If you abort during the download phase, the page disconnects, because the server can't be interrupted mid-stream. Click **Connect** to run again.

## Configuration

| What          | Where                                                                                       |
|---------------|---------------------------------------------------------------------------------------------|
| Host port     | Change the left side of `ports: "8765:8765"` in `docker-compose.yml`                         |
| Container port| `PORT` environment variable (default `8765`). If you change it, update the port mapping and the healthcheck URL to match |
| Web page      | `static/` is mounted read-only into the container, so changes to `static/index.html` take effect on page reload, with no rebuild |

## Project layout

```
netprobe/
├── docker-compose.yml   # Service definition, port mapping, healthcheck
├── server/
│   ├── Dockerfile       # Multi-stage build: Go 1.27 → Alpine 3.24
│   ├── main.go          # HTTP + WebSocket server
│   ├── go.mod
│   └── go.sum
└── static/
    └── index.html       # Self-contained browser client (HTML, CSS, JS; no dependencies)
```

## WebSocket protocol

All control messages are JSON text frames on `/ws`; payload data is sent in binary frames.

| Direction        | Message                                     | Meaning                                                   |
|------------------|---------------------------------------------|-----------------------------------------------------------|
| client → server  | `{"type":"ping","ts":<ms>}`                 | Latency probe                                             |
| server → client  | `{"type":"pong","clientTS":<ms>,"serverTS":<ms>}` | Reply to a ping                                     |
| client → server  | `{"type":"download","bytes":<n>}`           | Request `n` bytes (max 5 GB; invalid values fall back to 4 MB) |
| server → client  | binary frames                               | 8-byte big-endian server timestamp (ms) followed by up to 64 KB of payload |
| server → client  | `{"type":"download_done","bytes":<n>}`      | Download finished                                         |
| client → server  | `{"type":"upload"}`                         | About to upload                                           |
| server → client  | `{"type":"upload_ready"}`                   | Go ahead                                                  |
| client → server  | binary frames                               | Upload payload                                            |
| server → client  | `{"type":"ack","bytes":<n>,"ts":<ms>}`      | One per received upload frame                             |

## Development

Run the server directly (Go 1.27+):

```bash
cd server
STATIC_DIR=../static go run .
```

Then open http://localhost:8765. Server settings are environment variables:

| Variable     | Default   | Meaning                         |
|--------------|-----------|---------------------------------|
| `PORT`       | `8765`    | Listen port                     |
| `STATIC_DIR` | `/static` | Folder the web page is served from |

With Docker, rebuild after changing `server/main.go`:

```bash
docker compose up -d --build
docker compose logs -f
```

## Security notes

- There's no authentication. Anyone who can reach the port can run tests, and a single test can move gigabytes of traffic. Don't expose it to the internet without access control in front of it.
- The WebSocket endpoint accepts connections from any origin (`CheckOrigin` always returns true), so pages from other hosts can use it. That's what lets you test between hosts; tighten it in `server/main.go` if you don't need that.

## License

[MIT](LICENSE)
