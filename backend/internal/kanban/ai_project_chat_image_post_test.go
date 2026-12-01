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
	chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	h := NewHandler(repo, WithAIChat(chatter))
	png := pngBytes()

	up := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", png, HandlerTestSessionID)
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
	if chatter.callCount() != 1 || len(chatter.turns) != 1 {
		t.Fatalf("model calls=%d turns=%d", chatter.callCount(), len(chatter.turns))
	}
	last := chatter.turns[0][len(chatter.turns[0])-1]
	if last.Role != AIRoleUser || len(last.Images) != 1 || last.Images[0].MediaType != "image/png" {
		t.Fatalf("model turn=%+v", last)
	}
	if string(last.Images[0].Data) != string(png) {
		t.Fatalf("model image bytes mismatch len=%d", len(last.Images[0].Data))
	}
}

func TestPostProjectAIChatHistoryImagesOnlyLastUser(t *testing.T) {
	repo := fresh()
	chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	h := NewHandler(repo, WithAIChat(chatter))

	upload := func() ProjectAIChatImage {
		t.Helper()
		up := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", pngBytes(), HandlerTestSessionID)
		urec := httptest.NewRecorder()
		h.ServeHTTP(urec, up)
		if urec.Code != http.StatusCreated {
			t.Fatalf("upload=%d %s", urec.Code, urec.Body.String())
		}
		var img ProjectAIChatImage
		if err := json.Unmarshal(urec.Body.Bytes(), &img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	post := func(msg string, convID, imageID int64) int64 {
		t.Helper()
		body := `{"message":` + strconv.Quote(msg) + `,"imageIds":[` + strconv.FormatInt(imageID, 10) + `]`
		if convID > 0 {
			body += `,"conversationId":` + strconv.FormatInt(convID, 10)
		}
		body += `}`
		w := request(h, http.MethodPost, "/api/projects/1/ai-chat", body)
		if w.Code != http.StatusOK {
			t.Fatalf("chat=%d %s", w.Code, w.Body.String())
		}
		var out projectChatReply
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Conversation.ID
	}

	convID := post("first", 0, upload().ID)
	convID = post("second", convID, upload().ID)
	_ = post("third", convID, upload().ID)
	if chatter.callCount() != 3 {
		t.Fatalf("calls=%d", chatter.callCount())
	}
	turns := chatter.turns[2]
	var pastWithImages []int
	for i, turn := range turns {
		if turn.Role != AIRoleUser {
			continue
		}
		if i == len(turns)-1 {
			if len(turn.Images) != 1 {
				t.Fatalf("current images=%d", len(turn.Images))
			}
			continue
		}
		pastWithImages = append(pastWithImages, len(turn.Images))
	}
	// Two past user turns existed with images; only the newest past keeps them (N=1).
	if len(pastWithImages) != 2 || pastWithImages[0] != 0 || pastWithImages[1] != 1 {
		t.Fatalf("past image counts=%v turns=%+v", pastWithImages, turns)
	}
}

func TestPostProjectAIChatRejectsUnknownImageIds(t *testing.T) {
	h := NewHandler(fresh(), WithAIChat(&fakeProjectChatter{fn: answers("ok", 1, 1)}))
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", `{"message":"hi","imageIds":[999]}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestPostProjectAIChatRejectsAlreadyLinkedImageIds(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithAIChat(&fakeProjectChatter{fn: answers("ok", 1, 1)}))
	up := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", pngBytes(), HandlerTestSessionID)
	urec := httptest.NewRecorder()
	h.ServeHTTP(urec, up)
	var uploaded ProjectAIChatImage
	if err := json.Unmarshal(urec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	body := `{"message":"once","imageIds":[` + strconv.FormatInt(uploaded.ID, 10) + `]}`
	if w := request(h, http.MethodPost, "/api/projects/1/ai-chat", body); w.Code != http.StatusOK {
		t.Fatalf("first=%d %s", w.Code, w.Body.String())
	}
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", body)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("reuse linked id=%d body=%s", w.Code, w.Body.String())
	}
}

func TestUserMessageIDsForPastModelImagesKeepsLastOnly(t *testing.T) {
	msgs := []ProjectAIMessage{
		{ID: 1, Role: AIRoleUser}, {ID: 2, Role: AIRoleAssistant},
		{ID: 3, Role: AIRoleUser}, {ID: 4, Role: AIRoleAssistant},
		{ID: 5, Role: AIRoleUser}, {ID: 6, Role: AIRoleAssistant},
	}
	got := userMessageIDsForPastModelImages(msgs, 3, 1)
	if len(got) != 1 || got[0] != 5 {
		t.Fatalf("got=%v", got)
	}
}
