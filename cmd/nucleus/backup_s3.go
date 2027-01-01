package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"golang.org/x/sync/errgroup"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var (
	s3BucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	s3RegionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	s3PrefixPattern = regexp.MustCompile(`^[a-zA-Z0-9_./-]{0,512}$`)
)

func validateS3(cfg *httpadapter.BackupS3Input) error {
	endpoint, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" ||
		endpoint.RawPath != "" || (endpoint.Path != "" && endpoint.Path != "/") {
		return pipeline.Errorf(pipeline.CodeValidation, "enter an HTTPS S3 endpoint without a path, credentials, query, or fragment")
	}
	if ip, err := netip.ParseAddr(endpoint.Hostname()); err == nil && !publicBackupIP(ip) {
		return pipeline.Errorf(pipeline.CodeValidation, "the S3 endpoint must be publicly reachable")
	}
	cfg.Endpoint = "https://" + strings.ToLower(endpoint.Host)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if !s3BucketPattern.MatchString(cfg.Bucket) || strings.Contains(cfg.Bucket, "..") {
		return pipeline.Errorf(pipeline.CodeValidation, "enter a valid S3 bucket name")
	}
	if !s3RegionPattern.MatchString(cfg.Region) {
		return pipeline.Errorf(pipeline.CodeValidation, "enter a valid S3 region")
	}
	if !s3PrefixPattern.MatchString(cfg.Prefix) {
		return pipeline.Errorf(pipeline.CodeValidation, "enter a prefix using letters, numbers, dots, hyphens, underscores or slashes")
	}
	for _, part := range strings.Split(cfg.Prefix, "/") {
		if part == "." || part == ".." {
			return pipeline.Errorf(pipeline.CodeValidation, "the S3 prefix cannot contain relative path components")
		}
	}
	if strings.ContainsAny(cfg.AccessKey+cfg.SecretKey, "\r\n\x00") {
		return pipeline.Errorf(pipeline.CodeValidation, "enter credentials without line breaks")
	}
	return nil
}

var specialBackupNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicBackupIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, block := range specialBackupNetworks {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve at dial time and connect to the checked IP directly. The HTTPS
// transport still verifies the certificate against the configured hostname.
func dialBackupEndpoint(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	var failures []error
	for _, ip := range addresses {
		if !publicBackupIP(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	if len(failures) == 0 {
		return nil, errors.New("no public S3 endpoint address")
	}
	return nil, errors.Join(failures...)
}

func uploadS3Backup(ctx context.Context, cfg httpadapter.BackupS3Input, set string) (string, error) {
	transport := &http.Transport{
		DialContext:           dialBackupEndpoint,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	defer transport.CloseIdleConnections()
	return uploadS3BackupWithClient(ctx, cfg, set, &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
}

func uploadS3BackupWithClient(ctx context.Context, cfg httpadapter.BackupS3Input, set string, httpClient aws.HTTPClient) (string, error) {
	if err := validateS3(&cfg); err != nil {
		return "", err
	}
	client := s3.New(s3.Options{
		Region:                     cfg.Region,
		BaseEndpoint:               aws.String(cfg.Endpoint),
		UsePathStyle:               true,
		Credentials:                credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		HTTPClient:                 httpClient,
	})
	uploader := transfermanager.New(client, func(o *transfermanager.Options) {
		o.Concurrency = 2
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})
	key := path.Join(cfg.Prefix, uuid.NewV7().String(), filepath.Base(set))
	err := uploadBackupSet(ctx, set, func(ctx context.Context, rel string, body io.Reader) error {
		_, err := uploader.UploadObject(ctx, &transfermanager.UploadObjectInput{
			Bucket: aws.String(cfg.Bucket),
			Key:    aws.String(path.Join(key, rel)),
			Body:   body,
		})
		return err
	})
	return key, err
}

// uploads is how many files go to the object store at a time. A set has a
// small file for each page, and one by one each waits for its own answer.
const uploads = 8

// uploadBackupSet calls upload for several files at a time, and publishes the
// manifest last. A failed upload can leave objects behind, but a partial set
// has no manifest and cannot be accepted by restore.
func uploadBackupSet(ctx context.Context, set string, upload func(context.Context, string, io.Reader) error) error {
	put := func(ctx context.Context, rel string) error {
		f, err := os.Open(filepath.Join(set, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		defer f.Close()
		return upload(ctx, rel, f)
	}
	var files []string
	err := filepath.WalkDir(set, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return errors.New("unexpected file in backup set")
		}
		rel, err := filepath.Rel(set, name)
		if err == nil && rel != sqlite.ManifestName {
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		return err
	}
	g, group := errgroup.WithContext(ctx)
	g.SetLimit(uploads)
	for _, rel := range files {
		g.Go(func() error {
			if err := group.Err(); err != nil {
				return err // another file failed first
			}
			return put(group, rel)
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	return put(ctx, sqlite.ManifestName)
}
