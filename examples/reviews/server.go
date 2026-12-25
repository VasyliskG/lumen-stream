package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

const (
	// Bigger than the photo limit on purpose: a usual photo from a phone gets a clear
	// message and the text stays in the form, instead of a broken connection.
	maxFormBytes  = 20 << 20
	formMemory    = 1 << 20
	maxPublished  = 100
	refreshPeriod = "5"
	// A person waits for the page, so it gives up earlier than the checker.
	ownerTimeout = 10 * time.Second
)

//go:embed templates static
var assets embed.FS

var photoTypes = []string{"image/jpeg", "image/png", "image/webp"}

// Server is the web site.
type Server struct {
	store        *Store
	moderation   *Moderation
	checker      *Checker
	passwordHash [sha256.Size]byte
	pages        map[string]*template.Template
}

// NewServer returns the handler of the whole site.
func NewServer(store *Store, moderation *Moderation, checker *Checker, password string) (http.Handler, error) {
	s := &Server{
		store: store, moderation: moderation, checker: checker,
		passwordHash: sha256.Sum256([]byte(password)),
		pages:        map[string]*template.Template{},
	}
	functions := template.FuncMap{
		"date":     func(t time.Time) string { return t.Local().Format("02.01.2006, 15:04") },
		"category": categoryName,
	}
	for _, name := range []string{"home", "review", "owner", "message"} {
		page, err := template.New("layout.html").Funcs(functions).
			ParseFS(assets, "templates/layout.html", "templates/"+name+".html")
		if err != nil {
			return nil, err
		}
		s.pages[name] = page
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("POST /reviews", s.createReview)
	mux.HandleFunc("GET /reviews/{id}", s.showReview)
	mux.HandleFunc("GET /photos/{id}", s.publishedPhoto)
	mux.Handle("GET /static/", http.FileServerFS(assets))
	mux.HandleFunc("GET /owner", s.ownerOnly(s.queue))
	mux.HandleFunc("GET /owner/photos/{id}", s.ownerOnly(s.waitingPhoto))
	mux.HandleFunc("POST /owner/reviews/{id}", s.ownerOnly(s.decide))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { s.notFound(w) })

	// The browser itself tells where a request comes from, so forms need no tokens.
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.message(w, http.StatusForbidden, "Запит відхилено", "Форму надіслано з іншого сайту.")
	}))
	return secureHeaders(protection.Handler(mux)), nil
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; "+
			"form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type homePage struct {
	Reviews             []Review
	Name, Text          string
	Errors              map[string]string
	MaxName, MaxText    int
	HasMore, PhotoAgain bool
}

func (s *Server) home(w http.ResponseWriter, _ *http.Request) {
	s.renderHome(w, http.StatusOK, homePage{})
}

func (s *Server) renderHome(w http.ResponseWriter, status int, page homePage) {
	reviews := s.store.List(StatePublished)
	slices.Reverse(reviews)
	if len(reviews) > maxPublished {
		reviews, page.HasMore = reviews[:maxPublished], true
	}
	page.Reviews, page.MaxName, page.MaxText = reviews, maxNameLength, maxTextLength
	s.render(w, status, "home", page)
}

func (s *Server) createReview(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseMultipartForm(formMemory); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.message(w, http.StatusRequestEntityTooLarge, "Завеликий файл", "Фото має бути до 2 МБ.")
			return
		}
		s.message(w, http.StatusBadRequest, "Не вдалося прочитати форму", "Спробуйте надіслати відгук ще раз.")
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	problems := map[string]string{}
	name, ok := cleanText(r.PostFormValue("name"), maxNameLength)
	if !ok {
		problems["name"] = "Вкажіть ім'я, до 50 символів."
	}
	text, ok := cleanText(r.PostFormValue("text"), maxTextLength)
	if !ok {
		problems["text"] = "Напишіть відгук, до 2000 символів."
	}
	photo, photoType, problem := readPhoto(r)
	if problem != "" {
		problems["photo"] = problem
	}
	if len(problems) > 0 {
		s.renderHome(w, http.StatusUnprocessableEntity, homePage{
			Name: name, Text: text, Errors: problems, PhotoAgain: photo != nil,
		})
		return
	}

	review := Review{
		ID: rand.Text(), Name: name, Text: text, PhotoType: photoType,
		CreatedAt: time.Now().UTC(), State: StateUnchecked,
	}
	if err := s.store.Add(review, photo); err != nil {
		slog.Error("cannot save a review", "error", err)
		s.renderHome(w, http.StatusInternalServerError, homePage{
			Name: name, Text: text, PhotoAgain: photo != nil,
			Errors: map[string]string{"form": "Не вдалося зберегти відгук. Спробуйте ще раз."},
		})
		return
	}
	s.checker.Wake()
	http.Redirect(w, r, "/reviews/"+review.ID, http.StatusSeeOther)
}

// readPhoto returns nil without a problem if there is no photo. The type comes from the
// content, because the browser only guesses it from the name of the file.
func readPhoto(r *http.Request) (photo []byte, contentType, problem string) {
	const unreadable = "Не вдалося прочитати фото."
	file, _, err := r.FormFile("photo")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, "", ""
	}
	if err != nil {
		return nil, "", unreadable
	}
	defer func() { _ = file.Close() }()
	photo, err = io.ReadAll(io.LimitReader(file, maxPhotoBytes+1))
	switch {
	case err != nil:
		return nil, "", unreadable
	case len(photo) > maxPhotoBytes:
		return nil, "", "Фото завелике, потрібно до 2 МБ."
	}
	contentType = http.DetectContentType(photo)
	if !slices.Contains(photoTypes, contentType) {
		return nil, "", "Підходять лише фото JPEG, PNG або WebP."
	}
	return photo, contentType, ""
}

// showReview is the page of the author. The random address is the only way to it.
func (s *Server) showReview(w http.ResponseWriter, r *http.Request) {
	review, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.notFound(w)
		return
	}
	if !review.final() {
		w.Header().Set("Refresh", refreshPeriod)
	}
	s.render(w, http.StatusOK, "review", review)
}

func (s *Server) publishedPhoto(w http.ResponseWriter, r *http.Request) {
	s.photo(w, r, StatePublished)
}

func (s *Server) waitingPhoto(w http.ResponseWriter, r *http.Request) {
	s.photo(w, r, StateAwaiting)
}

func (s *Server) photo(w http.ResponseWriter, r *http.Request, state State) {
	review, err := s.store.Get(r.PathValue("id"))
	if err != nil || review.State != state || review.PhotoType == "" {
		s.notFound(w)
		return
	}
	photo, err := s.store.Photo(review.ID)
	if err != nil {
		slog.Error("cannot read a photo", "review", review.ID, "error", err)
		s.notFound(w)
		return
	}
	w.Header().Set("Content-Type", review.PhotoType)
	http.ServeContent(w, r, "", review.CreatedAt, bytes.NewReader(photo))
}

func (s *Server) ownerOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, password, _ := r.BasicAuth()
		hash := sha256.Sum256([]byte(password))
		if subtle.ConstantTimeCompare(hash[:], s.passwordHash[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="owner", charset="UTF-8"`)
			s.message(w, http.StatusUnauthorized, "Сторінка власника", "Потрібен пароль. Ім'я може бути будь-яким.")
			return
		}
		next(w, r)
	}
}

type queueEntry struct {
	Review
	Findings []Finding
}

type ownerPage struct {
	Entries         []queueEntry
	Unchecked       int
	HasMore         bool
	Problem         string
	MaxReasonLength int
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request) {
	page := ownerPage{Unchecked: len(s.store.List(StateUnchecked)), MaxReasonLength: maxReasonLength}
	ctx, cancel := context.WithTimeout(r.Context(), ownerTimeout)
	defer cancel()
	checks, more, err := s.moderation.Queue(ctx)
	if err != nil {
		slog.Warn("cannot read the queue", "error", err)
		page.Problem = ownerProblem(err)
	}
	page.HasMore = more
	reviews := map[string]Review{}
	for _, review := range s.store.List(StateAwaiting) {
		reviews[review.CheckID] = review
	}
	for _, check := range checks {
		// A check without a review here is left from deleted data, nobody needs it.
		if review, ok := reviews[check.ID]; ok {
			page.Entries = append(page.Entries, queueEntry{review, check.Findings})
		}
	}
	s.render(w, http.StatusOK, "owner", page)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	outcome, reason := r.PostFormValue("outcome"), "Схвалено власником"
	switch outcome {
	case verdictAllow:
	case verdictReject:
		var ok bool
		if reason, ok = cleanText(r.PostFormValue("reason"), maxReasonLength); !ok {
			s.ownerMessage(w, http.StatusUnprocessableEntity, "Напишіть причину відмови, її побачить автор.")
			return
		}
	default:
		s.ownerMessage(w, http.StatusBadRequest, "Невідоме рішення.")
		return
	}
	review, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.notFound(w)
		return
	}
	if review.State != StateAwaiting {
		s.ownerMessage(w, http.StatusConflict, "Цей відгук уже не чекає на рішення.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ownerTimeout)
	defer cancel()
	check, err := s.moderation.Decide(ctx, review.CheckID, outcome, reason)
	conflict := hasStatus(err, http.StatusConflict)
	switch {
	case conflict: // decided in another window or by another program with the same client
		check, err = s.moderation.Get(ctx, review.CheckID)
	case hasStatus(err, http.StatusNotFound):
		if err = sendAgain(s.store, review.ID); err == nil {
			s.checker.Wake()
			s.ownerMessage(w, http.StatusConflict, "Сервіс модерації втратив цю перевірку. Відгук перевіряється знову.")
			return
		}
	}
	if err == nil {
		_, err = s.store.Update(review.ID, func(stored *Review) error { return stored.apply(check) })
	}
	switch {
	case err != nil:
		slog.Warn("cannot store a decision", "review", review.ID, "error", err)
		s.ownerMessage(w, http.StatusBadGateway, "Рішення не збережено. "+ownerProblem(err))
	case conflict:
		s.ownerMessage(w, http.StatusConflict, "Щодо цього відгуку вже є інше рішення, його й застосовано.")
	default:
		http.Redirect(w, r, "/owner", http.StatusSeeOther)
	}
}

func ownerProblem(err error) string {
	switch {
	case hasStatus(err, http.StatusTooManyRequests):
		return "Вичерпано ліміт запитів до сервісу модерації. Спробуйте за хвилину."
	case hasStatus(err, http.StatusUnauthorized), hasStatus(err, http.StatusForbidden):
		return "Сервіс модерації не приймає ключ. Нові відгуки чекають."
	default:
		return "Сервіс модерації зараз недоступний. Нові відгуки чекають."
	}
}

type messagePage struct{ Title, Text, BackURL, BackText string }

func (s *Server) message(w http.ResponseWriter, status int, title, text string) {
	s.render(w, status, "message", messagePage{title, text, "/", "До відгуків"})
}

func (s *Server) ownerMessage(w http.ResponseWriter, status int, text string) {
	s.render(w, status, "message", messagePage{"Черга відгуків", text, "/owner", "До черги"})
}

func (s *Server) notFound(w http.ResponseWriter) {
	s.message(w, http.StatusNotFound, "Сторінку не знайдено", "Можливо, адресу скопійовано не повністю.")
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	var page bytes.Buffer
	if err := s.pages[name].Execute(&page, data); err != nil {
		slog.Error("cannot render a page", "page", name, "error", err)
		http.Error(w, "Внутрішня помилка", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = page.WriteTo(w)
}
