/*
 *  MIT License
 *
 * Copyright (c) 2025 Jonas Kaninda
 *
 *  Permission is hereby granted, free of charge, to any person obtaining a copy
 *  of this software and associated documentation files (the "Software"), to deal
 *  in the Software without restriction, including without limitation the rights
 *  to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
 *  copies of the Software, and to permit persons to whom the Software is
 *  furnished to do so, subject to the following conditions:
 *
 *  The above copyright notice and this permission notice shall be included in all
 *  copies or substantial portions of the Software.
 *
 *  THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 *  IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 *  FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 *  AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 *  LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 *  OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
 *  SOFTWARE.
 */

package okapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResponseWriterUnwrap(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := newResponseWriter(rec)
	if got := rw.Unwrap(); got != rec {
		t.Fatalf("Unwrap() = %v, want underlying recorder", got)
	}
}

// TestResponseControllerDeadline checks that handlers can use
// http.ResponseController through okapi's writer to extend the server's
// WriteTimeout for a long-running response.
func TestResponseControllerDeadline(t *testing.T) {
	const writeTimeout = 500 * time.Millisecond

	o := New()
	o.Get("/slow", func(c *Context) error {
		rc := http.NewResponseController(c.ResponseWriter())
		if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return c.String(http.StatusInternalServerError, "SetWriteDeadline: "+err.Error())
		}
		if err := rc.SetReadDeadline(time.Time{}); err != nil {
			return c.String(http.StatusInternalServerError, "SetReadDeadline: "+err.Error())
		}
		time.Sleep(2 * writeTimeout)
		return c.String(http.StatusOK, "done")
	})

	srv := httptest.NewUnstartedServer(o)
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/slow")
	if err != nil {
		t.Fatalf("request failed (write deadline not extended?): %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "done" {
		t.Fatalf("got %d %q, want 200 \"done\"", resp.StatusCode, body)
	}
}
