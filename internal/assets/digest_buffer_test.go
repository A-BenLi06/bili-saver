package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDigestWorkspacePreservesIdentityAndCancellation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "input")
	for _, size := range []int{0, 3, 1024 * 1024} {
		body := make([]byte, size)
		for i := range body {
			body[i] = byte(i)
		}
		if err := os.WriteFile(p, body, 0600); err != nil {
			t.Fatal(err)
		}
		want := sha256.Sum256(body)
		for _, bufferSize := range []int{1, 257, 256 * 1024} {
			hash, n, err := DigestWithBuffer(context.Background(), p, make([]byte, bufferSize))
			if err != nil || n != int64(size) || hash != hex.EncodeToString(want[:]) {
				t.Fatal("workspace changed content identity", size, bufferSize, hash, n, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := DigestWithBuffer(ctx, p, make([]byte, 1024)); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation was lost", err)
	}
	if _, _, err := DigestWithBuffer(context.Background(), p, nil); err == nil {
		t.Fatal("accepted empty workspace")
	}
}
