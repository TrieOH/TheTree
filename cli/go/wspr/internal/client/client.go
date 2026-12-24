// Package client is how the wspr command talks to WSPR's API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const maxAnswer = 64 << 20

// ProblemError is the API saying no.
type ProblemError struct {
	Status int
	Detail string
}

func (e *ProblemError) Error() string { return e.Detail }

// httpClient follows no redirect: Go would send X-API-Key along to wherever
// one points.
var httpClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Client calls one WSPR as a logged in person. Token is empty before login.
type Client struct {
	URL   string
	Token string
}

// Call sends body as JSON, when there is one, and reads the answer into out,
// when it isn't nil.
func (c Client) Call(ctx context.Context, method, path string, body, out any) error {
	err := CheckSafe(c.URL)
	if err != nil {
		return err
	}
	var payload io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	header := http.Header{"Content-Type": {"application/json"}}
	if c.Token != "" {
		header.Set("Authorization", "Bearer "+c.Token)
	}
	return send(ctx, method, c.URL+path, header, payload, out)
}

// CheckSafe refuses to send passwords and secrets where others can read them.
func CheckSafe(base string) error {
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	host := u.Hostname()
	local := host == "localhost" || net.ParseIP(host).IsLoopback()
	if u.Scheme == "https" || local || os.Getenv("WSPR_ALLOW_HTTP") == "1" {
		return nil
	}
	return fmt.Errorf("%s isn't HTTPS, so your password and secrets could be read on the way; set WSPR_ALLOW_HTTP=1 to use it anyway", base)
}

func send(ctx context.Context, method, target string, header http.Header, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header = header
	began := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		err = &UnreachableError{req.URL.Scheme + "://" + req.URL.Host, err}
		observed(req, nil, began, err)
		return err
	}
	observed(req, res, began, nil)
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return problem(res, answer)
	}
	if out == nil {
		return nil
	}
	err = json.Unmarshal(answer, out)
	if err != nil {
		return &GarbledError{req.URL.Host, err}
	}
	return nil
}

func problem(res *http.Response, body []byte) error {
	var p struct{ Detail string }
	err := json.Unmarshal(body, &p)
	if err != nil || p.Detail == "" {
		p.Detail = fmt.Sprintf("WSPR couldn't answer: %s from %s", res.Status, res.Request.URL.Host)
		said := strings.TrimSpace(string(body)) // a proxy or Cloudflare, not WSPR
		if said != "" && len(said) < 200 && !strings.ContainsAny(said, "<\n") {
			p.Detail += "\n  It said: " + said
		}
	}
	return &ProblemError{Status: res.StatusCode, Detail: p.Detail}
}

// NormalizeURL makes the same WSPR always have the same URL.
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("the URL has to look like https://wspr.example.com")
	}
	return strings.TrimRight(u.Scheme+"://"+strings.ToLower(u.Host)+u.Path, "/"), nil
}
