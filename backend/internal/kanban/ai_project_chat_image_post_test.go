package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestDecodeProjectChatRequestImageIds(t *testing.T) {
	h := handler{messageMax: maxAIChatMessageLen}
	cases := []struct {
		name string
		body string
		ok   bool
	}{
		{"empty no images", `{"message":""}`, false},
		{"images only", `{"message":"","imageIds":[1]}`, true},
		{"too many", `{"message":"hi","imageIds":[1,2,3,4,5]}`, false},
		{"dup", `{"message":"hi","imageIds":[1,1]}`, false},
		{"replace with images", `{"message":"hi","conversationId":1,"replaceFromMessageId":2,"imageIds":[1]}`, false},
		{"text and image", `{"message":"see","imageIds":[3]}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			_, ok := h.decodeProjectChatRequest(w, r)
			if ok != tc.ok {
				t.Fatalf("ok=%v want %v body=%s", ok, tc.ok, w.Body.String())
			}
			if !tc.ok && w.Code != http.StatusBadRequest {
				t.Fatalf("code=%d want 400", w.Code)
			}
		})
	}
}

func TestPostProjectAIChatWithImageIds(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithAIChat(&fakeProjectChatter{fn: answers("ok", 1, 1)}))

	up := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", pngBytes(), HandlerTestSessionID)
	urec := httptest.NewRecorder()
	h.ServeHTTP(urec, up)
	if urec.Code != http.StatusCreated {
		t.Fatalf("upload=%d %s", urec.Code, urec.Body.String())
	}
	var uploaded ProjectAIChatImage
	if err := json.Unmarshal(urec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}

	body := `{"message":"","imageIds":[` + strconv.FormatInt(uploaded.ID, 10) + `]}`
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", body)
	if w.Code != http.StatusOK {
		t.Fatalf("chat=%d %s", w.Code, w.Body.String())
	}
	var out projectChatReply
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Messages) < 2 {
		t.Fatalf("messages=%+v", out.Messages)
	}
	userMsg := out.Messages[len(out.Messages)-2]
	if userMsg.Role != AIRoleUser || len(userMsg.Images) != 1 || userMsg.Images[0].ID != uploaded.ID {
		t.Fatalf("userMsg=%+v", userMsg)
	}
	asst := out.Messages[len(out.Messages)-1]
	if len(asst.Images) != 0 {
		t.Fatalf("assistant images=%+v", asst.Images)
	}
}

func TestPostProjectAIChatRejectsUnknownImageIds(t *testing.T) {
	h := NewHandler(fresh(), WithAIChat(&fakeProjectChatter{fn: answers("ok", 1, 1)}))
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", `{"message":"hi","imageIds":[999]}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}
