package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

var errNotFound = errors.New("review not found")

// Store keeps the reviews in one JSON file and the photos next to it.
type Store struct {
	root    *os.Root
	mu      sync.Mutex
	reviews []Review // in the order of creation
}

// OpenStore reads the reviews from the directory and creates it if needed.
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "photos"), 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	store := &Store{root: root}
	data, err := root.ReadFile("reviews.json")
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &store.reviews)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("read reviews: %w", err), root.Close())
	}
	return store, nil
}

// Close releases the directory.
func (s *Store) Close() error { return s.root.Close() }

// Add saves a new review. The photo goes first: a review never points to a missing file.
func (s *Store) Add(review Review, photo []byte) error {
	if review.PhotoType != "" {
		if err := s.writeFile(photoPath(review.ID), photo); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(append(slices.Clone(s.reviews), review))
}

// Update changes one review. The change is visible only after it is on the disk.
func (s *Store) Update(id string, change func(*Review) error) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reviews := slices.Clone(s.reviews)
	index := slices.IndexFunc(reviews, func(r Review) bool { return r.ID == id })
	if index < 0 {
		return Review{}, errNotFound
	}
	if err := change(&reviews[index]); err != nil {
		return Review{}, err
	}
	return reviews[index], s.save(reviews)
}

// Get returns one review.
func (s *Store) Get(id string) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := slices.IndexFunc(s.reviews, func(r Review) bool { return r.ID == id })
	if index < 0 {
		return Review{}, errNotFound
	}
	return s.reviews[index], nil
}

// List returns the reviews in the state, the oldest first.
func (s *Store) List(state State) []Review {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []Review
	for _, review := range s.reviews {
		if review.State == state {
			found = append(found, review)
		}
	}
	return found
}

// Photo reads the photo of a review.
func (s *Store) Photo(id string) ([]byte, error) { return s.root.ReadFile(photoPath(id)) }

func photoPath(id string) string { return filepath.Join("photos", id) }

func (s *Store) save(reviews []Review) error {
	data, err := json.MarshalIndent(reviews, "", "  ")
	if err != nil {
		return err
	}
	if err := s.writeFile("reviews.json", data); err != nil {
		return err
	}
	s.reviews = reviews
	return nil
}

// writeFile replaces a file at once, so a crash leaves the old one or the new one.
func (s *Store) writeFile(name string, data []byte) error {
	temporary := name + ".tmp"
	file, err := s.root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return s.root.Rename(temporary, name)
}
