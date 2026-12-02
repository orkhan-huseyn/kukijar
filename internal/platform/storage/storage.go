// Package storage uploads files to a public Supabase Storage bucket. Nothing touches local disk.
package storage

import (
	"context"
	"errors"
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

// ErrNotFound is returned by Get when nothing is stored at the path.
var ErrNotFound = errors.New("storage: not found")

// Get reads a public file, up to 10 MB.
func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.PublicPrefix()+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusBadRequest: // Supabase answers 400 for missing objects
		return nil, ErrNotFound
	case res.StatusCode >= 300:
		return nil, fmt.Errorf("storage get %s: %d", path, res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 10<<20))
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
