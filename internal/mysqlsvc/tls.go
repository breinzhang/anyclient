package mysqlsvc

import (
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"fmt"
	"sync"

	"github.com/go-sql-driver/mysql"

	"github.com/brein/awstool/internal/profile"
)

const awsRDSTLSConfigName = "anyclient-aws-rds"

//go:embed certs/rds-global-bundle.pem
var awsRDSBundlePEM []byte

var (
	registerRDSTLSOnce sync.Once
	registerRDSTLSErr  error
)

func ensureAWSRDSTLSRegistered() error {
	registerRDSTLSOnce.Do(func() {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if ok := pool.AppendCertsFromPEM(awsRDSBundlePEM); !ok {
			registerRDSTLSErr = fmt.Errorf("failed to parse embedded AWS RDS CA bundle")
			return
		}
		registerRDSTLSErr = mysql.RegisterTLSConfig(awsRDSTLSConfigName, &tls.Config{
			MinVersion: tls.VersionTLS12,
			RootCAs:    pool,
		})
	})
	return registerRDSTLSErr
}

// resolveTLSConfig maps a connection's TLSMode into a go-sql-driver/mysql
// TLSConfig value, enforcing TLS for AWS RDS/Aurora IAM authentication.
func resolveTLSConfig(c profile.MySQLConn) (string, error) {
	mode := c.TLSMode
	if c.AuthMode == "iam" {
		// AWS RDS / Aurora IAM authentication requires TLS.
		if mode == "" || mode == "false" || mode == "preferred" {
			mode = "aws-rds"
		}
	} else if mode == "" {
		if c.IsAurora {
			mode = "aws-rds"
		} else {
			mode = "preferred"
		}
	}

	switch mode {
	case "false":
		return "false", nil
	case "preferred":
		return "preferred", nil
	case "skip-verify":
		return "skip-verify", nil
	case "true":
		return "true", nil
	case "aws-rds":
		if err := ensureAWSRDSTLSRegistered(); err != nil {
			return "", err
		}
		return awsRDSTLSConfigName, nil
	default:
		return "", fmt.Errorf("unsupported TLS mode %q", mode)
	}
}
