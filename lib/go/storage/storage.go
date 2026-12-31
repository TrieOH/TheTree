// Package storage keeps files in a private S3 bucket, which is Cloudflare R2
// in production. Nobody reads or writes there without an address that was
// signed for one file and a few minutes.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Config struct {
	// Endpoint is the storage's address, without the bucket.
	Endpoint string `env:"S3_ENDPOINT,required"`
	// PublicEndpoint is how a browser reaches it, when that's another address.
	PublicEndpoint  string `env:"S3_PUBLIC_ENDPOINT"`
	Bucket          string `env:"S3_BUCKET,required"`
	AccessKeyID     string `env:"S3_ACCESS_KEY_ID,required"`
	SecretAccessKey string `env:"S3_SECRET_ACCESS_KEY,required"`
}

const (
	// Lifetime is how long a signed address works.
	Lifetime = 10 * time.Minute
	// imageLifetime is longer: people take their time on a page.
	imageLifetime = 24 * time.Hour
	timeout       = 10 * time.Second
)

// Bucket signs addresses for the files of one bucket. Signing asks nobody, so
// it's fast and can't fail.
type Bucket struct {
	name             string
	endpoint, public *url.URL
	signer           signer
	client           *http.Client
}

// New is the bucket of a config. It fails when an endpoint isn't an address.
func New(cfg Config) (*Bucket, error) {
	endpoint, err := parse(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	public := endpoint
	if cfg.PublicEndpoint != "" {
		public, err = parse(cfg.PublicEndpoint)
		if err != nil {
			return nil, err
		}
	}
	return &Bucket{
		name: cfg.Bucket, endpoint: endpoint, public: public,
		signer: signer{keyID: cfg.AccessKeyID, secret: cfg.SecretAccessKey},
		client: &http.Client{Timeout: timeout},
	}, nil
}

func parse(endpoint string) (*url.URL, error) {
	address, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	if address.Scheme != "http" && address.Scheme != "https" || address.Host == "" {
		return nil, fmt.Errorf("%w: the endpoint %q isn't an http address", ErrStorage, endpoint)
	}
	return address, nil
}

// UploadURL is where a browser sends one file, and the headers it has to send.
// Both the type and the size are signed, so nothing else is taken.
func (b *Bucket) UploadURL(key, contentType string, size int64) (address string, headers map[string]string) {
	return b.signer.sign(request{
		method: http.MethodPut, endpoint: b.public, path: b.name + "/" + key, lifetime: Lifetime,
		headers: map[string]string{"content-type": contentType, "content-length": strconv.FormatInt(size, 10)},
	}, time.Now()), map[string]string{"Content-Type": contentType}
}

// DownloadURL is where a browser reads one file. It's always saved and never
// shown, so a page someone uploaded can't run.
func (b *Bucket) DownloadURL(key, name string) string {
	return b.signer.sign(request{
		method: http.MethodGet, endpoint: b.public, path: b.name + "/" + key, lifetime: Lifetime,
		query: url.Values{
			"response-content-disposition": {"attachment; filename*=UTF-8''" + escape(name)},
			"response-content-type":        {"application/octet-stream"},
		},
	}, time.Now())
}

// ImageURL is where a browser shows one picture. The type was checked when it
// was sent, so it's one of a few that can't run anything.
func (b *Bucket) ImageURL(key string) string {
	return b.signer.sign(request{method: http.MethodGet, endpoint: b.public, path: b.name + "/" + key, lifetime: imageLifetime}, time.Now())
}

// ErrStorage is a storage that didn't do what it was asked.
var ErrStorage = errors.New("storage")

// do is the status and the length a request answers with.
func (b *Bucket) do(ctx context.Context, method, key string) (status int, length int64, err error) {
	address := b.signer.sign(request{method: method, endpoint: b.endpoint, path: b.name + "/" + key, lifetime: Lifetime}, time.Now())
	req, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return 0, 0, err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %s", ErrStorage, method) // its own error has the signed address in it
	}
	_ = res.Body.Close()
	return res.StatusCode, res.ContentLength, nil
}

// Size is how large a file is, or -1 when it isn't there.
func (b *Bucket) Size(ctx context.Context, key string) (int64, error) {
	status, length, err := b.do(ctx, http.MethodHead, key)
	switch {
	case err != nil:
		return 0, err
	case status == http.StatusNotFound:
		return -1, nil
	case status != http.StatusOK:
		return 0, fmt.Errorf("%w: HEAD answered %d", ErrStorage, status)
	}
	return length, nil
}

// Delete deletes a file. One that isn't there is fine.
func (b *Bucket) Delete(ctx context.Context, key string) error {
	status, _, err := b.do(ctx, http.MethodDelete, key)
	if err != nil {
		return err
	}
	if status >= http.StatusMultipleChoices && status != http.StatusNotFound {
		return fmt.Errorf("%w: DELETE answered %d", ErrStorage, status)
	}
	return nil
}
