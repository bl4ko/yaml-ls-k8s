package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"testing"

	"github.com/bl4ko/yaml-ls-k8s/internal/lsp"
)

func writeFrames(t *testing.T, msgs ...string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	for _, m := range msgs {
		if err := lsp.WriteMessage(&buf, []byte(m)); err != nil {
			t.Fatalf("WriteMessage: %v", err)
		}
	}
	return &buf
}

func readAllFrames(t *testing.T, buf *bytes.Buffer) [][]byte {
	t.Helper()
	r := bufio.NewReader(buf)
	var out [][]byte
	for {
		msg, err := lsp.ReadMessage(r)
		if err != nil {
			break
		}
		out = append(out, msg)
	}
	return out
}

func TestInitializeResponseMatchesTrackedIDOnly(t *testing.T) {
	tests := []struct {
		name     string
		initID   string
		otherID  string
		initResp string
		wantSync float64
	}{
		{
			name:     "numeric id",
			initID:   `1`,
			otherID:  `2`,
			initResp: `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"textDocumentSync":2}}}`,
			wantSync: 1,
		},
		{
			name:     "string id",
			initID:   `"init-1"`,
			otherID:  `"other-1"`,
			initResp: `{"jsonrpc":"2.0","id":"init-1","result":{"capabilities":{"textDocumentSync":2}}}`,
			wantSync: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var toServer, toEditor bytes.Buffer
			p := New(nil, log.New(io.Discard, "", 0))
			p.toServer = bufio.NewWriter(&toServer)
			p.toEditor = bufio.NewWriter(&toEditor)

			initReq := `{"jsonrpc":"2.0","id":` + tt.initID + `,"method":"initialize","params":{}}`
			p.fromEditor = bufio.NewReader(writeFrames(t, initReq))
			p.editorToServer()

			serverFrames := readAllFrames(t, &toServer)
			if len(serverFrames) != 1 || string(serverFrames[0]) != initReq {
				t.Fatalf("forwarded editor messages = %q, want [%q]", serverFrames, initReq)
			}

			notification := `{"jsonrpc":"2.0","method":"window/logMessage","params":{"capabilities":{"textDocumentSync":2}}}`
			unrelatedResp := `{"jsonrpc":"2.0","id":` + tt.otherID + `,"result":{"capabilities":{"textDocumentSync":2}}}`
			reusedIDResp := tt.initResp

			p.fromServer = bufio.NewReader(writeFrames(t, notification, unrelatedResp, tt.initResp, reusedIDResp))
			p.serverToEditor()

			editorFrames := readAllFrames(t, &toEditor)
			if len(editorFrames) != 4 {
				t.Fatalf("got %d messages to editor, want 4", len(editorFrames))
			}

			if string(editorFrames[0]) != notification {
				t.Errorf("notification modified:\ngot:  %s\nwant: %s", editorFrames[0], notification)
			}
			if string(editorFrames[1]) != unrelatedResp {
				t.Errorf("unrelated response with matching shape was modified:\ngot:  %s\nwant: %s", editorFrames[1], unrelatedResp)
			}

			var gotInit struct {
				Result struct {
					Capabilities struct {
						TextDocumentSync float64 `json:"textDocumentSync"`
					} `json:"capabilities"`
				} `json:"result"`
			}
			if err := json.Unmarshal(editorFrames[2], &gotInit); err != nil {
				t.Fatalf("unmarshal initialize response: %v", err)
			}
			if gotInit.Result.Capabilities.TextDocumentSync != tt.wantSync {
				t.Errorf("initialize textDocumentSync = %v, want %v", gotInit.Result.Capabilities.TextDocumentSync, tt.wantSync)
			}

			if string(editorFrames[3]) != reusedIDResp {
				t.Errorf("subsequent response reusing consumed id was modified:\ngot:  %s\nwant: %s", editorFrames[3], reusedIDResp)
			}
		})
	}
}

func TestInitializeAndConfigTrackersDoNotCollide(t *testing.T) {
	var toServer, toEditor bytes.Buffer
	p := New(nil, log.New(io.Discard, "", 0))
	p.toServer = bufio.NewWriter(&toServer)
	p.toEditor = bufio.NewWriter(&toEditor)
	p.state.SetSchemas("file:///deploy.yaml", []string{"file:///schema.json"})

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	p.fromEditor = bufio.NewReader(writeFrames(t, initReq))
	p.editorToServer()

	configReq := `{"jsonrpc":"2.0","id":1,"method":"workspace/configuration","params":{"items":[{"section":"yaml"}]}}`
	p.fromServer = bufio.NewReader(writeFrames(t, configReq))
	p.serverToEditor()

	configResp := `{"jsonrpc":"2.0","id":1,"result":[{"schemas":{}}]}`
	p.fromEditor = bufio.NewReader(writeFrames(t, configResp))
	p.editorToServer()

	initResp := `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"textDocumentSync":{"openClose":true,"change":2}}}}`
	p.fromServer = bufio.NewReader(writeFrames(t, initResp))
	p.serverToEditor()

	serverFrames := readAllFrames(t, &toServer)
	if len(serverFrames) != 2 {
		t.Fatalf("got %d messages to server, want 2", len(serverFrames))
	}
	var gotCfg struct {
		Result []struct {
			Schemas map[string]string `json:"schemas"`
		} `json:"result"`
	}
	if err := json.Unmarshal(serverFrames[1], &gotCfg); err != nil {
		t.Fatalf("unmarshal config response: %v", err)
	}
	if len(gotCfg.Result) != 1 || gotCfg.Result[0].Schemas["file:///schema.json"] != "file:///deploy.yaml" {
		t.Errorf("config response schemas = %+v, want injected schema", gotCfg.Result)
	}

	editorFrames := readAllFrames(t, &toEditor)
	if len(editorFrames) != 2 {
		t.Fatalf("got %d messages to editor, want 2", len(editorFrames))
	}
	var gotInit struct {
		Result struct {
			Capabilities struct {
				TextDocumentSync lsp.TextDocumentSyncOptions `json:"textDocumentSync"`
			} `json:"capabilities"`
		} `json:"result"`
	}
	if err := json.Unmarshal(editorFrames[1], &gotInit); err != nil {
		t.Fatalf("unmarshal initialize response: %v", err)
	}
	if gotInit.Result.Capabilities.TextDocumentSync.Change != 1 {
		t.Errorf("initialize textDocumentSync.change = %d, want 1", gotInit.Result.Capabilities.TextDocumentSync.Change)
	}
}
