package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

const listingTestToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef_0"
const listingTestTopic = "tm_" + listingTestToken
const listingTestEvent = "list:" + listingTestToken
const listingTestOwnerEvent = "list:1OwnerAddress:" + listingTestToken
const listingTestPrefix = "/api/1sat/events/" + listingTestTopic

func TestDeprecatedListingQueriesReturnEmptyBeforeNextHandler(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"token listings", http.MethodGet, listingTestPrefix + "/" + listingTestEvent + "/unspent", ""},
		{"paged token listings", http.MethodGet, listingTestPrefix + "/" + listingTestEvent + "/unspent?from=12&limit=1", ""},
		{"event array", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent)},
		{"listing and owner", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent, listingTestOwnerEvent)},
		{"owner and listing", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestOwnerEvent, listingTestEvent)},
		{"listing and nonlisting", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent, "id:"+listingTestToken)},
		{"repeated listing", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent, listingTestEvent)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := fiber.New()
			group := app.Group("/api/1sat")
			RegisterDeprecatedListingQueryRoutes(group, func(topic string) bool { return topic == listingTestTopic })
			forwarded := false
			// This handler represents the shared route's storage boundary.
			app.Use(func(c *fiber.Ctx) error {
				forwarded = true
				return c.SendStatus(http.StatusAccepted)
			})
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			response, err := app.Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if forwarded {
				t.Fatal("token-wide listing query reached the next handler")
			}
			if response.StatusCode != http.StatusOK || string(body) != "[]" {
				t.Fatalf("got status %d, body %q; want 200, []", response.StatusCode, body)
			}
			if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
				t.Fatalf("got content type %q; want JSON", contentType)
			}
		})
	}
}

func TestOtherListingRequestsReachNextHandlerUnchanged(t *testing.T) {
	tooMany := make([]string, 101)
	for i := range tooMany {
		tooMany[i] = listingTestOwnerEvent
	}
	tooMany[100] = listingTestEvent
	tests := []struct {
		name        string
		method      string
		path        string
		body        string
		contentType string
	}{
		{"owner event", http.MethodGet, listingTestPrefix + "/" + listingTestOwnerEvent + "/unspent", "", ""},
		{"nonlisting event", http.MethodGet, listingTestPrefix + "/id:" + listingTestToken + "/unspent", "", ""},
		{"listing history", http.MethodGet, listingTestPrefix + "/" + listingTestEvent + "/history", "", ""},
		{"listing history array", http.MethodPost, listingTestPrefix + "/history", listingEventsJSON(listingTestEvent), "application/json"},
		{"owner event array", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestOwnerEvent), "application/json"},
		{"owner and nonlisting array", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestOwnerEvent, "id:"+listingTestToken), "application/json"},
		{"owner unspent route", http.MethodGet, "/api/1sat/bsv21/" + listingTestToken + "/list/1OwnerAddress/unspent", "", ""},
		{"owner balance route", http.MethodGet, "/api/1sat/bsv21/" + listingTestToken + "/list/1OwnerAddress/balance", "", ""},
		{"owners unspent route", http.MethodPost, "/api/1sat/bsv21/" + listingTestToken + "/list/unspent", `["1OwnerAddress"]`, "application/json"},
		{"unknown topic GET", http.MethodGet, "/api/1sat/events/tm_unknown/" + listingTestEvent + "/unspent", "", ""},
		{"unknown topic POST", http.MethodPost, "/api/1sat/events/tm_unknown/unspent", listingEventsJSON(listingTestEvent), "application/json"},
		{"empty event", http.MethodGet, listingTestPrefix + "/list:/unspent", "", ""},
		{"different namespace", http.MethodGet, listingTestPrefix + "/listings:" + listingTestToken + "/unspent", "", ""},
		{"empty array", http.MethodPost, listingTestPrefix + "/unspent", `[]`, "application/json"},
		{"null body", http.MethodPost, listingTestPrefix + "/unspent", `null`, "application/json"},
		{"malformed JSON", http.MethodPost, listingTestPrefix + "/unspent", `["list:`, "application/json"},
		{"object body", http.MethodPost, listingTestPrefix + "/unspent", `{"events":["` + listingTestEvent + `"]}`, "application/json"},
		{"invalid array element", http.MethodPost, listingTestPrefix + "/unspent", `["` + listingTestEvent + `",42]`, "application/json"},
		{"too many events", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(tooMany...), "application/json"},
		{"unsupported content type", http.MethodPost, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent), "text/plain"},
		{"other method", http.MethodPut, listingTestPrefix + "/unspent", listingEventsJSON(listingTestEvent), "application/json"},
		{"outpoint route", http.MethodGet, "/api/1sat/beef/" + listingTestTopic + "/transaction", "", ""},
		{"submit route", http.MethodPost, "/submit", "transaction", "application/octet-stream"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := fiber.New()
			group := app.Group("/api/1sat")
			RegisterDeprecatedListingQueryRoutes(group, func(topic string) bool { return topic == listingTestTopic })
			forwarded := false
			var forwardedBody string
			app.Use(func(c *fiber.Ctx) error {
				forwarded = true
				forwardedBody = string(c.Body())
				return c.SendStatus(http.StatusAccepted)
			})
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			response, err := app.Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if !forwarded || response.StatusCode != http.StatusAccepted {
				t.Fatalf("forwarded %v, status %d; want next handler's 202", forwarded, response.StatusCode)
			}
			if forwardedBody != test.body {
				t.Fatalf("body changed: got %q, want %q", forwardedBody, test.body)
			}
		})
	}
}

func listingEventsJSON(events ...string) string {
	encoded, err := json.Marshal(events)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}
