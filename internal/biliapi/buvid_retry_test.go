package biliapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestIndependentReviewBuvidFailureCanRetry(t *testing.T) {
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			w.Write([]byte(`{"code":-503,"message":"transient fixture failure"}`))
			return
		}
		w.Write([]byte(`{"code":0,"data":{"b_3":"recovered","b_4":"recovered"}}`))
	}))
	defer remote.Close()
	api, err := New("", 1, "review")
	if err != nil {
		t.Fatal(err)
	}
	api.SetBase(remote.URL, remote.URL)
	first := api.EnsureBuvid(context.Background())
	second := api.EnsureBuvid(context.Background())
	t.Logf("first_error=%v second_error=%v http_calls=%d buvid_present=%v", first, second, calls.Load(), api.HasCookie("buvid3"))
	if first == nil {
		t.Fatal("fixture failed to inject initial error")
	}
	if second == nil && !api.HasCookie("buvid3") {
		t.Fatalf("transient initialization failure became a permanent false success")
	}
}
