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
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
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

// Lifetime is how long a signed address works.
const Lifetime = 10 * time.Minute

const (
	region   = "auto" // R2 has one, and others ignore it
	unsigned = "UNSIGNED-PAYLOAD"
	expires  = "X-Amz-Expires"
	// imageLifetime is longer: people take their time on a page.
	imageLifetime = 24 * time.Hour
	timeout       = 10 * time.Second
)

type Bucket struct {
	Config

	signer *v4.Signer
	client *http.Client
}

func New(cfg Config) *Bucket {
	if cfg.PublicEndpoint == "" {
		cfg.PublicEndpoint = cfg.Endpoint
	}
	return &Bucket{
		Config: cfg,
		signer: v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true }),
		client: &http.Client{Timeout: timeout},
	}
}

func (b *Bucket) sign(ctx context.Context, endpoint, method, key string, query url.Values, headers map[string]string) (string, error) {
	if !query.Has(expires) {
		query.Set(expires, strconv.Itoa(int(Lifetime.Seconds())))
	}
	address := strings.TrimRight(endpoint, "/") + "/" + b.Bucket + "/" + key + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return "", err
	}
	for name, value := range headers {
		if name == "Content-Length" {
			req.ContentLength, err = strconv.ParseInt(value, 10, 64)
			if err != nil {
				return "", err
			}
			continue
		}
		req.Header.Set(name, value)
	}
	signed, _, err := b.signer.PresignHTTP(ctx, aws.Credentials{AccessKeyID: b.AccessKeyID, SecretAccessKey: b.SecretAccessKey},
		req, unsigned, "s3", region, time.Now())
	return signed, err
}

// UploadURL is where a browser sends one file, and the headers it has to send.
// Both the type and the size are signed, so nothing else is taken.
func (b *Bucket) UploadURL(ctx context.Context, key, contentType string, size int64) (address string, headers map[string]string, err error) {
	headers = map[string]string{"Content-Type": contentType}
	address, err = b.sign(ctx, b.PublicEndpoint, http.MethodPut, key, url.Values{}, map[string]string{
		"Content-Type": contentType, "Content-Length": strconv.FormatInt(size, 10),
	})
	return address, headers, err
}

// DownloadURL is where a browser reads one file. It's always saved and never
// shown, so a page someone uploaded can't run.
func (b *Bucket) DownloadURL(ctx context.Context, key, name string) (string, error) {
	return b.sign(ctx, b.PublicEndpoint, http.MethodGet, key, url.Values{
		"response-content-disposition": {"attachment; filename*=UTF-8''" + url.PathEscape(name)},
		"response-content-type":        {"application/octet-stream"},
	}, nil)
}

// ImageURL is where a browser shows one picture. The type was checked when it
// was sent, so it's one of a few that can't run anything.
func (b *Bucket) ImageURL(ctx context.Context, key string) (string, error) {
	return b.sign(ctx, b.PublicEndpoint, http.MethodGet, key, url.Values{expires: {strconv.Itoa(int(imageLifetime.Seconds()))}}, nil)
}

// ErrStorage is a storage that didn't do what it was asked.
var ErrStorage = errors.New("storage")

// do is the status and the length a request answers with.
func (b *Bucket) do(ctx context.Context, method, key string) (status int, length int64, err error) {
	address, err := b.sign(ctx, b.Endpoint, method, key, url.Values{}, nil)
	if err != nil {
		return 0, 0, err
	}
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
