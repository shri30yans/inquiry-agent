package blobstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

var ErrTooLarge = errors.New("blobstore: object exceeds size limit")

type Info struct {
	Size   int64
	SHA256 string
}

type Store interface {
	Put(context.Context, string, io.Reader, int64) (Info, error)
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type Local struct{ root string }

func NewLocal(root string) (*Local, error) {
	if root == "" {
		return nil, errors.New("blobstore: root directory is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("blobstore: resolve root: %w", err)
	}
	if abs == string(filepath.Separator) {
		return nil, errors.New("blobstore: filesystem root cannot be used for attachments")
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, fmt.Errorf("blobstore: create root: %w", err)
	}
	return &Local{root: abs}, nil
}

func (s *Local) Put(ctx context.Context, key string, input io.Reader, maxBytes int64) (Info, error) {
	if err := validKey(key); err != nil {
		return Info{}, err
	}
	if maxBytes <= 0 {
		return Info{}, errors.New("blobstore: size limit must be positive")
	}
	temp, err := os.CreateTemp(s.root, ".pending-*")
	if err != nil {
		return Info{}, fmt.Errorf("blobstore: create temporary object: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err = temp.Chmod(0600); err != nil {
		temp.Close()
		return Info{}, fmt.Errorf("blobstore: protect temporary object: %w", err)
	}
	hash := sha256.New()
	count, copyErr := io.Copy(io.MultiWriter(temp, hash), io.LimitReader(contextReader{ctx: ctx, reader: input}, maxBytes+1))
	if copyErr != nil {
		temp.Close()
		return Info{}, fmt.Errorf("blobstore: write object: %w", copyErr)
	}
	if count > maxBytes {
		temp.Close()
		return Info{}, ErrTooLarge
	}
	if err = temp.Sync(); err != nil {
		temp.Close()
		return Info{}, fmt.Errorf("blobstore: sync object: %w", err)
	}
	if err = temp.Close(); err != nil {
		return Info{}, fmt.Errorf("blobstore: close object: %w", err)
	}
	dest := filepath.Join(s.root, key)
	if err = os.Link(tempName, dest); err != nil {
		return Info{}, fmt.Errorf("blobstore: publish object: %w", err)
	}
	return Info{Size: count, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func (s *Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validKey(key); err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(s.root, key))
	if err != nil {
		return nil, fmt.Errorf("blobstore: open object: %w", err)
	}
	return f, nil
}

func (s *Local) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validKey(key); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.root, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("blobstore: delete object: %w", err)
	}
	return nil
}

func validKey(key string) error {
	id, err := uuid.Parse(key)
	if err != nil || id.String() != key {
		return errors.New("blobstore: invalid object key")
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
