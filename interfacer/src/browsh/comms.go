package browsh

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gorilla/websocket"
	"github.com/spf13/viper"
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin:     func(r *http.Request) bool { return true },
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
	currentConnection         atomic.Pointer[extensionConnection]
	IsConnectedToWebExtension = false
)

type incomingRawText struct {
	RequestID string `json:"request_id"`
	RawJSON   string `json:"json"`
}

func startWebSocketServer() {
	serverMux := http.NewServeMux()
	serverMux.HandleFunc("/", webSocketServer)
	port := viper.GetString("browsh.websocket-port")
	slog.Info("Starting websocket server...")
	if netErr := http.ListenAndServe(":"+port, serverMux); netErr != nil {
		Shutdown(fmt.Errorf("Error starting websocket server: %w", netErr))
	}
}

// The webextension can connect more than once. For example, a Firefox profile that Browsh has
// used before already has the webextension, so that connects first. Then we install our own
// version of it, which replaces that connection with a new one.
type extensionConnection struct {
	ws       *websocket.Conn
	messages chan string
	closed   chan struct{}
	close    sync.Once
}

// Make this the connection that messages are sent to, instead of any previous one
func newExtensionConnection(ws *websocket.Conn) *extensionConnection {
	connection := &extensionConnection{
		ws:       ws,
		messages: make(chan string),
		closed:   make(chan struct{}),
	}
	if previous := currentConnection.Swap(connection); previous != nil {
		previous.disconnect()
	}
	return connection
}

func (c *extensionConnection) disconnect() {
	c.close.Do(func() {
		close(c.closed)
		c.ws.Close()
	})
}

func sendMessageToWebExtension(message string) {
	connection := currentConnection.Load()
	if connection != nil {
		select {
		case connection.messages <- message:
			return
		case <-connection.closed:
		}
	}
	slog.Info("Webextension not connected. Message not sent", "message", message)
}

// Listen to all messages coming from the webextension
// TODO: It seems this *also* receives sent to the webextention!?
func (c *extensionConnection) read() {
	defer c.disconnect()
	for {
		_, message, err := c.ws.ReadMessage()
		if err != nil {
			// However this happens, it's not fatal. Either the webextension will connect again, or
			// Firefox is gone and that's noticed separately.
			slog.Info("The connection with the webextension is closed", "reason", err)
			return
		}
		handleWebextensionCommand(message)
	}
}

func handleWebextensionCommand(message []byte) {
	parts := strings.Split(string(message), ",")
	command := parts[0]
	if viper.GetBool("http-server-mode") {
		handleRawFrameTextCommands(parts)
		return
	}
	switch command {
	case "/frame_text":
		parseJSONFrameText(strings.Join(parts[1:], ","))
		renderCurrentTabWindow()
	case "/frame_pixels":
		parseJSONFramePixels(strings.Join(parts[1:], ","))
		renderCurrentTabWindow()
	case "/tab_state":
		parseJSONTabState(strings.Join(parts[1:], ","))
		if CurrentTab != nil {
			renderUI()
		}
	case "/screenshot":
		saveScreenshot(parts[1])
	default:
		slog.Info("WEBEXT", "message", string(message))
	}
}

func handleRawFrameTextCommands(parts []string) {
	var incoming incomingRawText
	command := parts[0]
	if command == "/raw_text" {
		jsonBytes := []byte(strings.Join(parts[1:], ","))
		if err := json.Unmarshal(jsonBytes, &incoming); err != nil {
			Shutdown(err)
		}
		if incoming.RequestID != "" {
			slog.Info("Raw text for", "RequestID", incoming.RequestID)
			rawTextRequests.store(incoming.RequestID, incoming.RawJSON)
		} else {
			slog.Info("Raw text but no associated request ID")
		}
	} else {
		slog.Info("WEBEXT", "command", strings.Join(parts[0:], ","))
	}
}

// Send messages to the webextension
func (c *extensionConnection) write() {
	defer c.disconnect()
	for {
		select {
		case message := <-c.messages:
			slog.Info("TTY sending", "message", message)
			if err := c.ws.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
				slog.Info("Couldn't send to the webextension", "error", err)
				return
			}
		case <-c.closed:
			return
		}
	}
}

func webSocketServer(w http.ResponseWriter, r *http.Request) {
	slog.Info("Incoming web request from browser")
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		Shutdown(err)
	}
	IsConnectedToWebExtension = true
	connection := newExtensionConnection(ws)
	go connection.write()
	go connection.read()
	sendConfigToWebExtension()
	setDefaultFirefoxPreferences()
	if !viper.GetBool("http-server-mode") {
		sendTtySize()
	}
	// For some reason, using Firefox's CLI arg `--url https://google.com` doesn't consistently
	// work. So we do it here instead.
	validURL := viper.GetStringSlice("validURL")
	if len(validURL) == 0 {
		if !IsHTTPServerMode {
			sendMessageToWebExtension("/new_tab," + viper.GetString("startup-url"))
		}
	} else {
		for i := 0; i < len(validURL); i++ {
			sendMessageToWebExtension("/new_tab," + validURL[i])
		}
	}
}

func sendConfigToWebExtension() {
	configJSON, _ := json.Marshal(viper.AllSettings())
	sendMessageToWebExtension("/config," + string(configJSON))
}
