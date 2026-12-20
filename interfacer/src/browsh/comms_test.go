package browsh

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("Webextension connection", func() {
	It("should survive a reset and use the next connection", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			connection := newExtensionConnection(ws)
			go connection.write()
			go connection.read()
		}))
		defer server.Close()
		defer currentConnection.Store(nil)
		connect := func() *websocket.Conn {
			previous := currentConnection.Load()
			url := "ws" + strings.TrimPrefix(server.URL, "http")
			ws, _, err := websocket.DefaultDialer.Dial(url, nil)
			Expect(err).ToNot(HaveOccurred())
			Eventually(currentConnection.Load).ShouldNot(BeIdenticalTo(previous))
			return ws
		}

		first := connect()
		lost := currentConnection.Load()
		// Without lingering, closing sends a TCP reset
		Expect(first.UnderlyingConn().(*net.TCPConn).SetLinger(0)).To(Succeed())
		first.Close()
		Eventually(lost.closed).Should(BeClosed())

		// Must not block when there's no connection
		sent := make(chan struct{})
		go func() {
			sendMessageToWebExtension("lost")
			close(sent)
		}()
		Eventually(sent).Should(BeClosed())

		second := connect()
		defer second.Close()
		go sendMessageToWebExtension("hello")
		second.SetReadDeadline(time.Now().Add(time.Second))
		_, message, err := second.ReadMessage()
		Expect(err).ToNot(HaveOccurred())
		Expect(string(message)).To(Equal("hello"))
	})
})
