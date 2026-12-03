// Package s3svc implements the S3 Wails service: bucket and object
// management, batch deletes and streamed upload/download with progress
// events.
package s3svc

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/brein/awstool/internal/awscfg"
	"github.com/brein/awstool/internal/profile"
)

// applicationGet returns the Wails app or nil before initialisation.
func applicationGet() *application.App {
	defer func() { _ = recover() }()
	return application.Get()
}

// BucketInfo is one bucket row.
type BucketInfo struct {
	Name         string `json:"name"`
	CreationDate int64  `json:"creationDate"` // unix ms
}

// ObjectInfo is one object row.
type ObjectInfo struct {
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	LastModified int64  `json:"lastModified"` // unix ms
	ETag         string `json:"etag"`
}

// ListResult is the ListObjectsV2 projection including common prefixes.
type ListResult struct {
	Objects   []ObjectInfo `json:"objects"`
	Prefixes  []string     `json:"prefixes,omitempty"`
	NextToken string       `json:"nextToken,omitempty"`
}

// FailedKey is one failed entry of a batch delete.
type FailedKey struct {
	Key string `json:"key"`
	Err string `json:"err"`
}

// BatchDeleteResult reports a DeleteObjects call.
type BatchDeleteResult struct {
	Requested int         `json:"requested"`
	Deleted   int         `json:"deleted"`
	Errors    []FailedKey `json:"errors,omitempty"`
}

// ProgressEvent is emitted during uploads and downloads on "s3:progress".
type ProgressEvent struct {
	Phase          string  `json:"phase"` // upload | download
	Bucket         string  `json:"bucket"`
	Key            string  `json:"key"`
	Loaded         int64   `json:"loaded"`
	Total          int64   `json:"total"`
	Percent        float64 `json:"percent"`
	CompletedFiles int     `json:"completedFiles,omitempty"`
	TotalFiles     int     `json:"totalFiles,omitempty"`
	Done           bool    `json:"done"`
	Err            string  `json:"err,omitempty"`
}

// UploadDirResult reports an UploadDirectory call.
type UploadDirResult struct {
	RootPrefix string      `json:"rootPrefix"`
	TotalFiles int         `json:"totalFiles"`
	Uploaded   int         `json:"uploaded"`
	Folders    int         `json:"folders"`
	TotalBytes int64       `json:"totalBytes"`
	Errors     []FailedKey `json:"errors,omitempty"`
}

type cachedClient struct {
	conn       profile.AWSConn
	client     *s3.Client
	uploader   *manager.Uploader   //nolint:staticcheck // goal requires feature/s3/manager
	downloader *manager.Downloader //nolint:staticcheck // goal requires feature/s3/manager
}

// Service is the Wails service for S3 operations.
type Service struct {
	store       *profile.Store
	mu          sync.Mutex
	clientCache map[string]cachedClient
}

// NewService wires the service to the profile store.
func NewService(store *profile.Store) *Service {
	return &Service{
		store:       store,
		clientCache: make(map[string]cachedClient),
	}
}

func (s *Service) clients(ctx context.Context, connName string) (*s3.Client, *manager.Uploader, *manager.Downloader, error) { //nolint:staticcheck // goal requires feature/s3/manager
	p, err := s.store.GetS3(connName)
	if err != nil {
		return nil, nil, nil, err
	}
	s.mu.Lock()
	if c, ok := s.clientCache[connName]; ok && c.conn == p {
		s.mu.Unlock()
		return c.client, c.uploader, c.downloader, nil
	}
	s.mu.Unlock()

	client, err := awscfg.S3Client(ctx, p)
	if err != nil {
		return nil, nil, nil, err
	}
	uploader := manager.NewUploader(client)     //nolint:staticcheck // goal requires feature/s3/manager
	downloader := manager.NewDownloader(client) //nolint:staticcheck // goal requires feature/s3/manager

	s.mu.Lock()
	if s.clientCache == nil {
		s.clientCache = make(map[string]cachedClient)
	}
	s.clientCache[connName] = cachedClient{
		conn:       p,
		client:     client,
		uploader:   uploader,
		downloader: downloader,
	}
	s.mu.Unlock()
	return client, uploader, downloader, nil
}

// EmitHook, when set, receives every progress event instead of the Wails
// event bus. Intended for tests and custom observability sinks.
var EmitHook func(ProgressEvent)

func emit(ev ProgressEvent) {
	if EmitHook != nil {
		EmitHook(ev)
		return
	}
	defer func() { _ = recover() }()
	if app := applicationGet(); app != nil {
		app.Event.Emit("s3:progress", ev)
	}
}

// ConnTestResult reports a successful TestConn probe.
type ConnTestResult struct {
	Endpoint  string `json:"endpoint"`
	Buckets   int32  `json:"buckets"`
	Region    string `json:"region"`
	ElapsedMs int64  `json:"elapsedMs"`
}

// TestConn probes a connection with ListBuckets, so plain S3-compatible
// endpoints (MinIO, LocalStack) without STS still test fine.
func (s *Service) TestConn(c profile.AWSConn) (ConnTestResult, error) {
	ctx := context.Background()
	client, err := awscfg.S3Client(ctx, c)
	if err != nil {
		return ConnTestResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	start := time.Now()
	out, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return ConnTestResult{}, err
	}
	return ConnTestResult{
		Endpoint:  c.EndpointURL,
		Region:    client.Options().Region,
		Buckets:   int32(len(out.Buckets)),
		ElapsedMs: time.Since(start).Milliseconds(),
	}, nil
}

// ListBuckets returns all buckets of the account.
func (s *Service) ListBuckets(connName string) ([]BucketInfo, error) {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return nil, err
	}
	out, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, err
	}
	res := make([]BucketInfo, 0, len(out.Buckets))
	for _, b := range out.Buckets {
		info := BucketInfo{Name: *b.Name}
		if b.CreationDate != nil {
			info.CreationDate = b.CreationDate.UnixMilli()
		}
		res = append(res, info)
	}
	return res, nil
}

// CreateBucket creates a bucket in the profile's region, optionally enabling
// versioning.
func (s *Service) CreateBucket(connName, name string, versioning bool) error {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	input := &s3.CreateBucketInput{Bucket: &name}
	region := client.Options().Region
	if region != "us-east-1" {
		input.CreateBucketConfiguration = &s3types.CreateBucketConfiguration{
			LocationConstraint: s3types.BucketLocationConstraint(region),
		}
	}
	if _, err := client.CreateBucket(ctx, input); err != nil {
		return err
	}
	if versioning {
		status := s3types.BucketVersioningStatusEnabled
		if _, err := client.PutBucketVersioning(ctx, &s3.PutBucketVersioningInput{
			Bucket: &name,
			VersioningConfiguration: &s3types.VersioningConfiguration{
				Status: status,
			},
		}); err != nil {
			return fmt.Errorf("bucket created but enabling versioning failed: %w", err)
		}
	}
	return nil
}

// DeleteBucket deletes a bucket (fails when non-empty).
func (s *Service) DeleteBucket(connName, name string) error {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	_, err = client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: &name})
	return err
}

const maxListPageRounds = 20

// ListObjects lists a page of objects plus common prefixes (folders).
// When S3 returns fewer entries than requested while IsTruncated is true
// (common with Delimiter="/" or directory placeholders), it continues fetching
// until the target page size is reached or the listing ends.
func (s *Service) ListObjects(connName, bucket, prefix, token string, pageSize int32) (ListResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return ListResult{}, err
	}
	target := int32(1000)
	if pageSize > 0 {
		target = min(pageSize, 1000)
	}

	res := ListResult{Objects: []ObjectInfo{}}
	seenPrefixes := make(map[string]struct{})
	curToken := token
	isDirPrefix := strings.HasSuffix(prefix, "/")
	useURLEncoding := false

	for round := 0; round < maxListPageRounds; round++ {
		remaining := target - int32(len(res.Objects)+len(res.Prefixes))
		if remaining <= 0 {
			break
		}
		if round > 0 && ctx.Err() != nil {
			break
		}
		input := &s3.ListObjectsV2Input{
			Bucket:    &bucket,
			Prefix:    strPtrIfSet(prefix),
			Delimiter: strPtr("/"),
			MaxKeys:   &remaining,
		}
		if useURLEncoding {
			input.EncodingType = s3types.EncodingTypeUrl // Allow keys containing characters that XML cannot represent.
		}
		if curToken != "" {
			input.ContinuationToken = &curToken
		}
		out, err := client.ListObjectsV2(ctx, input)
		if err != nil && !useURLEncoding && isXMLSyntaxError(err) {
			useURLEncoding = true
			input.EncodingType = s3types.EncodingTypeUrl
			out, err = client.ListObjectsV2(ctx, input)
		}
		if err != nil {
			if round > 0 && (len(res.Objects) > 0 || len(res.Prefixes) > 0) && ctx.Err() != nil {
				break
			}
			return ListResult{}, err
		}

		isTruncated := out.IsTruncated != nil && *out.IsTruncated
		nextToken := deref(out.NextContinuationToken)
		if isTruncated && nextToken == "" {
			return ListResult{}, fmt.Errorf("S3 response is truncated but has no continuation token")
		}
		if nextToken != "" && nextToken == curToken {
			return ListResult{}, fmt.Errorf("S3 returned the same continuation token")
		}

		for _, o := range out.Contents {
			key, err := decodeListKey(o.Key, out.EncodingType)
			if err != nil {
				return ListResult{}, err
			}
			var size int64
			if o.Size != nil {
				size = *o.Size
			}
			// Skip zero-byte folder placeholder objects matching the active directory prefix.
			if isDirPrefix && key == prefix && size == 0 {
				continue
			}
			info := ObjectInfo{Key: key, Size: size, ETag: deref(o.ETag)}
			if o.LastModified != nil {
				info.LastModified = o.LastModified.UnixMilli()
			}
			res.Objects = append(res.Objects, info)
		}
		for _, p := range out.CommonPrefixes {
			pfx, err := decodeListKey(p.Prefix, out.EncodingType)
			if err != nil {
				return ListResult{}, err
			}
			if _, ok := seenPrefixes[pfx]; ok {
				continue
			}
			seenPrefixes[pfx] = struct{}{}
			res.Prefixes = append(res.Prefixes, pfx)
		}

		if !isTruncated {
			curToken = ""
			break
		}
		curToken = nextToken
	}

	res.NextToken = curToken
	return res, nil
}

func isXMLSyntaxError(err error) bool {
	var xmlErr *xml.SyntaxError
	return errors.As(err, &xmlErr)
}

func decodeListKey(value *string, encoding s3types.EncodingType) (string, error) {
	key := deref(value)
	if key == "" {
		return "", fmt.Errorf("S3 response contains an empty key or common prefix")
	}
	if encoding != s3types.EncodingTypeUrl {
		return key, nil
	}
	decoded, err := url.PathUnescape(key)
	if err != nil {
		return "", fmt.Errorf("decode S3 list key %q: %w", key, err)
	}
	return decoded, nil
}

// progressReader counts streamed bytes and emits throttled progress events:
// on every >=1% change or at most every 100ms, whichever comes first (fast
// local transfers still get smooth 1%-step progress).
type progressReader struct {
	r        io.Reader
	total    int64
	loaded   int64
	lastEmit time.Time
	lastPct  float64
	bucket   string
	key      string
	mu       *sync.Mutex
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.loaded += int64(n)
	pct := 0.0
	if p.total > 0 {
		pct = float64(p.loaded) / float64(p.total) * 100
	}
	if pct-p.lastPct >= 1 || time.Since(p.lastEmit) > 100*time.Millisecond {
		p.lastEmit = time.Now()
		p.lastPct = pct
		emitProgress("upload", p.bucket, p.key, p.loaded, p.total, false, "")
	}
	return n, err
}

func emitProgress(phase, bucket, key string, loaded, total int64, done bool, errMsg string) {
	var pct float64
	if total > 0 {
		pct = float64(loaded) / float64(total) * 100
	}
	emit(ProgressEvent{
		Phase: phase, Bucket: bucket, Key: key,
		Loaded: loaded, Total: total, Percent: pct,
		Done: done, Err: errMsg,
	})
}

// CreateFolder creates a zero-byte folder placeholder object under prefix.
func (s *Service) CreateFolder(connName, bucket, prefix, name string) (string, error) {
	fullKey, err := normalizeFolderKey(prefix, name)
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return "", err
	}
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &bucket,
		Key:    &fullKey,
		Body:   bytes.NewReader(nil),
	})
	if err != nil {
		return "", err
	}
	return fullKey, nil
}

func normalizeFolderKey(prefix, name string) (string, error) {
	clean := strings.TrimSpace(name)
	clean = strings.ReplaceAll(clean, "\\", "/")
	clean = strings.Trim(clean, "/")
	if clean == "" {
		return "", fmt.Errorf("文件夹名称不能为空")
	}
	parts := strings.Split(clean, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("文件夹名称包含无效路径段 %q", seg)
		}
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + strings.Join(parts, "/") + "/", nil
}

type dirProgressTracker struct {
	bucket         string
	totalBytes     int64
	totalFiles     int
	completedBytes int64
	completedFiles int
	lastEmit       time.Time
	lastPct        float64
}

func (t *dirProgressTracker) emitCurrent(key string, fileLoaded int64, done bool, errMsg string) {
	loaded := t.completedBytes + fileLoaded
	var pct float64
	if t.totalBytes > 0 {
		pct = float64(loaded) / float64(t.totalBytes) * 100
		if pct > 100 {
			pct = 100
		}
	} else if done && errMsg == "" {
		pct = 100
	}
	emit(ProgressEvent{
		Phase:          "upload",
		Bucket:         t.bucket,
		Key:            key,
		Loaded:         loaded,
		Total:          t.totalBytes,
		Percent:        pct,
		CompletedFiles: t.completedFiles,
		TotalFiles:     t.totalFiles,
		Done:           done,
		Err:            errMsg,
	})
}

type dirFileProgressReader struct {
	r          io.Reader
	tracker    *dirProgressTracker
	key        string
	fileLoaded int64
}

func (p *dirFileProgressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.fileLoaded += int64(n)
		loaded := p.tracker.completedBytes + p.fileLoaded
		pct := 0.0
		if p.tracker.totalBytes > 0 {
			pct = float64(loaded) / float64(p.tracker.totalBytes) * 100
		}
		if pct-p.tracker.lastPct >= 1 || time.Since(p.tracker.lastEmit) > 100*time.Millisecond {
			p.tracker.lastEmit = time.Now()
			p.tracker.lastPct = pct
			p.tracker.emitCurrent(p.key, p.fileLoaded, false, "")
		}
	}
	return n, err
}

// UploadDirectory recursively uploads a local directory under prefix, preserving
// nested paths and creating placeholder objects for empty leaf directories.
func (s *Service) UploadDirectory(connName, bucket, prefix, dirPath string) (UploadDirResult, error) {
	st, err := os.Stat(dirPath)
	if err != nil {
		return UploadDirResult{}, err
	}
	if !st.IsDir() {
		return UploadDirResult{}, fmt.Errorf("所选路径不是文件夹: %s", dirPath)
	}
	cleanDir := filepath.Clean(dirPath)
	rootName := filepath.Base(cleanDir)
	if rootName == "" || rootName == "." || rootName == ".." || rootName == string(filepath.Separator) {
		return UploadDirResult{}, fmt.Errorf("无效的文件夹名称: %q", dirPath)
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	basePrefix := prefix + rootName + "/"

	type pendingFile struct {
		path string
		key  string
		size int64
	}
	var files []pendingFile
	var dirs []string
	dirHasChild := make(map[string]bool)
	var totalBytes int64

	walkErr := filepath.WalkDir(cleanDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != cleanDir {
			dirHasChild[filepath.Dir(p)] = true
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(cleanDir, p)
		if err != nil {
			return err
		}
		key := basePrefix + filepath.ToSlash(rel)
		size := info.Size()
		files = append(files, pendingFile{path: p, key: key, size: size})
		totalBytes += size
		return nil
	})
	if walkErr != nil {
		return UploadDirResult{}, walkErr
	}

	var emptyDirs []string
	for _, d := range dirs {
		if dirHasChild[d] {
			continue
		}
		if d == cleanDir {
			emptyDirs = append(emptyDirs, basePrefix)
			continue
		}
		rel, err := filepath.Rel(cleanDir, d)
		if err != nil {
			return UploadDirResult{}, err
		}
		emptyDirs = append(emptyDirs, basePrefix+filepath.ToSlash(rel)+"/")
	}

	ctx := context.Background()
	client, uploader, _, err := s.clients(ctx, connName)
	if err != nil {
		return UploadDirResult{}, err
	}

	res := UploadDirResult{
		RootPrefix: basePrefix,
		TotalFiles: len(files),
		TotalBytes: totalBytes,
	}

	tracker := &dirProgressTracker{
		bucket:     bucket,
		totalBytes: totalBytes,
		totalFiles: len(files),
		lastEmit:   time.Now(),
	}
	if len(files) > 0 {
		tracker.emitCurrent(files[0].key, 0, false, "")
	}

	for _, f := range files {
		if err := uploadSingleFileForDir(ctx, uploader, bucket, f.key, f.path, tracker); err != nil {
			res.Errors = append(res.Errors, FailedKey{Key: f.key, Err: err.Error()})
		} else {
			res.Uploaded++
			tracker.completedFiles++
		}
		tracker.completedBytes += f.size
	}

	for _, dirKey := range emptyDirs {
		k := dirKey
		_, err := client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: &bucket,
			Key:    &k,
			Body:   bytes.NewReader(nil),
		})
		if err != nil {
			res.Errors = append(res.Errors, FailedKey{Key: k, Err: err.Error()})
		} else {
			res.Folders++
		}
	}

	finalErr := ""
	if len(res.Errors) > 0 {
		finalErr = res.Errors[0].Err
	}
	tracker.emitCurrent(basePrefix, 0, true, finalErr)
	return res, nil
}

func uploadSingleFileForDir(ctx context.Context, uploader *manager.Uploader, bucket, key, filePath string, tracker *dirProgressTracker) error { //nolint:staticcheck // matches PutObject uploader
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	pr := &dirFileProgressReader{
		r:       f,
		tracker: tracker,
		key:     key,
	}
	_, err = uploader.Upload(ctx, &s3.PutObjectInput{ //nolint:staticcheck // matches PutObject uploader
		Bucket: &bucket,
		Key:    &key,
		Body:   pr,
	})
	return err
}

// PutObject uploads a local file; >5MB bodies go through manager.Uploader's
// multipart path with progress events.
func (s *Service) PutObject(connName, bucket, key, filePath string) error {
	ctx := context.Background()
	_, uploader, _, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	pr := &progressReader{r: f, total: st.Size(), bucket: bucket, key: key, mu: &sync.Mutex{}}
	_, err = uploader.Upload(ctx, &s3.PutObjectInput{ //nolint:staticcheck // goal requires feature/s3/manager
		Bucket: &bucket,
		Key:    &key,
		Body:   pr,
	})
	emitProgress("upload", bucket, key, st.Size(), st.Size(), true, errMsg(err))
	return err
}

// DownloadObject streams an object to a local file with progress events.
func (s *Service) DownloadObject(connName, bucket, key, destPath string) error {
	ctx := context.Background()
	client, _, downloader, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	// Total size via HEAD for accurate percentages.
	var total int64
	if head, err := client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &bucket, Key: &key}); err == nil {
		if head.ContentLength != nil {
			total = *head.ContentLength
		}
	}
	cw := &progressWriterAt{w: f, total: total, bucket: bucket, key: key, lastEmit: time.Now()}
	_, err = downloader.Download(ctx, cw, &s3.GetObjectInput{Bucket: &bucket, Key: &key}) //nolint:staticcheck // goal requires feature/s3/manager
	emitProgress("download", bucket, key, cw.loaded, total, true, errMsg(err))
	return err
}

// progressWriterAt wraps io.WriterAt (required by manager.Downloader, which
// writes ranges out of order and from concurrent part goroutines) and emits
// throttled progress events.
type progressWriterAt struct {
	w     io.WriterAt
	total int64
	// mu guards the progress bookkeeping below: WriteAt runs concurrently.
	mu       sync.Mutex
	loaded   int64 // max(off+n) across chunks
	lastEmit time.Time
	lastPct  float64
	bucket   string
	key      string
}

func (c *progressWriterAt) WriteAt(b []byte, off int64) (int, error) {
	n, err := c.w.WriteAt(b, off)
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := off + int64(n); v > c.loaded {
		c.loaded = v
	}
	pct := 0.0
	if c.total > 0 {
		pct = float64(c.loaded) / float64(c.total) * 100
	}
	if pct-c.lastPct >= 1 || time.Since(c.lastEmit) > 100*time.Millisecond {
		c.lastEmit = time.Now()
		c.lastPct = pct
		emitProgress("download", c.bucket, c.key, c.loaded, c.total, false, "")
	}
	return n, err
}

// DeleteObject removes one object.
func (s *Service) DeleteObject(connName, bucket, key string) error {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &bucket, Key: &key})
	return err
}

// DeleteObjects removes up to 1000 keys per API call.
func (s *Service) DeleteObjects(connName, bucket string, keys []string) (BatchDeleteResult, error) {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return BatchDeleteResult{}, err
	}
	res := BatchDeleteResult{Requested: len(keys)}
	for start := 0; start < len(keys); start += 1000 {
		end := start + 1000
		if end > len(keys) {
			end = len(keys)
		}
		objects := make([]s3types.ObjectIdentifier, 0, end-start)
		for _, k := range keys[start:end] {
			key := k
			objects = append(objects, s3types.ObjectIdentifier{Key: &key})
		}
		out, err := client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: &bucket,
			Delete: &s3types.Delete{Objects: objects},
		})
		if err != nil {
			return res, err
		}
		res.Deleted += len(out.Deleted)
		for _, e := range out.Errors {
			res.Errors = append(res.Errors, FailedKey{Key: deref(e.Key), Err: deref(e.Message)})
		}
	}
	return res, nil
}

// CopyObject copies within or across buckets.
func (s *Service) CopyObject(connName, srcBucket, srcKey, dstBucket, dstKey string) error {
	ctx := context.Background()
	client, _, _, err := s.clients(ctx, connName)
	if err != nil {
		return err
	}
	source := fmt.Sprintf("%s/%s", srcBucket, srcKey)
	_, err = client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     &dstBucket,
		Key:        &dstKey,
		CopySource: &source,
	})
	return err
}

// PickSavePath opens a native save dialog; returns "" when cancelled.
func (s *Service) PickSavePath(defaultName string) (string, error) {
	defer func() { _ = recover() }()
	app := applicationGet()
	if app == nil {
		return "", fmt.Errorf("application not ready")
	}
	d := app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{Filename: defaultName})
	return d.PromptForSingleSelection()
}

// PickUploadFiles opens a native multi-file open dialog; returns nil when cancelled.
func (s *Service) PickUploadFiles() ([]string, error) {
	defer func() { _ = recover() }()
	app := applicationGet()
	if app == nil {
		return nil, fmt.Errorf("application not ready")
	}
	d := app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                   "Select files to upload",
		CanChooseFiles:          true,
		CanChooseDirectories:    false,
		AllowsMultipleSelection: true,
	})
	return d.PromptForMultipleSelection()
}

// PickUploadDirectory opens a native directory open dialog; returns "" when cancelled.
func (s *Service) PickUploadDirectory() (string, error) {
	defer func() { _ = recover() }()
	app := applicationGet()
	if app == nil {
		return "", fmt.Errorf("application not ready")
	}
	d := app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                   "Select folder to upload",
		CanChooseFiles:          false,
		CanChooseDirectories:    true,
		AllowsMultipleSelection: false,
	})
	return d.PromptForSingleSelection()
}

func strPtrIfSet(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func strPtr(s string) *string { return &s }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func errMsg(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}
