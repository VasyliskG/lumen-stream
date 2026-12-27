package httpapi

import (
	"bytes"
	"errors"
	"mime"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const (
	contractFile   = "../../../api/platform.yaml"
	contractPrefix = "/api/v1"
)

// contract checks answers against the OpenAPI file. The schemas of OpenAPI 3.1
// are ordinary JSON Schema, so a general validator is enough.
type contract struct {
	doc      map[string]any
	mu       sync.Mutex // the compiler is not safe for parallel use
	compiler *jsonschema.Compiler
}

var loadContract = sync.OnceValues(func() (*contract, error) {
	raw, err := os.ReadFile(contractFile)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	components, _ := doc["components"].(map[string]any)
	for key, value := range components {
		if key != "schemas" {
			closeSchemas(value, false)
			continue
		}
		schemas, _ := value.(map[string]any)
		for _, schema := range schemas {
			closeSchemas(schema, true)
		}
	}
	closeSchemas(doc["paths"], false)
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	if err := compiler.AddResource("contract.json", doc); err != nil {
		return nil, err
	}
	return &contract{doc: doc, compiler: compiler}, nil
})

// closeSchemas forbids fields that the contract does not name, because such a
// field may be a leak. The parts of allOf stay open, because each knows only its
// own fields. Named schemas can be such parts, so they are closed where they are used.
func closeSchemas(node any, isPart bool) {
	switch node := node.(type) {
	case []any:
		for _, item := range node {
			closeSchemas(item, isPart)
		}
	case map[string]any:
		ref, _ := node["$ref"].(string)
		_, hasProperties := node["properties"].(map[string]any)
		_, hasParts := node["allOf"].([]any)
		_, isOpen := node["additionalProperties"]
		if !isPart && !isOpen && (strings.HasPrefix(ref, "#/components/schemas/") || hasProperties || hasParts) {
			node["unevaluatedProperties"] = false
		}
		for key, value := range node {
			closeSchemas(value, key == "allOf")
		}
	}
}

// at follows the keys and the references between them.
func (c *contract) at(path ...string) (map[string]any, string) {
	node, pointer := c.doc, "#"
	for i, key := range path {
		next, ok := node[key].(map[string]any)
		if !ok {
			return nil, ""
		}
		node = next
		pointer += "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
		if ref, ok := node["$ref"].(string); ok {
			return c.at(append(strings.Split(strings.TrimPrefix(ref, "#/"), "/"), path[i+1:]...)...)
		}
	}
	return node, pointer
}

// operation splits the pattern of a route into the path and the method of the
// contract. The health check is not a part of it.
func operation(pattern string) (path, method string, ok bool) {
	method, path, _ = strings.Cut(pattern, " ")
	path, ok = strings.CutPrefix(path, contractPrefix)
	return path, strings.ToLower(method), ok
}

func (c *contract) check(pattern string, status int, contentType string, body []byte) error {
	path, method, ok := operation(pattern)
	if !ok {
		return nil
	}
	answer := []string{"paths", path, method, "responses", strconv.Itoa(status)}
	if status == http.StatusInternalServerError { // possible everywhere, so it is not repeated in the contract
		answer = []string{"components", "responses", "BadRequest"}
	}
	if found, _ := c.at(answer...); found == nil {
		return errors.New("the contract has no such status")
	}
	content, _ := c.at(append(answer, "content")...)
	if content == nil {
		if len(body) > 0 {
			return errors.New("the contract has no body here")
		}
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return err
	}
	if content[mediaType] == nil {
		return errors.New("the contract has no type " + mediaType)
	}
	if mediaType != "application/json" {
		return nil
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return err
	}
	_, pointer := c.at(append(answer, "content", mediaType)...)
	c.mu.Lock()
	defer c.mu.Unlock()
	schema, err := c.compiler.Compile("contract.json" + pointer + "/schema")
	if err != nil {
		return err
	}
	return schema.Validate(value)
}

// answerRecorder keeps a copy of the answer.
type answerRecorder struct {
	statusRecorder
	body bytes.Buffer
}

func (r *answerRecorder) Write(p []byte) (int, error) {
	r.body.Write(p)
	return r.statusRecorder.Write(p)
}

// withContract fails the test when an answer does not follow the contract, so all
// tests of the API check the contract too.
func withContract(t *testing.T, next http.Handler) http.Handler {
	t.Helper()
	c, err := loadContract()
	if err != nil {
		t.Fatal(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &answerRecorder{statusRecorder: statusRecorder{ResponseWriter: w, status: http.StatusOK}}
		next.ServeHTTP(rec, r)
		// The router has written the pattern into the request. Without it the request
		// has not reached any route.
		if r.Pattern == "" {
			return
		}
		if err := c.check(r.Pattern, rec.status, w.Header().Get("Content-Type"), rec.body.Bytes()); err != nil {
			t.Errorf("%s: answer %d does not follow the contract: %v\n%s", r.Pattern, rec.status, err, rec.body.Bytes())
		}
	})
}

func TestContractHasEveryRoute(t *testing.T) {
	c, err := loadContract()
	if err != nil {
		t.Fatal(err)
	}
	var routes, documented []string
	for _, pattern := range routesFromCode(t) {
		if path, method, ok := operation(pattern); ok {
			routes = append(routes, method+" "+path)
		}
	}
	paths, _ := c.at("paths")
	for path := range paths {
		methods, _ := c.at("paths", path)
		for method := range methods {
			if slices.Contains([]string{"get", "post", "put", "patch", "delete"}, method) {
				documented = append(documented, method+" "+path)
			}
		}
	}
	slices.Sort(routes)
	slices.Sort(documented)
	if !slices.Equal(routes, documented) {
		t.Errorf("only in the code: %v\nonly in the contract: %v", without(routes, documented), without(documented, routes))
	}
}

// The contract must say who may call a route without a session, and that every
// session works both with a cookie and with a key.
func TestContractSecurity(t *testing.T) {
	c, err := loadContract()
	if err != nil {
		t.Fatal(err)
	}
	for _, pattern := range routesFromCode(t) {
		path, method, ok := operation(pattern)
		if !ok {
			continue
		}
		found, _ := c.at("paths", path, method)
		ways, own := found["security"].([]any)
		if !own {
			ways, _ = c.doc["security"].([]any)
		}
		names := []string{}
		for _, way := range ways {
			way, _ := way.(map[string]any)
			if len(way) == 0 {
				names = append(names, "guest")
			}
			for name := range way {
				names = append(names, name)
			}
		}
		if slices.Contains(names, "session") != slices.Contains(names, "token") {
			t.Errorf("%s: the ways to sign in are %v, want both session and token", pattern, names)
		}
		forGuests := len(names) == 0 || slices.Contains(names, "guest")
		if forGuests != slices.Contains(access[pattern], "guest") {
			t.Errorf("%s: the contract and the table of access disagree about guests", pattern)
		}
	}
}

// The check itself must not pass everything.
func TestContractCheckFindsMistakes(t *testing.T) {
	c, err := loadContract()
	if err != nil {
		t.Fatal(err)
	}
	const route = "GET /api/v1/categories"
	for name, tc := range map[string]struct {
		status      int
		contentType string
		body        string
		ok          bool
	}{
		"right":            {200, "application/json", `[{"id":1,"slug":"music","name":"Музика","nameEn":null}]`, true},
		"no field":         {200, "application/json", `[{"id":1,"slug":"music"}]`, false},
		"wrong type":       {200, "application/json", `[{"id":"1","slug":"music","name":"Музика","nameEn":null}]`, false},
		"undocumented":     {200, "application/json", `[{"id":1,"slug":"music","name":"Музика","nameEn":null,"owner":"a@example.com"}]`, false},
		"other type":       {200, "text/html", `[]`, false},
		"other status":     {418, "application/json", `{"error":"teapot"}`, false},
		"failure":          {500, "application/json", `{"error":"internal server error"}`, true},
		"failure with log": {500, "application/json", `{"error":"x","stack":"main.go:1"}`, false},
	} {
		if err := c.check(route, tc.status, tc.contentType, []byte(tc.body)); (err == nil) != tc.ok {
			t.Errorf("%s: error = %v, want success = %v", name, err, tc.ok)
		}
	}
}

func without(all, known []string) []string {
	rest := []string{}
	for _, item := range all {
		if !slices.Contains(known, item) {
			rest = append(rest, item)
		}
	}
	return rest
}
