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
					"type":      MsgPong,
					"clientTS":  ctrl.TS,
					"serverTS":  time.Now().UnixMilli(),
				})
				conn.WriteMessage(websocket.TextMessage, resp)

			case MsgDownload:
				// Stream binary payload of requested size
				size := ctrl.Bytes
				if size <= 0 || size > 5*1024*1024*1024 {
					size = 4 * 1024 * 1024 // default 4 MB
				}
				chunkSize := 64 * 1024 // 64 KB chunks
				sent := int64(0)
				buf := make([]byte, chunkSize)
				// Fill with non-zero pattern
				for i := range buf {
					buf[i] = byte(i & 0xFF)
				}
				for sent < size {
					remaining := size - sent
					chunk := buf
					if remaining < int64(chunkSize) {
						chunk = buf[:remaining]
					}
					// Prepend 8-byte server timestamp so client can verify freshness
					frame := make([]byte, 8+len(chunk))
					binary.BigEndian.PutUint64(frame[:8], uint64(time.Now().UnixMilli()))
					copy(frame[8:], chunk)
					if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
						return
					}
					sent += int64(len(chunk))
				}
				// Signal done
				done, _ := json.Marshal(map[string]interface{}{
					"type":  "download_done",
					"bytes": sent,
				})
				conn.WriteMessage(websocket.TextMessage, done)

			case MsgUpload:
				// Just signal ready; client will send binary frames
				ready, _ := json.Marshal(map[string]interface{}{
					"type": "upload_ready",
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

	// Serve static files (the client HTML)
	fs := http.FileServer(http.Dir("/static"))
	http.Handle("/", fs)
	http.HandleFunc("/ws", handleWS)

	log.Printf("NetProbe server listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal(err)
	}
}
