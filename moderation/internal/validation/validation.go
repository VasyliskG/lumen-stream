// Package validation describes invalid input in a form that clients can show.
package validation

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Error lists invalid input by field name.
type Error struct {
	Fields map[string]string
}

func (e *Error) Error() string {
	return "invalid input"
}

// Field returns an error about one field.
func Field(name, message string) error {
	return &Error{Fields: map[string]string{name: message}}
}

// Checker collects messages for several fields.
type Checker struct {
	fields map[string]string
}

// Fail adds a message. The first message of a field stays.
func (c *Checker) Fail(field, message string) {
	if c.fields == nil {
		c.fields = map[string]string{}
	}
	if _, ok := c.fields[field]; !ok {
		c.fields[field] = message
	}
}

// Line checks a one-line text: its length in characters and its content.
func (c *Checker) Line(field, value string, minLength, maxLength int) {
	if n := utf8.RuneCountInString(value); n < minLength || n > maxLength {
		c.Fail(field, fmt.Sprintf("must be %d to %d characters long", minLength, maxLength))
	}
	if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
		c.Fail(field, "must not contain control characters")
	}
}

// Text checks a text that may have several lines: its length in characters and
// its content. PostgreSQL cannot store the zero character.
func (c *Checker) Text(field, value string, minLength, maxLength int) {
	if n := utf8.RuneCountInString(value); n < minLength || n > maxLength {
		c.Fail(field, fmt.Sprintf("must be %d to %d characters long", minLength, maxLength))
	}
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		c.Fail(field, "must not contain zero characters")
	}
}

// Err returns the collected messages, or nil.
func (c *Checker) Err() error {
	if len(c.fields) == 0 {
		return nil
	}
	return &Error{Fields: c.fields}
}
