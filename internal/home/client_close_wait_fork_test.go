package home

import (
	"net"
	"testing"
)

func useLocalCloseWaitTargetFork(t *testing.T, client *Client) {
	t.Helper()
	listener, errListen := net.Listen("tcp", "127.0.0.1:0")
	if errListen != nil {
		t.Fatal(errListen)
	}
	t.Cleanup(func() { _ = listener.Close() })
	client.homeCfg.Host = "127.0.0.1"
	client.homeCfg.Port = listener.Addr().(*net.TCPAddr).Port
	client.seedHost = client.homeCfg.Host
	client.seedPort = client.homeCfg.Port
	t.Cleanup(client.Close)
}
