// Package storage uploads files to a public Supabase Storage bucket. Nothing touches local disk.
package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL    string // SUPABASE_URL
	serviceKey string
	bucket     string
	http       *http.Client
}

func New(baseURL, serviceKey, bucket string) *Client {
	return &Client{baseURL: baseURL, serviceKey: serviceKey, bucket: bucket, http: &http.Client{Timeout: 30 * time.Second}}
}

// PublicPrefix is where the bucket's files are served; the markdown sanitizer only allows images from here.
func (c *Client) PublicPrefix() string {
	return c.baseURL + "/storage/v1/object/public/" + c.bucket + "/"
}

// Put streams body to path and returns its public URL.
func (c *Client) Put(ctx context.Context, path, contentType string, body io.Reader) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/storage/v1/object/"+c.bucket+"/"+path, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)
	req.Header.Set("apikey", c.serviceKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "max-age=31536000") // file names are never reused, so caches can keep them
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", fmt.Errorf("storage put %s: %d %s", path, res.StatusCode, msg)
	}
	return c.PublicPrefix() + path, nil
}

// Delete removes the file at path.
func (c *Client) Delete(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/storage/v1/object/"+c.bucket+"/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)
	req.Header.Set("apikey", c.serviceKey)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("storage delete %s: %d %s", path, res.StatusCode, msg)
	}
	return nil
}
