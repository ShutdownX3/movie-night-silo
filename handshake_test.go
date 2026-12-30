package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
	hashiplugin "github.com/hashicorp/go-plugin"
)

// This launches the real release binary using the same SDK handshake as Silo.
// It is not a full Silo instance; auth context is provided by the test host.
func TestPluginHandshake(t *testing.T) {
	binary := os.Getenv("MOVIE_NIGHT_BINARY")
	if binary == "" {
		t.Skip("set MOVIE_NIGHT_BINARY to an amd64 release binary")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	client := hashiplugin.NewClient(&hashiplugin.ClientConfig{
		HandshakeConfig:  sdkruntime.HandshakeConfig(),
		Plugins:          sdkruntime.DefaultPluginSet(sdkruntime.CapabilityServers{}),
		Cmd:              exec.Command(binary),
		AllowedProtocols: []hashiplugin.Protocol{hashiplugin.ProtocolGRPC},
		StartTimeout:     15 * time.Second,
	})
	defer client.Kill()
	rpc, err := client.Client()
	if err != nil {
		t.Fatal(err)
	}
	dispensed, err := rpc.Dispense(sdkruntime.PluginSetName)
	if err != nil {
		t.Fatal(err)
	}
	plugin, ok := dispensed.(*sdkruntime.Client)
	if !ok {
		t.Fatalf("unexpected client %T", dispensed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m, err := plugin.Runtime().GetManifest(ctx, &pluginv1.GetManifestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if m.GetManifest().GetVersion() != version || m.GetManifest().GetPluginId() != "community.movie-night" {
		t.Fatal("manifest identity mismatch")
	}
	if !strings.HasSuffix(m.GetManifest().GetChecksum(), hex.EncodeToString(sum[:])) {
		t.Fatal("binary checksum mismatch")
	}
	for _, tc := range []struct {
		headers map[string]string
		status  int32
		want    string
	}{
		{nil, 401, "Sign in"},
		{map[string]string{"X-Silo-User-Id": "7", "X-Silo-User-Name": "Alex", "X-Silo-Profile-Id": "p1", "X-Silo-Profile-Name": "Jamie"}, 200, "Jamie"},
	} {
		res, err := plugin.HttpRoutes().Handle(ctx, &pluginv1.HandleHTTPRequest{Method: "GET", Path: "/movie-night", Headers: tc.headers})
		if err != nil {
			t.Fatal(err)
		}
		if res.GetStatusCode() != tc.status || !strings.Contains(string(res.GetBody()), tc.want) {
			t.Fatalf("unexpected status %v", res.GetStatusCode())
		}
	}
}
