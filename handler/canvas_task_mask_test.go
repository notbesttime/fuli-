package handler

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"
)

func TestStripCanvasTaskMultipartKeepsMask(t *testing.T) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	_ = writer.WriteField("_canvas_endpoint", "/images/edits")
	_ = writer.WriteField("_canvas_source", "canvas")
	_ = writer.WriteField("model", "gpt-image-2")
	_ = writer.WriteField("prompt", "make the rose blue")
	imagePart, _ := writer.CreateFormFile("image", "ref.png")
	_, _ = imagePart.Write([]byte("fake-image-bytes"))
	maskPart, _ := writer.CreateFormFile("mask", "mask.png")
	_, _ = maskPart.Write([]byte("fake-mask-bytes"))
	_ = writer.Close()

	body, contentType, meta, err := stripCanvasTaskMultipartFields(buffer.Bytes(), writer.FormDataContentType(), false)
	if err != nil {
		t.Fatalf("strip failed: %v", err)
	}
	if meta["_canvas_endpoint"] != "/images/edits" {
		t.Fatalf("endpoint meta lost: %+v", meta)
	}
	text := string(body)
	if !strings.Contains(text, "name=\"mask\"") {
		t.Fatalf("mask field was stripped: %s", text)
	}
	if !strings.Contains(text, "name=\"image\"") {
		t.Fatalf("image field missing: %s", text)
	}
	if strings.Contains(text, "_canvas_endpoint") {
		t.Fatalf("_canvas_ fields should be removed")
	}
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		t.Fatalf("unexpected content type %q", contentType)
	}
}
