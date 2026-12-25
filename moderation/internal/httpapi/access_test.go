package httpapi

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
)

// routesFromCode reads the patterns from the source of the router, so a new route
// cannot be forgotten in the table below.
func routesFromCode(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "router.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	routes := []string{}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if f, ok := call.Fun.(*ast.SelectorExpr); !ok || (f.Sel.Name != "HandleFunc" && f.Sel.Name != "Handle") {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok {
			t.Fatal("the pattern of a route must be a string literal, otherwise the tests of access do not see it")
		}
		pattern, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}
		routes = append(routes, pattern)
		return true
	})
	if len(routes) == 0 {
		t.Fatal("no routes in router.go")
	}
	return routes
}

// wantRows compares the rows of a table with the routes.
func wantRows[T any](t *testing.T, table map[string]T, routes []string) {
	t.Helper()
	rows := slices.Collect(maps.Keys(table))
	for _, route := range without(routes, rows) {
		t.Errorf("%s has no row in the table", route)
	}
	for _, route := range without(rows, routes) {
		t.Errorf("%s is in the table, but not in the router", route)
	}
}

// The scope that every route needs. An empty one means that no key is needed.
var access = map[string]client.Scope{
	"GET /healthz": "",

	"POST /v1/checks":                   client.ScopeCheck,
	"GET /v1/checks":                    client.ScopeReview,
	"GET /v1/checks/{checkId}":          client.ScopeCheck,
	"PUT /v1/checks/{checkId}/decision": client.ScopeReview,

	"GET /v1/thresholds":        client.ScopeConfigure,
	"PUT /v1/thresholds":        client.ScopeConfigure,
	"GET /v1/rules":             client.ScopeConfigure,
	"POST /v1/rules":            client.ScopeConfigure,
	"PUT /v1/rules/{ruleId}":    client.ScopeConfigure,
	"DELETE /v1/rules/{ruleId}": client.ScopeConfigure,

	"GET /v1/clients":                            client.ScopeAdmin,
	"POST /v1/clients":                           client.ScopeAdmin,
	"PUT /v1/clients/{clientId}":                 client.ScopeAdmin,
	"GET /v1/clients/{clientId}/keys":            client.ScopeAdmin,
	"POST /v1/clients/{clientId}/keys":           client.ScopeAdmin,
	"DELETE /v1/clients/{clientId}/keys/{keyId}": client.ScopeAdmin,
}

var pathParam = regexp.MustCompile(`\{(\w+)\}`)

// fill splits the pattern. Every parameter gets an unknown identifier.
func fill(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = pathParam.ReplaceAllStringFunc(path, func(string) string {
		return uuid.NewString()
	})
	return method, path
}

func TestAccessOfEveryRoute(t *testing.T) {
	routes := routesFromCode(t)
	wantRows(t, access, routes)

	app := newTestApp(t)
	nobody := &caller{t: t, url: app.url}
	scopes := []client.Scope{client.ScopeCheck, client.ScopeReview, client.ScopeConfigure, client.ScopeAdmin}
	callers := map[client.Scope]*caller{}
	for _, scope := range scopes {
		callers[scope] = app.caller(t, 1000, scope)
	}
	for _, route := range routes {
		method, path := fill(route)
		if access[route] == "" {
			nobody.want(http.StatusOK, method, path, nil, nil)
			continue
		}
		nobody.want(http.StatusUnauthorized, method, path, nil, nil)
		for _, scope := range scopes {
			if scope != access[route] {
				callers[scope].want(http.StatusForbidden, method, path, nil, nil)
				continue
			}
			// The empty body and the unknown identifiers stop the request after the check of the scope.
			if got := callers[scope].status(method, path); got == http.StatusUnauthorized || got == http.StatusForbidden {
				t.Errorf("%s: a key with the scope %s gets %d", route, scope, got)
			}
		}
	}
}

// status sends a request without a body.
func (c *caller) status(method, path string) int {
	c.t.Helper()
	req, err := http.NewRequest(method, c.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}
