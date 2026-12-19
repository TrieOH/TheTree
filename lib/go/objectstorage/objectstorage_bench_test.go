package objectstorage

import (
	"context"
	"testing"
	"time"
)

func BenchmarkPresignedPutObject(b *testing.B) {
	ctx := context.Background()
	client, err := New(ctx, Config{
		Endpoint:  "localhost:9000",
		AccessKey: "minioadmin",
		SecretKey: "minioadmin",
		UseSSL:    false,
		Region:    "us-east-1",
	})
	if err != nil {
		b.Fatalf("New: %v", err)
	}

	// Warmup
	_, err = client.PresignedPutObject(ctx, "uploads", "events/banner.png", 15*time.Minute)
	if err != nil {
		b.Fatalf("PresignedPutObject: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, err := client.PresignedPutObject(ctx, "uploads", "events/banner.png", 15*time.Minute)
		if err != nil {
			b.Fatal(err)
		}
	}
}
