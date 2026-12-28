package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"google.golang.org/api/option"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatSecret(t *testing.T) {
	const path = "projects/example/secrets/board-openai"
	const sample = "sk-sample-not-a-credential"
	var encoded string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/"+path+":addVersion", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Payload struct{ Data string } }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Payload.Data != base64.StdEncoding.EncodeToString([]byte(sample)) {
			t.Error("unexpected payload")
		}
		encoded = body.Payload.Data
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("GET /v1/"+path+"/versions/latest:access", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"payload": map[string]string{"data": encoded}})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	store := chatSecret{path, []option.ClientOption{option.WithEndpoint(server.URL + "/"), option.WithoutAuthentication()}}
	if err := store.Save(context.Background(), sample); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Read(context.Background()); err != nil || got != sample {
		t.Fatal("read failed", err)
	}
	invalid := chatSecret{path: path + "/versions/1"}
	if err := invalid.Save(context.Background(), sample); err == nil {
		t.Error("version path accepted")
	}
}
