package main

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// filmTags is how many tags of a film count, the limit of one video on the
// platform.
const filmTags = 15

// description is what the author of a video could write about it. The tags are
// an exception: viewers of MovieLens add them after they have seen the film.
type description struct {
	title  string // without the year
	year   string
	genres []string
	tags   []string
}

// Kinds of text for the embeddings.
const (
	textTitle  = "title"
	textGenres = "title-genres"
	textYear   = "title-year-genres"
	textTags   = "title-genres-tags"
)

var textKinds = []string{textTitle, textGenres, textYear, textTags}

func (d description) text(kind string) string {
	parts := []string{d.title}
	if kind == textYear && d.year != "" {
		parts[0] += " (" + d.year + ")"
	}
	if kind != textTitle && len(d.genres) > 0 {
		parts = append(parts, strings.Join(d.genres, ", "))
	}
	if kind == textTags && len(d.tags) > 0 {
		parts = append(parts, strings.Join(d.tags, ", "))
	}
	return strings.Join(strings.Fields(strings.Join(parts, ". ")), " ")
}

// texts has one line for every film of the catalog, in its order.
func texts(films []description, kind string) []byte {
	var all bytes.Buffer
	for _, film := range films {
		all.WriteString(film.text(kind))
		all.WriteByte('\n')
	}
	return all.Bytes()
}

var (
	yearAtEnd = regexp.MustCompile(`^(.*?)\s*\((\d{4})\)$`)
	// MovieLens writes "Matrix, The", but authors of videos do not.
	articleAtEnd = regexp.MustCompile(`^([^(]*), (The|A|An)( \(.*)?$`)
)

func splitTitle(title string) (name, year string) {
	name = strings.TrimSpace(title)
	if found := yearAtEnd.FindStringSubmatch(name); found != nil {
		name, year = found[1], found[2]
	}
	if found := articleAtEnd.FindStringSubmatch(name); found != nil {
		name = found[2] + " " + found[1] + found[3]
	}
	return name, year
}

func (a archive) describe(catalog []film, genres []string) ([]description, error) {
	file, err := a.open("tags.csv")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	tags, err := readTags(file, catalog)
	if err != nil {
		return nil, err
	}
	result := make([]description, len(catalog))
	for i, f := range catalog {
		result[i].title, result[i].year = splitTitle(f.title)
		result[i].tags = tags[i]
		for _, genre := range f.genres {
			result[i].genres = append(result[i].genres, genres[genre])
		}
	}
	return result, nil
}

// readTags returns the tags of every film that most users gave.
func readTags(r io.Reader, catalog []film) ([][]string, error) {
	positions := make(map[int64]int32, len(catalog))
	for i, f := range catalog {
		positions[f.id] = int32(i) //nolint:gosec // a catalog is far smaller than 2^31
	}
	counts := make([]map[string]int, len(catalog))
	err := readCSV(r, []string{"userId", "movieId", "tag", "timestamp"}, func(record []string) error {
		id, err := strconv.ParseInt(record[1], 10, 64)
		if err != nil {
			return err
		}
		item, known := positions[id]
		if !known {
			return fmt.Errorf("movie %d is not in movies.csv", id)
		}
		tag := strings.Join(strings.Fields(strings.ToLower(record[2])), " ")
		if tag == "" {
			return nil
		}
		if counts[item] == nil {
			counts[item] = map[string]int{}
		}
		counts[item][strings.Clone(tag)]++
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tags.csv: %w", err)
	}
	result := make([][]string, len(catalog))
	for i, count := range counts {
		result[i] = slices.SortedFunc(maps.Keys(count), func(a, b string) int {
			return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b))
		})
		result[i] = result[i][:min(len(result[i]), filmTags)]
	}
	return result, nil
}

// genresAndTags are the features of the platform, where the category counts as
// one more tag.
func genresAndTags(films []description) [][]int32 {
	return features(films, func(film description) []string { return film.tags })
}

// genresAndWords say how much of the gain of a model comes from equal words in
// the titles, for example in the parts of one series.
func genresAndWords(films []description) [][]int32 {
	return features(films, func(film description) []string {
		return strings.FieldsFunc(strings.ToLower(film.title), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	})
}

// features are the genres of every film and something else, as numbers in
// ascending order without repeats.
func features(films []description, others func(description) []string) [][]int32 {
	numbers := map[string]int32{}
	result := make([][]int32, len(films))
	for i, film := range films {
		var names []string
		for _, genre := range film.genres {
			names = append(names, "genre:"+genre)
		}
		for _, other := range others(film) {
			names = append(names, "other:"+other)
		}
		for _, name := range names {
			if _, known := numbers[name]; !known {
				numbers[name] = int32(len(numbers)) //nolint:gosec // there are far fewer names than 2^31
			}
			result[i] = append(result[i], numbers[name])
		}
		slices.Sort(result[i])
		result[i] = slices.Compact(result[i])
	}
	return result
}

// runTexts writes the texts for experiments/embeddings.
func runTexts(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("receval texts", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "", "MovieLens archive, for example ml-32m.zip")
	kind := flags.String("kind", textGenres, "one of: "+strings.Join(textKinds, ", "))
	output := flags.String("out", "", "file for the texts, one line per film")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *data == "" || *output == "" || flags.NArg() > 0 {
		return errors.New("texts needs -data and -out and has no arguments")
	}
	if !slices.Contains(textKinds, *kind) {
		return fmt.Errorf("unknown kind %q", *kind)
	}
	files, err := openArchive(*data)
	if err != nil {
		return err
	}
	defer func() { _ = files.Close() }()
	catalog, genres, err := files.readFilms()
	if err != nil {
		return err
	}
	films, err := files.describe(catalog, genres)
	if err != nil {
		return err
	}
	return os.WriteFile(*output, texts(films, *kind), 0o644) //nolint:gosec // titles are public
}

// vectorFile is the first line of a file from experiments/embeddings. Numbers
// follow it, float32 in little endian, one row per text.
type vectorFile struct {
	Model    string `json:"model"`
	Revision string `json:"revision"`
	// ModelSHA256 is the sum of the ONNX file.
	ModelSHA256 string `json:"modelSha256"`
	Precision   string `json:"precision"`
	TextsSHA256 string `json:"textsSha256"`
	Rows        int    `json:"rows"`
	Width       int    `json:"width"`
	// Text is the kind of text. It is found by the sum and not taken from the file.
	Text string `json:"text"`
}

// readVectors refuses vectors that were not made from the texts of this archive.
// It moves the centre of all vectors to zero: the cosine of any two texts of
// these models is well above zero, and that common part would hide the rest.
func readVectors(name string, films []description) (vectorFile, embeddings, error) {
	file, err := os.Open(name) //nolint:gosec // the user names the file
	if err != nil {
		return vectorFile{}, embeddings{}, err
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReaderSize(file, 1<<20)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: %w", name, err)
	}
	var header vectorFile
	if err := json.Unmarshal(line, &header); err != nil {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: %w", name, err)
	}
	if header.Rows != len(films) || header.Width < 1 || header.Width > 4096 {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: %d vectors of %d numbers for %d films", name, header.Rows, header.Width, len(films))
	}
	header.Text = ""
	for _, kind := range textKinds {
		if sum := sha256.Sum256(texts(films, kind)); hex.EncodeToString(sum[:]) == header.TextsSHA256 {
			header.Text = kind
		}
	}
	if header.Text == "" {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: the vectors are made from other texts", name)
	}
	e := embeddings{width: header.Width, data: make([]float32, header.Rows*header.Width)}
	if err := binary.Read(reader, binary.LittleEndian, e.data); err != nil {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: %w", name, err)
	}
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		return vectorFile{}, embeddings{}, fmt.Errorf("%s: there is something after the vectors", name)
	}
	e.center()
	return header, e, nil
}

func (e embeddings) center() {
	middle := make([]float64, e.width)
	for i, value := range e.data {
		middle[i%e.width] += float64(value)
	}
	rows := len(e.data) / e.width
	for start := 0; start < len(e.data); start += e.width {
		row, length := e.data[start:start+e.width], 0.0
		for i := range row {
			row[i] -= float32(middle[i] / float64(rows))
			length += float64(row[i]) * float64(row[i])
		}
		if length > 0 {
			for i := range row {
				row[i] /= float32(math.Sqrt(length))
			}
		}
	}
}
