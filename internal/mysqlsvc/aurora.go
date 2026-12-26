package mysqlsvc

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/rds/auth"
	"github.com/aws/aws-sdk-go-v2/service/rds"

	"github.com/brein/awstool/internal/awscfg"
	"github.com/brein/awstool/internal/profile"
)

// AuroraCluster describes a discovered Amazon Aurora MySQL cluster.
type AuroraCluster struct {
	Identifier     string `json:"identifier"`
	Engine         string `json:"engine"`
	EngineVersion  string `json:"engineVersion"`
	Status         string `json:"status"`
	Endpoint       string `json:"endpoint"`
	ReaderEndpoint string `json:"readerEndpoint,omitempty"`
	Port           int    `json:"port"`
	DatabaseName   string `json:"databaseName,omitempty"`
	MasterUsername string `json:"masterUsername,omitempty"`
	IAMAuthEnabled bool   `json:"iamAuthEnabled"`
	MembersCount   int    `json:"membersCount"`
}

// AuroraInstance describes one writer or reader node in an Aurora cluster.
type AuroraInstance struct {
	ServerID     string  `json:"serverId"`
	Role         string  `json:"role"` // WRITER | READER
	ReplicaLagMs float64 `json:"replicaLagMs"`
	CPU          float64 `json:"cpu"`
	SessionID    string  `json:"sessionId,omitempty"`
}

func buildAWSConfig(ctx context.Context, c profile.MySQLConn) (aws.Config, error) {
	return awscfg.Build(ctx, profile.AWSConn{
		Name:            c.Name,
		Region:          c.Region,
		AWSProfile:      c.AWSProfile,
		AccessKeyID:     c.AccessKeyID,
		SecretAccessKey: c.SecretAccessKey,
		SessionToken:    c.SessionToken,
	})
}

func buildAuroraIAMToken(ctx context.Context, c profile.MySQLConn, host string, port int) (string, error) {
	cfg, err := buildAWSConfig(ctx, c)
	if err != nil {
		return "", fmt.Errorf("load AWS credentials for IAM auth: %w", err)
	}
	region := c.Region
	if region == "" {
		region = cfg.Region
	}
	if region == "" {
		return "", fmt.Errorf("AWS region is required for IAM authentication")
	}
	endpoint := net.JoinHostPort(host, strconv.Itoa(port))
	token, err := auth.BuildAuthToken(ctx, endpoint, region, c.Username, cfg.Credentials)
	if err != nil {
		return "", fmt.Errorf("build Aurora IAM auth token: %w", err)
	}
	return token, nil
}

// DiscoverAuroraClusters lists Amazon Aurora MySQL-compatible DB clusters in
// the AWS account/region specified by the connection's AWS credentials.
func (s *Service) DiscoverAuroraClusters(c profile.MySQLConn) ([]AuroraCluster, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	cfg, err := buildAWSConfig(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}
	client := rds.NewFromConfig(cfg)
	paginator := rds.NewDescribeDBClustersPaginator(client, &rds.DescribeDBClustersInput{})

	var clusters []AuroraCluster
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe Aurora clusters: %w", err)
		}
		for _, cl := range page.DBClusters {
			engine := aws.ToString(cl.Engine)
			if !isAuroraMySQLEngine(engine) {
				continue
			}
			port := int(aws.ToInt32(cl.Port))
			if port == 0 {
				port = 3306
			}
			clusters = append(clusters, AuroraCluster{
				Identifier:     aws.ToString(cl.DBClusterIdentifier),
				Engine:         engine,
				EngineVersion:  aws.ToString(cl.EngineVersion),
				Status:         aws.ToString(cl.Status),
				Endpoint:       aws.ToString(cl.Endpoint),
				ReaderEndpoint: aws.ToString(cl.ReaderEndpoint),
				Port:           port,
				DatabaseName:   aws.ToString(cl.DatabaseName),
				MasterUsername: aws.ToString(cl.MasterUsername),
				IAMAuthEnabled: aws.ToBool(cl.IAMDatabaseAuthenticationEnabled),
				MembersCount:   len(cl.DBClusterMembers),
			})
		}
	}
	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].Identifier < clusters[j].Identifier
	})
	return clusters, nil
}

func isAuroraMySQLEngine(engine string) bool {
	e := strings.ToLower(strings.TrimSpace(engine))
	return e == "aurora" || e == "aurora-mysql"
}

func detectAuroraVersion(ctx context.Context, db *sql.DB) string {
	var name, val string
	err := db.QueryRowContext(ctx, "SHOW GLOBAL VARIABLES LIKE 'aurora_version'").Scan(&name, &val)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

func queryAuroraTopology(ctx context.Context, db *sql.DB) []AuroraInstance {
	rows, err := db.QueryContext(ctx, `
		SELECT SERVER_ID, SESSION_ID, REPLICA_LAG_IN_MILLISECONDS, CPU
		FROM INFORMATION_SCHEMA.REPLICA_HOST_STATUS
		ORDER BY CASE WHEN SESSION_ID = 'MASTER_SESSION_ID' THEN 0 ELSE 1 END, SERVER_ID
	`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []AuroraInstance
	for rows.Next() {
		var serverID, sessionID sql.NullString
		var lag, cpu sql.NullFloat64
		if err := rows.Scan(&serverID, &sessionID, &lag, &cpu); err != nil {
			continue
		}
		role := "READER"
		if strings.EqualFold(sessionID.String, "MASTER_SESSION_ID") {
			role = "WRITER"
		}
		out = append(out, AuroraInstance{
			ServerID:     serverID.String,
			Role:         role,
			ReplicaLagMs: lag.Float64,
			CPU:          cpu.Float64,
			SessionID:    sessionID.String,
		})
	}
	return out
}
