package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
)

// positiveFrom is the lowest rating that counts as a positive interaction.
const positiveFrom = 4

// rating is one line of ratings.csv. The item is a position in the catalog.
type rating struct {
	time     int64
	item     int32
	positive bool
}

// archive is a MovieLens archive. It is read without unpacking.
type archive struct {
	*zip.ReadCloser
}

func openArchive(name string) (archive, error) {
	reader, err := zip.OpenReader(name)
	return archive{reader}, err
}

// open finds a file in the only folder of the archive.
func (a archive) open(name string) (io.ReadCloser, error) {
	for _, file := range a.File {
		if path.Base(file.Name) == name {
			return file.Open()
		}
	}
	return nil, fmt.Errorf("the archive has no %s", name)
}

// readCatalog returns the movie identifiers in ascending order.
func (a archive) readCatalog() ([]int64, error) {
	file, err := a.open("movies.csv")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readCatalog(file)
}

// readRatings calls handle for every user, see the function with this name.
func (a archive) readRatings(catalog []int64, handle func(user int64, ratings []rating)) error {
	file, err := a.open("ratings.csv")
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return readRatings(file, catalog, handle)
}

func readCatalog(r io.Reader) ([]int64, error) {
	var catalog []int64
	err := readCSV(r, []string{"movieId", "title", "genres"}, func(record []string) error {
		id, err := strconv.ParseInt(record[0], 10, 64)
		catalog = append(catalog, id)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("movies.csv: %w", err)
	}
	slices.Sort(catalog)
	if len(slices.Compact(slices.Clone(catalog))) != len(catalog) {
		return nil, errors.New("movies.csv: a movie is listed twice")
	}
	return catalog, nil
}

// readRatings calls handle once for every user. The slice is valid only during
// the call. The files are ordered by user and movie; the order is checked,
// because a user in two places or a repeated rating would break the split.
func readRatings(r io.Reader, catalog []int64, handle func(user int64, ratings []rating)) error {
	positions := make(map[int64]int32, len(catalog))
	for i, id := range catalog {
		positions[id] = int32(i) //nolint:gosec // a catalog is far smaller than 2^31
	}
	var (
		user, movie int64
		ratings     []rating
	)
	err := readCSV(r, []string{"userId", "movieId", "rating", "timestamp"}, func(record []string) error {
		nextUser, errUser := strconv.ParseInt(record[0], 10, 64)
		nextMovie, errMovie := strconv.ParseInt(record[1], 10, 64)
		value, errValue := strconv.ParseFloat(record[2], 64)
		at, errTime := strconv.ParseInt(record[3], 10, 64)
		if err := errors.Join(errUser, errMovie, errValue, errTime); err != nil {
			return err
		}
		item, known := positions[nextMovie]
		if !known {
			return fmt.Errorf("movie %d is not in movies.csv", nextMovie)
		}
		if len(ratings) > 0 && (nextUser < user || nextUser == user && nextMovie <= movie) {
			return errors.New("the lines are not ordered by user and movie")
		}
		if len(ratings) > 0 && nextUser != user {
			handle(user, ratings)
			ratings = ratings[:0]
		}
		user, movie = nextUser, nextMovie
		ratings = append(ratings, rating{time: at, item: item, positive: value >= positiveFrom})
		return nil
	})
	if err != nil {
		return fmt.Errorf("ratings.csv: %w", err)
	}
	if len(ratings) > 0 {
		handle(user, ratings)
	}
	return nil
}

func readCSV(r io.Reader, header []string, handle func(record []string) error) error {
	reader := csv.NewReader(r)
	reader.ReuseRecord = true
	record, err := reader.Read()
	if err != nil {
		return err
	}
	if !slices.Equal(record, header) {
		return fmt.Errorf("the columns are %q, want %q", record, header)
	}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := handle(record); err != nil {
			line, _ := reader.FieldPos(0)
			return fmt.Errorf("line %d: %w", line, err)
		}
	}
}

// checksum tells exactly which data a result belongs to.
func checksum(name string) (string, error) {
	file, err := os.Open(name) //nolint:gosec // the user names the file
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
