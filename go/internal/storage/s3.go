package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// S3 is Shrine::Storage::S3: objects in a bucket under a prefix. Objects
// are written without a public ACL; downloads use presigned GET URLs.
type S3 struct {
	Client  *s3.Client
	Presign *s3.PresignClient
	Bucket  string
	Prefix  string
}

// NewS3 returns the S3 storage: prefixes "upload" (store) and
// "upload_cache" (cache), with "rwl_" prepended on a local (not deployed)
// instance, as config/initializers/shrine.rb does.
func NewS3(client *s3.Client, bucket string, deployed bool) *Storage {
	prefix := func(p string) string {
		if !deployed {
			return "rwl_" + p
		}
		return p
	}
	presign := s3.NewPresignClient(client)
	return &Storage{
		Kind:         "s3",
		StoreBackend: &S3{Client: client, Presign: presign, Bucket: bucket, Prefix: prefix("upload")},
		CacheBackend: &S3{Client: client, Presign: presign, Bucket: bucket, Prefix: prefix("upload_cache")},
	}
}

func (b *S3) key(id string) (string, error) {
	if !ValidID(id) {
		return "", ErrInvalidID
	}
	return b.Prefix + "/" + id, nil
}

func notFound(err error) bool {
	var nsk *types.NoSuchKey
	var nf *types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return true
	}
	var api smithy.APIError
	return errors.As(err, &api) && (api.ErrorCode() == "NotFound" || api.ErrorCode() == "NoSuchKey")
}

// Put implements Backend. Bodies that cannot seek are spooled to a
// temporary file first (the SDK signs the payload).
func (b *S3) Put(ctx context.Context, id string, r io.Reader, size int64, contentType string) error {
	key, err := b.key(id)
	if err != nil {
		return err
	}
	body, ok := r.(io.ReadSeeker)
	if !ok {
		tmp, err := os.CreateTemp("", "emma-s3-*")
		if err != nil {
			return fmt.Errorf("put %s: %w", id, err)
		}
		defer func() { tmp.Close(); os.Remove(tmp.Name()) }()
		if size, err = io.Copy(tmp, r); err != nil {
			return fmt.Errorf("put %s: %w", id, err)
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return fmt.Errorf("put %s: %w", id, err)
		}
		body = tmp
	}
	in := &s3.PutObjectInput{Bucket: aws.String(b.Bucket), Key: aws.String(key), Body: body}
	if size >= 0 {
		in.ContentLength = aws.Int64(size)
	}
	if contentType != "" {
		in.ContentType = aws.String(contentType)
	}
	if _, err := b.Client.PutObject(ctx, in); err != nil {
		return fmt.Errorf("put %s: %w", id, err)
	}
	return nil
}

// Open implements Backend.
func (b *S3) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	key, err := b.key(id)
	if err != nil {
		return nil, err
	}
	out, err := b.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.Bucket), Key: aws.String(key)})
	if notFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", id, err)
	}
	return out.Body, nil
}

// Exists implements Backend.
func (b *S3) Exists(ctx context.Context, id string) (bool, error) {
	key, err := b.key(id)
	if err != nil {
		return false, err
	}
	_, err = b.Client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(b.Bucket), Key: aws.String(key)})
	if notFound(err) {
		return false, nil
	}
	return err == nil, err
}

// Delete implements Backend.
func (b *S3) Delete(ctx context.Context, id string) error {
	key, err := b.key(id)
	if err != nil {
		return err
	}
	if _, err := b.Client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(b.Bucket), Key: aws.String(key)}); err != nil && !notFound(err) {
		return fmt.Errorf("delete %s: %w", id, err)
	}
	return nil
}

// URL implements Backend: a presigned GET URL.
func (b *S3) URL(ctx context.Context, id string, expires time.Duration) (string, error) {
	key, err := b.key(id)
	if err != nil {
		return "", err
	}
	req, err := b.Presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.Bucket), Key: aws.String(key)},
		s3.WithPresignExpires(expires))
	if err != nil {
		return "", fmt.Errorf("presign %s: %w", id, err)
	}
	return req.URL, nil
}

// CopyTo copies an object to another location of the same bucket without
// streaming it through the service (used by Promote).
func (b *S3) CopyTo(ctx context.Context, id string, dst *S3, dstID string) error {
	src, err := b.key(id)
	if err != nil {
		return err
	}
	key, err := dst.key(dstID)
	if err != nil {
		return err
	}
	_, err = b.Client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(dst.Bucket),
		Key:        aws.String(key),
		CopySource: aws.String(b.Bucket + "/" + src),
	})
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("copy %s: %w", id, err)
	}
	return nil
}
