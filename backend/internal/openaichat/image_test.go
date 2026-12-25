package openaichat

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"testing"

	"scrumboard/internal/kanban"
)

var red, blue = color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}

// testGIF has one 3x2 frame per color.
func testGIF(t *testing.T, colors ...color.Color) []byte {
	t.Helper()
	var g gif.GIF
	for _, c := range colors {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{c}))
		g.Delay = append(g.Delay, 1)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gifTurn(body string, data []byte) kanban.ChatTurn {
	return kanban.ChatTurn{Role: kanban.AIRoleUser, Body: body, Images: []kanban.ChatImage{{MediaType: "image/gif", Data: data}}}
}

// OpenAI takes GIFs only when they do not move, in the history as well as in the new message.
func TestAGIFIsSentAsItsFirstFrame(t *testing.T) {
	items, ok := inputItems([]kanban.ChatTurn{
		gifTurn("前の質問", testGIF(t, red, blue)),
		{Role: kanban.AIRoleAssistant, Body: "答え"},
		gifTurn("", testGIF(t, blue)),
	})
	if !ok || len(items) != 3 {
		t.Fatalf("%v %v", ok, items)
	}
	for i, want := range map[int]color.Color{0: red, 2: blue} {
		parts := items[i].(inputMessage).Content.([]inputPart)
		last := parts[len(parts)-1]
		encoded, found := strings.CutPrefix(last.ImageURL, "data:image/png;base64,")
		if last.Type != "input_image" || last.Detail != "auto" || !found {
			t.Fatalf("%d: %.60v", i, last)
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got := color.RGBAModel.Convert(img.At(2, 1)); got != want || img.Bounds() != image.Rect(0, 0, 3, 2) {
			t.Errorf("%d: %v %v, want %v", i, got, img.Bounds(), want)
		}
	}
}

func TestAGIFThatCannotBeReadIsLeftOut(t *testing.T) {
	size := func(w, h int) []byte {
		data := testGIF(t, red)
		data[6], data[7], data[8], data[9] = byte(w), byte(w>>8), byte(h), byte(h>>8)
		return data
	}
	if _, ok := firstFramePNG(size(2048, 2048)); !ok {
		t.Error("the largest size must be read")
	}
	for name, data := range map[string][]byte{
		"too large": size(2049, 2048),
		"huge":      size(65535, 65535),
		"no size":   size(0, 0),
		"broken":    []byte("GIF89a"),
		"cut":       testGIF(t, red)[:30],
	} {
		for _, body := range []string{"", "質問"} {
			items, _ := inputItems([]kanban.ChatTurn{gifTurn(body, data)})
			parts := items[0].(inputMessage).Content.([]inputPart)
			if last := parts[len(parts)-1]; last != (inputPart{Type: "input_text", Text: gifLeftOut}) || (body != "") != (len(parts) == 2) {
				t.Errorf("%s, body %q: %+v", name, body, parts)
			}
		}
	}
}
