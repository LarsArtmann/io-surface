// Client-flow fixture half (GitHub #2): the three ways a client reaches its
// first request. This file is never compiled; the extractor only parses it.
// Every finding of this tree is byte-pinned by the lint goldens, so a new
// shape goes into a NEW file like this one — never above a pinned line.
package main

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

// constructorWithoutTimeout is the miss the literal-only rule could not see:
// oauth2.NewClient hands back a client with no Timeout, nothing sets one, and
// the request below is unbounded.
func constructorWithoutTimeout(ctx context.Context, src oauth2.TokenSource, url string) (*http.Response, error) {
	client := oauth2.NewClient(ctx, src)

	return client.Get(url)
}

// constructorWithTimeout bounds the constructor's bare client before its
// first request: the Timeout assignment precedes the call.
func constructorWithTimeout(ctx context.Context, src oauth2.TokenSource, url string) (*http.Response, error) {
	client := oauth2.NewClient(ctx, src)
	client.Timeout = 10 * time.Second

	return client.Get(url)
}

// literalWithAssignedTimeout builds the client without a Timeout field and
// sets it before the first request: the client that reaches the network is
// bounded.
func literalWithAssignedTimeout(url string) (*http.Response, error) {
	client := &http.Client{}
	client.Timeout = 10 * time.Second

	return client.Get(url)
}
