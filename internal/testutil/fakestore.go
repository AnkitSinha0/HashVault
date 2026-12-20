package testutil

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/storage"
)

// ErrStoreDown is what FakeStore returns from a DeleteObject told to fail.
var ErrStoreDown = errors.New("store down")

// FakeStore is an in-memory ObjectStore. It keeps only what the store would
// record about each object, not the bytes.
type FakeStore struct {
	mu      sync.Mutex
	objects map[string]storage.ObjectInfo
	// failAfter makes DeleteObject fail once this many deletes succeeded.
	// Negative means never.
	failAfter int
	// deletes counts successful DeleteObject calls per key.
	deletes map[string]int
}

func NewFakeStore() *FakeStore {
	return &FakeStore{objects: map[string]storage.ObjectInfo{}, failAfter: -1, deletes: map[string]int{}}
}

// Deletes reports how many times key was deleted.
func (s *FakeStore) Deletes(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deletes[key]
}

// Put stands in for the client's upload to its presigned URL.
func (s *FakeStore) Put(key string, info storage.ObjectInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = info
}

func (s *FakeStore) Has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.objects[key]
	return ok
}

// FailDeletesAfter lets n more deletes succeed and fails the rest.
// Pass a negative n to stop failing.
func (s *FakeStore) FailDeletesAfter(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failAfter = n
}

func (s *FakeStore) PresignPutURL(_ context.Context, key string, _ int64, _ string, _ time.Duration) (string, error) {
	return "put:" + key, nil
}

func (s *FakeStore) PresignGetURL(_ context.Context, key, _ string, _ time.Duration) (string, error) {
	return "get:" + key, nil
}

func (s *FakeStore) StatObject(_ context.Context, key string) (*storage.ObjectInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, ok := s.objects[key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return &info, nil
}

func (s *FakeStore) CopyObject(_ context.Context, src, dst, srcETag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, ok := s.objects[src]
	if !ok || info.ETag != srcETag {
		return storage.ErrObjectNotFound
	}
	s.objects[dst] = info
	return nil
}

func (s *FakeStore) DeleteObject(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failAfter == 0 {
		return ErrStoreDown
	}
	if s.failAfter > 0 {
		s.failAfter--
	}
	delete(s.objects, key)
	s.deletes[key]++
	return nil
}

var _ storage.ObjectStore = (*FakeStore)(nil)
