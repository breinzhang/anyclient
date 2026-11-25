// Package awscfg builds aws.Config values from a profile.AWSConn.
package awscfg

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/brein/awstool/internal/profile"
)

// Build constructs an aws.Config for the given connection.
// LocalStack connections get dummy credentials; the connection's endpoint
// overrides the service base endpoint so all API calls hit it directly.
func Build(ctx context.Context, c profile.AWSConn) (aws.Config, error) {
	region := c.Region
	if region == "" {
		region = "us-east-1"
	}
	opts := []func(*config.LoadOptions) error{config.WithRegion(region)}

	ak, sk, token := c.AccessKeyID, c.SecretAccessKey, c.SessionToken
	if c.IsLocalStack {
		if ak == "" {
			ak = profile.LocalStackAccessKey
		}
		if sk == "" {
			sk = profile.LocalStackSecretKey
		}
	}
	if ak != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(ak, sk, token)))
	}
	if c.EndpointURL != "" {
		opts = append(opts, config.WithBaseEndpoint(c.EndpointURL))
	}
	return config.LoadDefaultConfig(ctx, opts...)
}

// DynamoDBClient builds a DynamoDB client from a connection.
func DynamoDBClient(ctx context.Context, c profile.AWSConn) (*dynamodb.Client, error) {
	cfg, err := Build(ctx, c)
	if err != nil {
		return nil, err
	}
	return dynamodb.NewFromConfig(cfg), nil
}

// S3Client builds an S3 client honouring the connection's path-style switch.
func S3Client(ctx context.Context, c profile.AWSConn) (*s3.Client, error) {
	cfg, err := Build(ctx, c)
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = c.PathStyle
	}), nil
}
