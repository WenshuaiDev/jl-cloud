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
	mqtt "github.com/eclipse/paho.mqtt.golang"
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
	client, err := kafka.NewClient(kafka.Options{Brokers: []string{"127.0.0.1:19092"}, ClientID: "integration-smoke"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	expected := []string{
		"iot.normalized.v1", "iot.quarantine.v1",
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
		record := &kgo.Record{Topic: "iot.normalized.v1", Key: []byte("smoke-tenant:smoke-device"), Value: []byte("kafka smoke")}
		return client.ProduceSync(ctx, record).FirstErr()
	})
}

func TestPostgreSQLSmoke(t *testing.T) {
	eventually(t, "postgres", func(ctx context.Context) error {
		pool, err := postgres.NewPool(ctx, postgres.Options{
			DSN:            "postgres://iot:iot-dev-password@127.0.0.1:15432/iot?sslmode=disable",
			ConnectTimeout: time.Second,
		})
		if err != nil {
			return err
		}
		defer pool.Close()
		var serverVersionNum int
		if err := pool.QueryRow(ctx, "select current_setting('server_version_num')::int").Scan(&serverVersionNum); err != nil {
			return err
		}
		if serverVersionNum < 180000 || serverVersionNum >= 190000 {
			return fmt.Errorf("business metadata postgres major version %d, want 18.x", serverVersionNum)
		}
		var timescaleAvailable bool
		if err := pool.QueryRow(ctx, "select exists(select 1 from pg_available_extensions where name = 'timescaledb')").Scan(&timescaleAvailable); err != nil {
			return err
		}
		if timescaleAvailable {
			return fmt.Errorf("business metadata postgres must not be timescale-enabled")
		}
		if _, err := pool.Exec(ctx, "create table if not exists smoke_metadata (id bigint primary key, name text not null)"); err != nil {
			return err
		}
		_, err = pool.Exec(ctx, "drop table smoke_metadata")
		return err
	})
}

func TestTimescaleDBSmoke(t *testing.T) {
	eventually(t, "timescaledb", func(ctx context.Context) error {
		pool, err := postgres.NewPool(ctx, postgres.Options{
			DSN:            "postgres://iot_ts:iot-ts-dev-password@127.0.0.1:15433/iot_ts?sslmode=disable",
			ConnectTimeout: time.Second,
		})
		if err != nil {
			return err
		}
		defer pool.Close()
		var serverVersionNum int
		if err := pool.QueryRow(ctx, "select current_setting('server_version_num')::int").Scan(&serverVersionNum); err != nil {
			return err
		}
		if serverVersionNum < 180000 || serverVersionNum >= 190000 {
			return fmt.Errorf("timescaledb postgres major version %d, want 18.x", serverVersionNum)
		}
		var version string
		if err := pool.QueryRow(ctx, "select extversion from pg_extension where extname = 'timescaledb'").Scan(&version); err != nil {
			return err
		}
		if version != "2.32.2" {
			return fmt.Errorf("timescaledb version %s, want 2.32.2", version)
		}
		if _, err := pool.Exec(ctx, "create table if not exists smoke_hyper (time timestamptz not null, value double precision)"); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, "select create_hypertable('smoke_hyper', by_range('time'), if_not_exists => true)"); err != nil {
			return err
		}
		_, err = pool.Exec(ctx, "drop table smoke_hyper")
		return err
	})
}

func TestMQTTSmoke(t *testing.T) {
	eventually(t, "emqx mqtt", func(ctx context.Context) error {
		received := make(chan string, 1)
		opts := mqtt.NewClientOptions().
			AddBroker("tcp://127.0.0.1:11883").
			SetClientID(fmt.Sprintf("compose-smoke-%d", time.Now().UnixNano())).
			SetCleanSession(true).
			SetConnectTimeout(2 * time.Second).
			SetKeepAlive(10 * time.Second)
		client := mqtt.NewClient(opts)
		connect := client.Connect()
		if !connect.WaitTimeout(3*time.Second) || connect.Error() != nil {
			return fmt.Errorf("connect: %w", connect.Error())
		}
		defer client.Disconnect(250)

		topic := "smoke/loopback"
		subscribe := client.Subscribe(topic, 1, func(_ mqtt.Client, msg mqtt.Message) {
			received <- string(msg.Payload())
		})
		if !subscribe.WaitTimeout(3*time.Second) || subscribe.Error() != nil {
			return fmt.Errorf("subscribe: %w", subscribe.Error())
		}
		publish := client.Publish(topic, 1, false, "mqtt smoke")
		if !publish.WaitTimeout(3*time.Second) || publish.Error() != nil {
			return fmt.Errorf("publish: %w", publish.Error())
		}
		select {
		case payload := <-received:
			if payload != "mqtt smoke" {
				return fmt.Errorf("payload %q", payload)
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
			return fmt.Errorf("timed out waiting for loopback message")
		}
	})
}

func TestValkeySmoke(t *testing.T) {
	eventually(t, "valkey", func(ctx context.Context) error {
		client, err := valkey.NewClient(ctx, valkey.Options{Addr: "127.0.0.1:16379", DialTimeout: time.Second})
		if err != nil {
			return err
		}
		defer func() { _ = client.Close() }()
		return client.Ping(ctx).Err()
	})
}

func TestS3Smoke(t *testing.T) {
	ctx := context.Background()
	client, err := objectstore.NewS3Client(ctx, objectstore.Options{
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
