//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/WenshuaiDev/jl-cloud/shared/platform/kafka"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/objectstore"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/postgres"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/valkey"
)

func eventually(t *testing.T, name string, fn func(context.Context) error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	var err error
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err = fn(ctx)
		cancel()
		if err == nil {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("%s did not become ready: %v", name, err)
}

func TestKafkaSmoke(t *testing.T) {
	client, err := kafka.NewClient(kafka.Config{Brokers: []string{"127.0.0.1:19092"}, ClientID: "integration-smoke"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	expected := []string{
		"iot.raw.v1", "iot.decoded.v1", "iot.normalized.v1", "iot.quarantine.v1",
		"iot.device-event.v1", "iot.command-event.v1", "iot.quality-event.v1", "iot.management-outbox.v1",
	}
	eventually(t, "kafka", func(ctx context.Context) error {
		topics, err := admin.ListTopics(ctx)
		if err != nil {
			return err
		}
		for _, topic := range expected {
			if !topics.Has(topic) {
				return fmt.Errorf("topic %s missing", topic)
			}
		}
		record := &kgo.Record{Topic: "iot.raw.v1", Key: []byte("smoke-tenant:smoke-device"), Value: []byte("kafka smoke")}
		return client.ProduceSync(ctx, record).FirstErr()
	})
}

func TestPostgreSQLSmoke(t *testing.T) {
	var poolErr error
	eventually(t, "postgres", func(ctx context.Context) error {
		pool, err := postgres.NewPool(ctx, postgres.Config{
			DSN:            "postgres://iot:iot-dev-password@127.0.0.1:15432/iot?sslmode=disable",
			ConnectTimeout: time.Second,
		})
		if err != nil {
			return err
		}
		defer pool.Close()
		var one int
		poolErr = pool.QueryRow(ctx, "select 1").Scan(&one)
		if poolErr == nil && one != 1 {
			poolErr = fmt.Errorf("select 1 returned %d", one)
		}
		return poolErr
	})
}

func TestValkeySmoke(t *testing.T) {
	eventually(t, "valkey", func(ctx context.Context) error {
		client, err := valkey.NewClient(ctx, valkey.Config{Addr: "127.0.0.1:16379", DialTimeout: time.Second})
		if err != nil {
			return err
		}
		defer func() { _ = client.Close() }()
		return client.Ping(ctx).Err()
	})
}

func TestS3Smoke(t *testing.T) {
	ctx := context.Background()
	client, err := objectstore.NewS3Client(ctx, objectstore.Config{
		Endpoint: "http://127.0.0.1:18333", Region: "us-east-1",
		AccessKeyID: "dev", SecretAccessKey: "dev", UsePathStyle: true, Timeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	bucket := "iot-smoke"
	key := "smoke/object.txt"
	payload := []byte("iot object storage smoke")
	for _, requiredBucket := range []string{"iot-raw-dev", "iot-files-dev", "iot-exports-dev"} {
		if _, err := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(requiredBucket)}); err != nil {
			t.Fatalf("required development bucket %s missing: %v", requiredBucket, err)
		}
	}
	eventually(t, "seaweedfs s3", func(ctx context.Context) error {
		_, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
		if err != nil {
			// Bucket may already exist across repeated local runs; HeadBucket decides usability.
			if _, headErr := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)}); headErr != nil {
				return err
			}
		}
		return nil
	})
	if _, err := client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(payload)}); err != nil {
		t.Fatal(err)
	}
	out, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(out.Body)
	_ = out.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("object payload mismatch: %q", got)
	}
	if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)}); err != nil {
		t.Fatal(err)
	}
}
