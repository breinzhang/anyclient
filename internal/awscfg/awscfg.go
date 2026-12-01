// Package awscfg builds aws.Config values from a profile.AWSConn.
package awscfg

import (
	"context"
	"fmt"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/brein/awstool/internal/profile"
)

// Build loads the selected AWS profile or applies the connection's manual settings.
// Manual connections can override the endpoint and use dummy LocalStack credentials.
func Build(ctx context.Context, c profile.AWSConn) (aws.Config, error) {
	if c.AWSProfile != "" {
		return buildFromProfile(ctx, c)
	}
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

func buildFromProfile(ctx context.Context, c profile.AWSConn) (aws.Config, error) {
	opts := []func(*config.LoadOptions) error{config.WithSharedConfigProfile(c.AWSProfile)}
	if c.Region != "" {
		opts = append(opts, config.WithRegion(c.Region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return aws.Config{}, fmt.Errorf("load AWS profile %q: %w", c.AWSProfile, err)
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cache, ok := cfg.Credentials.(*aws.CredentialsCache); ok {
		sources := cache.ProviderSources()
		if slices.Contains(sources, aws.CredentialSourceSSO) || slices.Contains(sources, aws.CredentialSourceSSOLegacy) {
			cfg.Credentials = ssoCredentials{cache, c.AWSProfile}
		}
	}
	return cfg, nil
}

type ssoCredentials struct {
	*aws.CredentialsCache
	profile string
}

func (c ssoCredentials) Retrieve(ctx context.Context) (aws.Credentials, error) {
	creds, err := c.CredentialsCache.Retrieve(ctx)
	if err != nil {
		return creds, fmt.Errorf("AWS profile %q: %w. If the SSO session is missing or expired, run aws sso login --profile <profile>", c.profile, err)
	}
	return creds, nil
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
