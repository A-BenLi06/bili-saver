package main

import (
	"bili-saver/internal/app"
	"bili-saver/internal/config"
	"testing"
)

func TestInvalidAddResult(t *testing.T) {
	c := config.Defaults()
	c.DataDir = t.TempDir()
	c.Normalize()
	a, err := app.New(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if runAdd(a, []string{"invalid-fixture-input"}) == nil {
		t.Fatal("invalid input succeeded")
	}
}
