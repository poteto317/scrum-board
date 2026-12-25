package openaichat

import (
	"bytes"
	"encoding/base64"
	"image/gif"
	"image/png"

	"scrumboard/internal/kanban"
)

// maxGIFPixels bounds the memory for one frame: a header of a few bytes can claim 65535x65535.
const maxGIFPixels = 2048 * 2048

// gifLeftOut tells the model about a GIF it does not get.
const gifLeftOut = "GIF画像を1枚省きました（読み取れないか、大きすぎます）。"

// imagePart is the input part for one image. OpenAI takes GIFs only when they do not move, so the
// first frame is sent, which is also what Claude looks at.
func imagePart(img kanban.ChatImage) inputPart {
	mediaType, data := img.MediaType, img.Data
	if mediaType == "image/gif" {
		frame, ok := firstFramePNG(data)
		if !ok {
			return inputPart{Type: "input_text", Text: gifLeftOut}
		}
		mediaType, data = "image/png", frame
	}
	url := "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(data)
	return inputPart{Type: "input_image", ImageURL: url, Detail: "auto"}
}

// firstFramePNG returns the first frame of a GIF as a PNG; ok is false when the GIF is broken or
// larger than maxGIFPixels.
func firstFramePNG(data []byte) (out []byte, ok bool) {
	// The size is checked first: Decode allocates the frame before it reads any pixel.
	size, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil || size.Width*size.Height > maxGIFPixels {
		return nil, false
	}
	frame, err := gif.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, frame); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}
