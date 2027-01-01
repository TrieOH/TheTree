package storage_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"lib/storage"
)

func open(t *testing.T, endpoint string) *storage.Bucket {
	t.Helper()
	bucket, err := storage.New(storage.Config{Endpoint: endpoint, Bucket: "files", AccessKeyID: "id", SecretAccessKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	return bucket
}

// The signatures are the ones the AWS SDK gave for the same files, at the time
// a synctest starts.
func TestSignaturesAreTheOnesOfAWS(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := open(t, "https://storage.test")
		upload, headers := bucket.UploadURL("forms/1/a", "image/png", 123)
		if len(headers) != 1 || headers["Content-Type"] != "image/png" {
			t.Errorf("the browser has to send %v", headers)
		}
		for address, signature := range map[string]string{
			upload: "e77606d3ae4be26a9f9a7335d1cea9830d2a10b629844de84df0950972190f8c",
			bucket.DownloadURL("forms/1/a", "répons e.pdf"): "9a67f9a4b492116e34aed4f9441eaead277e1a69be5e05843f1616950df096a9",
			bucket.ImageURL("forms/1/a"):                    "fcbf1c5ee2d773e14f0ab855a84958ba923dc8ed00dd8b0c9b6873680604b004",
		} {
			if !strings.HasPrefix(address, "https://storage.test/files/forms/1/a?") || !strings.HasSuffix(address, "&X-Amz-Signature="+signature) {
				t.Errorf("got %s, want the signature %s", address, signature)
			}
		}
	})
}

// Browsers get the public address, and the backend uses the other one.
func TestPublicEndpoint(t *testing.T) {
	inside := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(inside.Close)
	bucket, err := storage.New(storage.Config{Endpoint: inside.URL, PublicEndpoint: "https://public.test/", Bucket: "files"})
	if err != nil {
		t.Fatal(err)
	}
	if got := bucket.ImageURL("a"); !strings.HasPrefix(got, "https://public.test/files/a?") {
		t.Errorf("a browser reads %s", got)
	}
	size, err := bucket.Size(t.Context(), "a")
	if err != nil || size != -1 {
		t.Errorf("a file that isn't there has size %d (%v), want -1", size, err)
	}
	err = bucket.Delete(t.Context(), "a")
	if err != nil {
		t.Errorf("deleting it: %v, want no error", err)
	}
}

// What goes wrong doesn't say the address, which anybody could use.
func TestAStorageThatIsDown(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	_, err := open(t, down.URL).Size(t.Context(), "a")
	if err == nil || strings.Contains(err.Error(), "X-Amz") {
		t.Errorf("err = %v, want one without the address", err)
	}
}

func TestAnEndpointThatIsNoAddress(t *testing.T) {
	for _, endpoint := range []string{"", "localhost:9000", "storage.test", "https://", "ftp://storage.test"} {
		_, err := storage.New(storage.Config{Endpoint: endpoint})
		if err == nil {
			t.Errorf("%q was taken", endpoint)
		}
	}
}
