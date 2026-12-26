// Package profile persists per-service connection configs (DynamoDB, S3,
// Redis, MySQL) as JSON under the user config directory. Each service keeps its
// own connection list and active selection, so different endpoints can coexist
// (LocalStack, DynamoDB Local, MinIO, a local Redis, MySQL, Amazon Aurora, ...).
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	// LocalStackEndpoint is the default LocalStack gateway URL.
	LocalStackEndpoint = "http://localhost:4566"
	// LocalStackAccessKey / LocalStackSecretKey are LocalStack's dummy credentials.
	LocalStackAccessKey = "test"
	LocalStackSecretKey = "test"
)

// Service keys used in Config.Active.
const (
	ServiceDynamoDB = "dynamodb"
	ServiceS3       = "s3"
	ServiceRedis    = "redis"
	ServiceMySQL    = "mysql"
)

// AWSConn is one DynamoDB / S3 connection. EndpointURL empty means real AWS;
// IsLocalStack fills dummy credentials when left empty.
type AWSConn struct {
	Name            string `json:"name"`
	EndpointURL     string `json:"endpointURL"`
	Region          string `json:"region"`
	AWSProfile      string `json:"awsProfile,omitempty"`
	AccessKeyID     string `json:"accessKeyID"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken,omitempty"`
	IsLocalStack    bool   `json:"isLocalStack"`
	// PathStyle only affects S3 virtual-host addressing (MinIO etc.).
	PathStyle bool `json:"pathStyle"`
}

func (c AWSConn) connName() string { return c.Name }

// RedisConn is one Redis connection. Cluster mode uses every entry of Addrs;
// standalone mode uses Addrs[0].
type RedisConn struct {
	Name     string   `json:"name"`
	Addrs    []string `json:"addrs"`
	Username string   `json:"username,omitempty"`
	Password string   `json:"password,omitempty"`
	DB       int      `json:"db"`
	Cluster  bool     `json:"cluster"`
}

func (c RedisConn) connName() string { return c.Name }

// MySQLConn is one MySQL or Amazon Aurora MySQL connection.
// AuthMode is "" / "password" for standard password auth, or "iam" for AWS RDS/Aurora IAM auth.
// TLSMode supports "" / "preferred", "false", "skip-verify", "true", and "aws-rds".
type MySQLConn struct {
	Name              string `json:"name"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`
	Database          string `json:"database,omitempty"`
	TLSMode           string `json:"tlsMode,omitempty"`
	IsAurora          bool   `json:"isAurora,omitempty"`
	ReaderHost        string `json:"readerHost,omitempty"`
	ReadOnly          bool   `json:"readOnly,omitempty"`
	AuthMode          string `json:"authMode,omitempty"`
	Region            string `json:"region,omitempty"`
	AWSProfile        string `json:"awsProfile,omitempty"`
	AccessKeyID       string `json:"accessKeyID,omitempty"`
	SecretAccessKey   string `json:"secretAccessKey,omitempty"`
	SessionToken      string `json:"sessionToken,omitempty"`
	SSHEnabled        bool   `json:"sshEnabled,omitempty"`
	SSHHost           string `json:"sshHost,omitempty"`
	SSHPort           int    `json:"sshPort,omitempty"`
	SSHUser           string `json:"sshUser,omitempty"`
	SSHPassword       string `json:"sshPassword,omitempty"`
	SSHPrivateKeyPath string `json:"sshPrivateKeyPath,omitempty"`
	SSHPassphrase     string `json:"sshPassphrase,omitempty"`
}

func (c MySQLConn) connName() string { return c.Name }

// named lets the generic store helpers work on any conn type.
type named interface{ connName() string }

// ActiveMap maps service -> active connection name. It accepts the legacy
// v1 shape (a plain profile name shared by all AWS services) on load.
type ActiveMap map[string]string

// UnmarshalJSON accepts both {"dynamodb":"a","s3":"b"} and the legacy "ls".
func (a *ActiveMap) UnmarshalJSON(data []byte) error {
	var m map[string]string
	if err := json.Unmarshal(data, &m); err == nil {
		*a = m
		return nil
	}
	var legacy string
	if err := json.Unmarshal(data, &legacy); err != nil {
		return fmt.Errorf("active: not a map or name: %w", err)
	}
	if legacy != "" {
		*a = ActiveMap{ServiceDynamoDB: legacy, ServiceS3: legacy}
	}
	return nil
}

// Config is the persisted document.
type Config struct {
	Active   ActiveMap   `json:"active,omitempty"` // service -> conn name
	DynamoDB []AWSConn   `json:"dynamodb,omitempty"`
	S3       []AWSConn   `json:"s3,omitempty"`
	Redis    []RedisConn `json:"redis,omitempty"`
	MySQL    []MySQLConn `json:"mysql,omitempty"`

	// Profiles is the v1 unified-profile list; migrated on load and removed.
	Profiles []legacyProfile `json:"profiles,omitempty"`
}

// legacyProfile is the v1 unified profile (one endpoint for all services).
type legacyProfile struct {
	Name            string `json:"name"`
	EndpointURL     string `json:"endpointURL"`
	Region          string `json:"region"`
	AccessKeyID     string `json:"accessKeyID"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken,omitempty"`
	IsLocalStack    bool   `json:"isLocalStack"`
	PathStyle       bool   `json:"pathStyle"`
}

// migrate copies v1 unified profiles into per-service lists once and reports
// whether a migration happened. The legacy active name has already been
// expanded to both AWS services by ActiveMap.
func (c *Config) migrate() bool {
	if len(c.Profiles) == 0 {
		return false
	}
	if len(c.DynamoDB) == 0 && len(c.S3) == 0 {
		for _, p := range c.Profiles {
			base := AWSConn{
				Name:            p.Name,
				EndpointURL:     p.EndpointURL,
				Region:          p.Region,
				AccessKeyID:     p.AccessKeyID,
				SecretAccessKey: p.SecretAccessKey,
				SessionToken:    p.SessionToken,
				IsLocalStack:    p.IsLocalStack,
			}
			ddb := base
			s3c := base
			s3c.PathStyle = p.PathStyle
			c.DynamoDB = append(c.DynamoDB, ddb)
			c.S3 = append(c.S3, s3c)
		}
	}
	c.Profiles = nil
	return true
}

// Store persists connection configs as JSON under the user config directory.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore returns a store rooted at <UserConfigDir>/anyclient/config.json.
// A config left behind by the former "localdevtool" or "awstool" directory is adopted once.
func NewStore() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "anyclient", "config.json")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		for _, legacyName := range []string{"localdevtool", "awstool"} {
			legacy := filepath.Join(dir, legacyName, "config.json")
			if data, err := os.ReadFile(legacy); err == nil {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
					if err := os.WriteFile(path, data, 0o600); err == nil {
						_ = os.Remove(legacy)
						_ = os.Remove(filepath.Dir(legacy))
						break
					}
				}
			}
		}
	}
	return &Store{path: path}, nil
}

// NewStoreAt returns a store rooted at an explicit path (tests, portable mode).
func NewStoreAt(path string) *Store { return &Store{path: path} }

// Path exposes the config file location for display purposes.
func (s *Store) Path() string { return s.path }

func (s *Store) load() (*Config, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.path, err)
	}
	if cfg.migrate() {
		_ = s.save(&cfg) // best-effort write-back so the migration runs once
	}
	return &cfg, nil
}

func (s *Store) save(cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

// mutate runs fn against the loaded config and persists on success.
func (s *Store) mutate(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return err
	}
	if err := fn(cfg); err != nil {
		return err
	}
	return s.save(cfg)
}

// ---- generic helpers over named conn lists ----

func findConn[T named](list []T, name string) (T, bool) {
	var zero T
	for _, c := range list {
		if c.connName() == name {
			return c, true
		}
	}
	return zero, false
}

func upsertConn[T named](list []T, c T) []T {
	for i := range list {
		if list[i].connName() == c.connName() {
			list[i] = c
			return list
		}
	}
	return append(list, c)
}

func saveConn[T named](list []T, c T) ([]T, error) {
	if c.connName() == "" {
		return list, errors.New("connection name is required")
	}
	return upsertConn(list, c), nil
}

func deleteConn[T named](list []T, name string) ([]T, error) {
	kept := list[:0]
	removed := false
	for _, c := range list {
		if c.connName() == name {
			removed = true
			continue
		}
		kept = append(kept, c)
	}
	if !removed {
		return list, fmt.Errorf("connection %q not found", name)
	}
	return kept, nil
}

// ---- DynamoDB conns ----

// ListDynamoDB returns all DynamoDB connections.
func (s *Store) ListDynamoDB() ([]AWSConn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return nil, err
	}
	return cfg.DynamoDB, nil
}

// SaveDynamoDB upserts a DynamoDB connection by name.
func (s *Store) SaveDynamoDB(c AWSConn) error {
	return s.mutate(func(cfg *Config) error {
		list, err := saveConn(cfg.DynamoDB, c)
		cfg.DynamoDB = list
		return err
	})
}

// DeleteDynamoDB removes a DynamoDB connection, clearing it as active.
func (s *Store) DeleteDynamoDB(name string) error {
	return s.mutate(func(cfg *Config) error {
		list, err := deleteConn(cfg.DynamoDB, name)
		cfg.DynamoDB = list
		if err != nil {
			return err
		}
		if cfg.Active[ServiceDynamoDB] == name {
			delete(cfg.Active, ServiceDynamoDB)
		}
		return nil
	})
}

// ActivateDynamoDB marks a DynamoDB connection active.
func (s *Store) ActivateDynamoDB(name string) error {
	return s.mutate(func(cfg *Config) error {
		if _, ok := findConn(cfg.DynamoDB, name); !ok {
			return fmt.Errorf("connection %q not found", name)
		}
		setActive(cfg, ServiceDynamoDB, name)
		return nil
	})
}

// ActiveDynamoDB returns the active DynamoDB connection.
func (s *Store) ActiveDynamoDB() (AWSConn, error) {
	return activeOf(s, ServiceDynamoDB, func(c *Config) []AWSConn { return c.DynamoDB })
}

// GetDynamoDB returns one DynamoDB connection by name.
func (s *Store) GetDynamoDB(name string) (AWSConn, error) {
	return getOf(s, func(c *Config) []AWSConn { return c.DynamoDB }, name)
}

// ---- S3 conns ----

// ListS3 returns all S3 connections.
func (s *Store) ListS3() ([]AWSConn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return nil, err
	}
	return cfg.S3, nil
}

// SaveS3 upserts an S3 connection by name.
func (s *Store) SaveS3(c AWSConn) error {
	return s.mutate(func(cfg *Config) error {
		list, err := saveConn(cfg.S3, c)
		cfg.S3 = list
		return err
	})
}

// DeleteS3 removes an S3 connection, clearing it as active.
func (s *Store) DeleteS3(name string) error {
	return s.mutate(func(cfg *Config) error {
		list, err := deleteConn(cfg.S3, name)
		cfg.S3 = list
		if err != nil {
			return err
		}
		if cfg.Active[ServiceS3] == name {
			delete(cfg.Active, ServiceS3)
		}
		return nil
	})
}

// ActivateS3 marks an S3 connection active.
func (s *Store) ActivateS3(name string) error {
	return s.mutate(func(cfg *Config) error {
		if _, ok := findConn(cfg.S3, name); !ok {
			return fmt.Errorf("connection %q not found", name)
		}
		setActive(cfg, ServiceS3, name)
		return nil
	})
}

// ActiveS3 returns the active S3 connection.
func (s *Store) ActiveS3() (AWSConn, error) {
	return activeOf(s, ServiceS3, func(c *Config) []AWSConn { return c.S3 })
}

// GetS3 returns one S3 connection by name.
func (s *Store) GetS3(name string) (AWSConn, error) {
	return getOf(s, func(c *Config) []AWSConn { return c.S3 }, name)
}

// ---- Redis conns ----

// ListRedis returns all Redis connections.
func (s *Store) ListRedis() ([]RedisConn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return nil, err
	}
	return cfg.Redis, nil
}

// SaveRedis upserts a Redis connection by name.
func (s *Store) SaveRedis(c RedisConn) error {
	return s.mutate(func(cfg *Config) error {
		if len(c.Addrs) == 0 || (len(c.Addrs) == 1 && c.Addrs[0] == "") {
			return errors.New("at least one address is required")
		}
		list, err := saveConn(cfg.Redis, c)
		cfg.Redis = list
		return err
	})
}

// DeleteRedis removes a Redis connection, clearing it as active.
func (s *Store) DeleteRedis(name string) error {
	return s.mutate(func(cfg *Config) error {
		list, err := deleteConn(cfg.Redis, name)
		cfg.Redis = list
		if err != nil {
			return err
		}
		if cfg.Active[ServiceRedis] == name {
			delete(cfg.Active, ServiceRedis)
		}
		return nil
	})
}

// ActivateRedis marks a Redis connection active.
func (s *Store) ActivateRedis(name string) error {
	return s.mutate(func(cfg *Config) error {
		if _, ok := findConn(cfg.Redis, name); !ok {
			return fmt.Errorf("connection %q not found", name)
		}
		setActive(cfg, ServiceRedis, name)
		return nil
	})
}

// ActiveRedis returns the active Redis connection.
func (s *Store) ActiveRedis() (RedisConn, error) {
	return activeOf(s, ServiceRedis, func(c *Config) []RedisConn { return c.Redis })
}

// GetRedis returns one Redis connection by name.
func (s *Store) GetRedis(name string) (RedisConn, error) {
	return getOf(s, func(c *Config) []RedisConn { return c.Redis }, name)
}

// ---- MySQL / Aurora conns ----

// ListMySQL returns all MySQL / Aurora connections.
func (s *Store) ListMySQL() ([]MySQLConn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return nil, err
	}
	return cfg.MySQL, nil
}

// SaveMySQL upserts a MySQL / Aurora connection by name.
func (s *Store) SaveMySQL(c MySQLConn) error {
	return s.mutate(func(cfg *Config) error {
		if c.Host == "" {
			return errors.New("host is required")
		}
		if c.Username == "" {
			return errors.New("username is required")
		}
		if c.Port == 0 {
			c.Port = 3306
		}
		if c.Port < 1 || c.Port > 65535 {
			return fmt.Errorf("port %d out of range (1-65535)", c.Port)
		}
		if c.AuthMode == "iam" && c.AWSProfile == "" && c.Region == "" {
			return errors.New("region or AWS profile is required for IAM authentication")
		}
		if c.SSHEnabled {
			if c.SSHHost == "" || c.SSHUser == "" {
				return errors.New("SSH host and user are required when SSH tunnel is enabled")
			}
			if c.SSHPort == 0 {
				c.SSHPort = 22
			}
			if c.SSHPort < 1 || c.SSHPort > 65535 {
				return fmt.Errorf("SSH port %d out of range (1-65535)", c.SSHPort)
			}
		}
		list, err := saveConn(cfg.MySQL, c)
		cfg.MySQL = list
		return err
	})
}

// DeleteMySQL removes a MySQL / Aurora connection, clearing it as active.
func (s *Store) DeleteMySQL(name string) error {
	return s.mutate(func(cfg *Config) error {
		list, err := deleteConn(cfg.MySQL, name)
		cfg.MySQL = list
		if err != nil {
			return err
		}
		if cfg.Active[ServiceMySQL] == name {
			delete(cfg.Active, ServiceMySQL)
		}
		return nil
	})
}

// ActivateMySQL marks a MySQL / Aurora connection active.
func (s *Store) ActivateMySQL(name string) error {
	return s.mutate(func(cfg *Config) error {
		if _, ok := findConn(cfg.MySQL, name); !ok {
			return fmt.Errorf("connection %q not found", name)
		}
		setActive(cfg, ServiceMySQL, name)
		return nil
	})
}

// ActiveMySQL returns the active MySQL / Aurora connection.
func (s *Store) ActiveMySQL() (MySQLConn, error) {
	return activeOf(s, ServiceMySQL, func(c *Config) []MySQLConn { return c.MySQL })
}

// GetMySQL returns one MySQL / Aurora connection by name.
func (s *Store) GetMySQL(name string) (MySQLConn, error) {
	return getOf(s, func(c *Config) []MySQLConn { return c.MySQL }, name)
}

// ---- shared internals ----

// setActive initialises the map lazily; writes to a nil map would panic.
func setActive(cfg *Config, service, name string) {
	if cfg.Active == nil {
		cfg.Active = ActiveMap{}
	}
	cfg.Active[service] = name
}

func activeOf[T named](s *Store, service string, list func(*Config) []T) (T, error) {
	var zero T
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return zero, err
	}
	name := cfg.Active[service]
	if name == "" {
		return zero, fmt.Errorf("no active %s connection", service)
	}
	c, ok := findConn(list(cfg), name)
	if !ok {
		return zero, fmt.Errorf("active %s connection %q not found", service, name)
	}
	return c, nil
}

func getOf[T named](s *Store, list func(*Config) []T, name string) (T, error) {
	var zero T
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.load()
	if err != nil {
		return zero, err
	}
	c, ok := findConn(list(cfg), name)
	if !ok {
		return zero, fmt.Errorf("connection %q not found", name)
	}
	return c, nil
}

// Service is the Wails service exposing per-service connection management.
type Service struct {
	store *Store
}

// NewService wires the service to a store.
func NewService(store *Store) *Service { return &Service{store: store} }

// DynamoDB connection management.
func (s *Service) ListDynamoDBConns() ([]AWSConn, error)  { return s.store.ListDynamoDB() }
func (s *Service) SaveDynamoDBConn(c AWSConn) error       { return s.store.SaveDynamoDB(c) }
func (s *Service) DeleteDynamoDBConn(name string) error   { return s.store.DeleteDynamoDB(name) }
func (s *Service) ActivateDynamoDBConn(name string) error { return s.store.ActivateDynamoDB(name) }

// GetActiveDynamoDBConn returns the active DynamoDB connection.
func (s *Service) GetActiveDynamoDBConn() (AWSConn, error) { return s.store.ActiveDynamoDB() }

// S3 connection management.
func (s *Service) ListS3Conns() ([]AWSConn, error)  { return s.store.ListS3() }
func (s *Service) SaveS3Conn(c AWSConn) error       { return s.store.SaveS3(c) }
func (s *Service) DeleteS3Conn(name string) error   { return s.store.DeleteS3(name) }
func (s *Service) ActivateS3Conn(name string) error { return s.store.ActivateS3(name) }

// GetActiveS3Conn returns the active S3 connection.
func (s *Service) GetActiveS3Conn() (AWSConn, error) { return s.store.ActiveS3() }

// Redis connection management.
func (s *Service) ListRedisConns() ([]RedisConn, error) { return s.store.ListRedis() }
func (s *Service) SaveRedisConn(c RedisConn) error      { return s.store.SaveRedis(c) }
func (s *Service) DeleteRedisConn(name string) error    { return s.store.DeleteRedis(name) }
func (s *Service) ActivateRedisConn(name string) error  { return s.store.ActivateRedis(name) }

// GetActiveRedisConn returns the active Redis connection.
func (s *Service) GetActiveRedisConn() (RedisConn, error) { return s.store.ActiveRedis() }

// MySQL / Aurora connection management.
func (s *Service) ListMySQLConns() ([]MySQLConn, error) { return s.store.ListMySQL() }
func (s *Service) SaveMySQLConn(c MySQLConn) error      { return s.store.SaveMySQL(c) }
func (s *Service) DeleteMySQLConn(name string) error    { return s.store.DeleteMySQL(name) }
func (s *Service) ActivateMySQLConn(name string) error  { return s.store.ActivateMySQL(name) }

// GetActiveMySQLConn returns the active MySQL / Aurora connection.
func (s *Service) GetActiveMySQLConn() (MySQLConn, error) { return s.store.ActiveMySQL() }

// GetConfigPath returns the on-disk config location.
func (s *Service) GetConfigPath() string { return s.store.Path() }
