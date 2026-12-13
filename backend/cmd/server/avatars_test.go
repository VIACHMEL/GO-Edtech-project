package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestAvatarPhoto(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 500, 310))); err != nil {
		t.Fatal(err)
	}
	data, err := avatarPhoto(append(b.Bytes(), []byte("private-metadata")...))
	if err != nil || bytes.Contains(data, []byte("private-metadata")) {
		t.Fatal("invalid conversion")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 256 || cfg.Height != 256 {
		t.Fatal(cfg, err)
	}
	if _, err := avatarPhoto([]byte("<svg/>")); err == nil {
		t.Fatal("unexpected format accepted")
	}
}
