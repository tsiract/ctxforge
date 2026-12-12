package rag

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// PlainOCRWarning explains exactly what the local image-to-text engine can and
// cannot do, so a user does not mistake it for a vision model that can explain
// what an interface looks like.
const PlainOCRWarning = "Image → text (local OCR) extracts visible characters only. It cannot " +
	"describe layout, colors, controls, states or intent, so it is not suitable for explaining how a UI looks. " +
	"Choose the configured vision model when you need a description instead of raw text."

// OCRPlainAvailable reports whether the local image-to-text engine is installed.
func OCRPlainAvailable() bool {
	_, err := exec.LookPath("tesseract")
	return err == nil
}

// OCRPlain extracts text from a base64-encoded image using the local tesseract
// engine. It never sends the image anywhere.
func OCRPlain(ctx context.Context, b64 string) (string, error) {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return "", fmt.Errorf("local image-to-text needs tesseract on PATH; install it or use the vision model")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", fmt.Errorf("decode image: %w", err)
	}
	tmp, err := os.CreateTemp("", "ctxforge-ocr-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return "", err
	}
	tmp.Close()

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, tmp.Name(), "stdout").Output()
	if err != nil {
		return "", fmt.Errorf("tesseract failed: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
