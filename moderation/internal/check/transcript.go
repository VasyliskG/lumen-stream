package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
)

// storedWord is a word of a transcript in the database.
type storedWord struct {
	Text    string `json:"text"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
}

func encodeTranscript(transcript analysis.Transcript) ([]byte, error) {
	phrases := make([][]storedWord, 0, len(transcript))
	for _, u := range transcript {
		words := make([]storedWord, 0, len(u))
		for _, w := range u {
			words = append(words, storedWord{w.Text, w.Start.Milliseconds(), w.End.Milliseconds()})
		}
		phrases = append(phrases, words)
	}
	raw, err := json.Marshal(phrases)
	if err != nil {
		return nil, fmt.Errorf("encode transcript: %w", err)
	}
	return raw, nil
}

// transcript reads the words of the sound in a check. It is nil when nothing listened.
// The database gives them and not the analysis, so a repeated request gets them too.
func (s *Service) transcript(ctx context.Context, checkID uuid.UUID) (*analysis.Transcript, error) {
	raw, err := s.q.GetWords(ctx, checkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read transcript: %w", err)
	}
	var phrases [][]storedWord
	if err := json.Unmarshal(raw, &phrases); err != nil {
		return nil, fmt.Errorf("decode transcript: %w", err)
	}
	transcript := make(analysis.Transcript, 0, len(phrases))
	for _, words := range phrases {
		u := make(analysis.Utterance, 0, len(words))
		for _, w := range words {
			u = append(u, analysis.Word{
				Text: w.Text, Start: time.Duration(w.StartMs) * time.Millisecond, End: time.Duration(w.EndMs) * time.Millisecond,
			})
		}
		transcript = append(transcript, u)
	}
	return &transcript, nil
}
