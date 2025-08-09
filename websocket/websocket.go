package websocket

import (
	"net/http"

	gorillaWS "github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

var upgrader = gorillaWS.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// HandleWebSocket upgrades HTTP to WebSocket and registers the client.
func HandleWebSocket(hub *Hub) echo.HandlerFunc {
	return func(c echo.Context) error {
		ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
		if err != nil {
			return err
		}

		hub.Register(ws)
		defer hub.Unregister(ws)

		// Keep connection alive by reading messages (ignore content)
		for {
			if _, _, err := ws.ReadMessage(); err != nil {
				break
			}
		}

		return nil
	}
}
