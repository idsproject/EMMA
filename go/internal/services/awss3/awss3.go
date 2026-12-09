// Package awss3 is the Go counterpart of AwsS3Service
// (app/services/aws_s3_service/**) and AwsConcern: the shared S3 client
// constructor for the IDS AWS account, the bucket of each repository, and
// the bucket listings shown on GET /upload/admin.
//
// The "partner repository workflow" submission queues (creation,
// modification and removal request packages written to a partner's S3 drop
// site) are not reachable in this slice: with Upload::SELECT_REPO false every
// submission is EMMA-native, and the partner drop-site writer belongs to
// slice 7 (section 4c). BucketFor returns a partner queue only when the
// partner flag is on and its bucket is configured. TODO(Q3)/TODO(Q4):
// partner queue buckets are decided with Internet Archive / BiblioVault.
package awss3

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Options configure the S3 client.
type Options struct {
	Region    string
	AccessKey string
	SecretKey string
	// Endpoint overrides the S3 endpoint (tests; S3-compatible services),
	// with path-style addressing.
	Endpoint string
}

// NewClient returns an S3 client. Without static keys the default AWS
// credential chain (environment, shared config, IAM role) applies, as the
// Rails aws-sdk did.
func NewClient(ctx context.Context, o Options) (*s3.Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(o.Region)}
	if o.AccessKey != "" && o.SecretKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(o.AccessKey, o.SecretKey, "")))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return s3.NewFromConfig(cfg, func(so *s3.Options) {
		if o.Endpoint != "" {
			so.BaseEndpoint = aws.String(o.Endpoint)
			so.UsePathStyle = true
			so.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			so.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		}
	}), nil
}

// Object is one S3 object (AwsHelper::S3_OBJECT_VALUES plus the prefix).
type Object struct {
	Prefix       string    `json:"prefix"`
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
}

// Service lists repository buckets.
type Service struct {
	Client *s3.Client
	// Buckets maps a repository ("emma", "internetArchive", ...) to its
	// bucket; only configured repositories are present.
	Buckets map[string]string
}

// BucketFor is AwsS3Service#bucket_for.
func (s *Service) BucketFor(repo string) (string, error) {
	if b := s.Buckets[repo]; b != "" {
		return b, nil
	}
	return "", fmt.Errorf("no bucket for repository %q", repo)
}

// Repositories is AwsConcern#get_aws_repositories for "*": the partner
// queues (sorted, ACE excluded) followed by "emma".
func (s *Service) Repositories() []string {
	var out []string
	for repo := range s.Buckets {
		if repo != "emma" && repo != "ace" {
			out = append(out, repo)
		}
	}
	sort.Strings(out)
	if _, ok := s.Buckets["emma"]; ok {
		out = append(out, "emma")
	}
	return out
}

// ListObjects is AwsS3Service#aws_list_objects: every object of a bucket.
func (s *Service) ListObjects(ctx context.Context, bucket string) ([]Object, error) {
	if s.Client == nil {
		return nil, fmt.Errorf("no S3 client configured")
	}
	var out []Object
	p := s3.NewListObjectsV2Paginator(s.Client, &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", bucket, err)
		}
		for _, o := range page.Contents {
			key := aws.ToString(o.Key)
			obj := Object{Key: key, Size: aws.ToInt64(o.Size), Prefix: PrefixOf(key)}
			if o.LastModified != nil {
				obj.LastModified = *o.LastModified
			}
			out = append(out, obj)
		}
	}
	return out, nil
}

// PrefixOf is AwsHelper#prefix_of: the key up to and including its last
// "/" ("" for a key without one).
func PrefixOf(key string) string {
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		return key[:i+1]
	}
	return ""
}

// Table is AwsConcern#get_s3_object_table: the objects of each repository
// bucket, in repository order.
type Table struct {
	Buckets []string
	Objects map[string][]Object
}

// ObjectTable lists every repository bucket.
func (s *Service) ObjectTable(ctx context.Context) (Table, error) {
	t := Table{Objects: map[string][]Object{}}
	for _, repo := range s.Repositories() {
		b := s.Buckets[repo]
		objs, err := s.ListObjects(ctx, b)
		if err != nil {
			return t, err
		}
		sort.SliceStable(objs, func(i, j int) bool {
			if objs[i].Prefix != objs[j].Prefix {
				return objs[i].Prefix < objs[j].Prefix
			}
			return path.Base(objs[i].Key) < path.Base(objs[j].Key)
		})
		t.Buckets = append(t.Buckets, b)
		t.Objects[b] = objs
	}
	return t, nil
}
