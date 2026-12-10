// Package objectstore centralizes S3-compatible object storage client construction.
package objectstore

import (
	"context"
	"fmt"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Options struct {
	Endpoint        string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	UsePathStyle    bool
	Timeout         time.Duration
}

func NewS3Client(ctx context.Context, options Options) (*s3.Client, error) {
	if options.Endpoint == "" {
		return nil, fmt.Errorf("object store endpoint is required")
	}
	if options.Region == "" {
		return nil, fmt.Errorf("object store region is required")
	}
	loadCtx := ctx
	cancel := func() {}
	if options.Timeout > 0 {
		loadCtx, cancel = context.WithTimeout(ctx, options.Timeout)
	}
	defer cancel()
	awsCfg, err := awsconfig.LoadDefaultConfig(loadCtx,
		awsconfig.WithRegion(options.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(options.AccessKeyID, options.SecretAccessKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load object store config: %w", err)
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = &options.Endpoint
		o.UsePathStyle = options.UsePathStyle
	})
	return client, nil
}
