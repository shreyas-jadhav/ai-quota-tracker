package server

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"rsc.io/qr"
)

// BuildPairingPayload constructs the JSON payload encoded into the terminal QR code for Mobile/Web UI pairing.
func BuildPairingPayload(port int, token string) (string, string) {
	ip := detectLANIP()
	url := fmt.Sprintf("http://%s:%d", ip, port)
	payload, _ := json.Marshal(map[string]string{
		"name":  "aiq",
		"url":   url,
		"token": token,
	})
	return url, string(payload)
}

// RenderTerminalQR encodes text as a compact Unicode half-block QR code for terminal display.
func RenderTerminalQR(text string) (string, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	border := 2
	total := code.Size + border*2

	pixel := func(x, y int) bool {
		cx, cy := x-border, y-border
		if cx < 0 || cy < 0 || cx >= code.Size || cy >= code.Size {
			return false
		}
		return code.Black(cx, cy)
	}

	for y := 0; y < total; y += 2 {
		sb.WriteString("  ")
		for x := 0; x < total; x++ {
			top := pixel(x, y)
			bot := false
			if y+1 < total {
				bot = pixel(x, y+1)
			}
			switch {
			case top && bot:
				sb.WriteRune('█')
			case top && !bot:
				sb.WriteRune('▀')
			case !top && bot:
				sb.WriteRune('▄')
			default:
				sb.WriteRune(' ')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}

func detectLANIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if v4 := ipnet.IP.To4(); v4 != nil {
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}
