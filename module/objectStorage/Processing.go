package objectStorage

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"io"
	"net/url"
)

// CopyObject is server-authorized. Clients receive PUT URLs only for staging.
func (c *Client) CopyObject(ctx context.Context, namespace, source, destination string) error {
	from, err := c.objectKey(namespace, source)
	if err != nil {
		return err
	}
	to, err := c.objectKey(namespace, destination)
	if err != nil {
		return err
	}
	if from == to {
		return ErrInvalidObjectPath
	}
	_, err = c.s3.CopyObject(ctx, &s3.CopyObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(to), CopySource: aws.String(url.PathEscape(c.bucket + "/" + from))})
	if err != nil {
		return ErrInspectFailed
	}
	return nil
}
func (c *Client) OpenObject(ctx context.Context, namespace, path string) (io.ReadCloser, ObjectInfo, error) {
	key, err := c.objectKey(namespace, path)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, ObjectInfo{}, ErrInspectFailed
	}
	return out.Body, ObjectInfo{ContentType: aws.ToString(out.ContentType), SizeBytes: aws.ToInt64(out.ContentLength)}, nil
}
