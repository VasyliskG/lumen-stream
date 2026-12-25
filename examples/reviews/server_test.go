package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const png = "\x89PNG\r\n\x1a\n"

func (s *site) do(request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	return recorder
}

func (s *site) get(path string) *httptest.ResponseRecorder {
	return s.do(httptest.NewRequest(http.MethodGet, path, nil))
}

func (s *site) getAsOwner(path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.SetBasicAuth("", testPassword)
	return s.do(request)
}

func (s *site) decide(id string, form url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/owner/reviews/"+id, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth("", testPassword)
	return s.do(request)
}

func reviewForm(name, text, photo string) *http.Request {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("name", name)
	_ = form.WriteField("text", text)
	if photo != "" {
		part, _ := form.CreateFormFile("photo", "photo.png")
		_, _ = part.Write([]byte(photo))
	}
	_ = form.Close()
	request := httptest.NewRequest(http.MethodPost, "/reviews", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request
}

func (s *site) send(name, text, photo string) (page string) {
	s.t.Helper()
	response := s.do(reviewForm(name, text, photo))
	if response.Code != http.StatusSeeOther {
		s.t.Fatalf("status = %d: %s", response.Code, response.Body)
	}
	return response.Header().Get("Location")
}

func expectText(t *testing.T, response *httptest.ResponseRecorder, status int, texts ...string) {
	t.Helper()
	if response.Code != status {
		t.Errorf("status = %d, want %d", response.Code, status)
	}
	for _, text := range texts {
		if !strings.Contains(response.Body.String(), text) {
			t.Errorf("no %q in %s", text, response.Body)
		}
	}
}

func TestReviewIsPublicOnlyAfterCheck(t *testing.T) {
	s := newSite(t)
	page := s.send("<b>Олена</b>", "Смачна <script>кава</script>", "")
	expectText(t, s.get(page), http.StatusOK, "Чекає на перевірку")
	if strings.Contains(s.get("/").Body.String(), "кава") {
		t.Error("an unchecked review is public")
	}
	s.work()
	expectText(t, s.get(page), http.StatusOK, "Опубліковано")
	expectText(t, s.get("/"), http.StatusOK, "&lt;b&gt;Олена", "&lt;script&gt;кава")
}

func TestRejectedReviewShowsReason(t *testing.T) {
	s := newSite(t)
	page := s.send("Олена", "погано", "")
	s.work()
	expectText(t, s.get(page), http.StatusOK, "Відхилено", "є заборонене слово")
}

func TestFormProblems(t *testing.T) {
	tests := map[string]struct {
		name, text, photo string
		status            int
		want              string
	}{
		"empty name":   {" ", "Смачно", "", 422, "Вкажіть ім"},
		"long text":    {"Олена", strings.Repeat("ї", maxTextLength+1), "", 422, "до 2000 символів"},
		"control char": {"Олена", "a\x00b", "", 422, "до 2000 символів"},
		"not a photo":  {"Олена", "Смачно", "<svg/>", 422, "лише фото JPEG"},
		"gif":          {"Олена", "Смачно", "GIF89a", 422, "лише фото JPEG"},
		"large photo":  {"Олена", "Смачно", png + strings.Repeat("a", maxPhotoBytes), 422, "Фото завелике"},
		"huge form":    {"Олена", "Смачно", png + strings.Repeat("a", maxFormBytes), 413, "Завеликий файл"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			expectText(t, s.do(reviewForm(test.name, test.text, test.photo)), test.status, test.want)
			if got := s.store.List(StateUnchecked); len(got) != 0 {
				t.Errorf("saved %d reviews", len(got))
			}
		})
	}
}

func TestPhotoOfExactLimit(t *testing.T) {
	s := newSite(t)
	s.send("Олена", "Смачно", png+strings.Repeat("a", maxPhotoBytes-len(png)))
}

func TestOtherSitesCannotPost(t *testing.T) {
	s := newSite(t)
	request := reviewForm("Олена", "Смачно", "")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	expectText(t, s.do(request), http.StatusForbidden, "з іншого сайту")

	s.add("1", "Ну може бути")
	s.work()
	request = httptest.NewRequest(http.MethodPost, "/owner/reviews/1", strings.NewReader("outcome=allow"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", "https://evil.example")
	request.SetBasicAuth("", testPassword)
	expectText(t, s.do(request), http.StatusForbidden)
	s.expect("1", StateAwaiting)
}

func TestOwnerPagesNeedPassword(t *testing.T) {
	s := newSite(t)
	page := s.send("Олена", "Смачно", png)
	s.work()
	id := strings.TrimPrefix(page, "/reviews/")
	for _, path := range []string{"/owner", "/owner/photos/" + id} {
		expectText(t, s.get(path), http.StatusUnauthorized)
	}
	request := httptest.NewRequest(http.MethodPost, "/owner/reviews/"+id, nil)
	request.SetBasicAuth("", "wrong password")
	expectText(t, s.do(request), http.StatusUnauthorized)
	s.expect(id, StateAwaiting)
}

func TestOwnerApprovesPhoto(t *testing.T) {
	s := newSite(t)
	id := strings.TrimPrefix(s.send("Олена", "Смачно", png), "/reviews/")
	s.work()
	expectText(t, s.getAsOwner("/owner"), http.StatusOK, "Олена", "/owner/photos/"+id)
	expectText(t, s.getAsOwner("/owner/photos/"+id), http.StatusOK, png)
	expectText(t, s.get("/photos/"+id), http.StatusNotFound)

	expectText(t, s.decide(id, url.Values{"outcome": {"allow"}}), http.StatusSeeOther)
	s.expect(id, StatePublished)
	photo := s.get("/photos/" + id)
	expectText(t, photo, http.StatusOK, png)
	if got := photo.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("type = %q", got)
	}
	expectText(t, s.getAsOwner("/owner"), http.StatusOK, "Немає відгуків")
}

func TestOwnerRejects(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	s.work()
	expectText(t, s.decide("1", url.Values{"outcome": {"reject"}, "reason": {" "}}), 422, "Напишіть причину")
	expectText(t, s.decide("1", url.Values{"outcome": {"publish"}}), http.StatusBadRequest)
	expectText(t, s.decide("1", url.Values{"outcome": {"reject"}, "reason": {"Не про нас"}}), http.StatusSeeOther)
	expectText(t, s.get("/reviews/1"), http.StatusOK, "Відхилено", "Не про нас")
	expectText(t, s.decide("1", url.Values{"outcome": {"allow"}}), http.StatusConflict)
	s.expect("1", StateRejected)
}

func TestOtherDecisionWins(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	s.work()
	s.service.checks[0].Decision = &Decision{Outcome: verdictReject, Reason: "Не про нас"}
	expectText(t, s.decide("1", url.Values{"outcome": {"allow"}}), http.StatusConflict, "інше рішення")
	s.expect("1", StateRejected)
}

func TestOwnerSeesTrouble(t *testing.T) {
	for status, want := range map[int]string{401: "не приймає ключ", 503: "недоступний"} {
		s := newSite(t)
		s.add("1", "Ну може бути")
		s.work()
		s.service.change(func() { s.service.failWith = status })
		expectText(t, s.getAsOwner("/owner"), http.StatusOK, want)
		expectText(t, s.decide("1", url.Values{"outcome": {"allow"}}), http.StatusBadGateway, "Рішення не збережено", want)
		s.expect("1", StateAwaiting)
	}
}

func TestDecisionOnLostCheck(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	s.work()
	s.service.checks = nil
	expectText(t, s.decide("1", url.Values{"outcome": {"allow"}}), http.StatusConflict, "перевіряється знову")
	s.expect("1", StateUnchecked)
}

func TestKeyStaysOnServer(t *testing.T) {
	s := newSite(t)
	page := s.send("Олена", "Ну може бути", "")
	s.work()
	for _, response := range []*httptest.ResponseRecorder{s.get("/"), s.get(page), s.getAsOwner("/owner")} {
		if strings.Contains(response.Body.String(), testKey) {
			t.Error("the page has the API key")
		}
	}
}

func TestRequestFollowsContract(t *testing.T) {
	s := newSite(t)
	s.send("Олена", "Смачно", png)
	s.work()
	items, _ := s.service.last["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("items = %v", items)
	}
	photo, _ := items[2].(map[string]any)
	if photo["kind"] != "image" || photo["data"] != "iVBORw0KGgo=" {
		t.Errorf("photo = %v", photo)
	}
}
