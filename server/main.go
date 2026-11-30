package main

import (
	"encoding/binary"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024 * 1024,
	WriteBufferSize: 1024 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins; tighten in production
	},
}

// Message types
const (
	MsgPing     = "ping"
	MsgPong     = "pong"
	MsgDownload = "download"
	MsgUpload   = "upload"
	MsgAck      = "ack"

	MsgDownloadDone = "download_done"
	MsgUploadReady  = "upload_ready"
)

const (
	defaultDownload = 4 * 1024 * 1024        // 4 MB
	maxDownload     = 5 * 1024 * 1024 * 1024 // 5 GB
	chunkSize       = 64 * 1024              // 64 KB per frame
)

type ControlMsg struct {
	Type  string `json:"type"`
	Bytes int64  `json:"bytes,omitempty"`
	TS    int64  `json:"ts,omitempty"` // client timestamp (ms)
}

func handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade error: %v", err)
		return
	}
	defer conn.Close()
	conn.SetReadLimit(64 * 1024 * 1024) // 64 MB max message

	for {
		mt, msg, err := conn.ReadMessage()
		if err != nil {
			if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("read error: %v", err)
			}
			return
		}

		if mt == websocket.TextMessage {
			var ctrl ControlMsg
			if err := json.Unmarshal(msg, &ctrl); err != nil {
				log.Printf("json error: %v", err)
				continue
			}

			switch ctrl.Type {
			case MsgPing:
				// Echo back with server receive timestamp
				resp, _ := json.Marshal(map[string]interface{}{
					"type":     MsgPong,
					"clientTS": ctrl.TS,
					"serverTS": time.Now().UnixMilli(),
				})
				conn.WriteMessage(websocket.TextMessage, resp)

			case MsgDownload:
				// Stream binary payload of requested size
				size := ctrl.Bytes
				if size <= 0 || size > maxDownload {
					size = defaultDownload
				}
				// Each frame: 8-byte server timestamp (ms) followed by payload.
				// One buffer is reused for every frame; only the timestamp changes.
				frame := make([]byte, 8+chunkSize)
				for i := range frame[8:] {
					frame[8+i] = byte(i & 0xFF) // non-zero pattern
				}
				sent := int64(0)
				for sent < size {
					n := int64(chunkSize)
					if remaining := size - sent; remaining < n {
						n = remaining
					}
					binary.BigEndian.PutUint64(frame[:8], uint64(time.Now().UnixMilli()))
					if err := conn.WriteMessage(websocket.BinaryMessage, frame[:8+n]); err != nil {
						return
					}
					sent += n
				}
				// Signal done
				done, _ := json.Marshal(map[string]interface{}{
					"type":  MsgDownloadDone,
					"bytes": sent,
				})
				conn.WriteMessage(websocket.TextMessage, done)

			case MsgUpload:
				// Just signal ready; client will send binary frames
				ready, _ := json.Marshal(map[string]interface{}{
					"type": MsgUploadReady,
				})
				conn.WriteMessage(websocket.TextMessage, ready)
			}

		} else if mt == websocket.BinaryMessage {
			// Upload data from client — just count bytes and ack
			ack, _ := json.Marshal(map[string]interface{}{
				"type":  MsgAck,
				"bytes": len(msg),
				"ts":    time.Now().UnixMilli(),
			})
			conn.WriteMessage(websocket.TextMessage, ack)
		}
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8765"
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "/static"
	}

	// Serve static files (the client HTML)
	fs := http.FileServer(http.Dir(staticDir))
	http.Handle("/", fs)
	http.HandleFunc("/ws", handleWS)

	log.Printf("NetProbe server listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal(err)
	}
}
