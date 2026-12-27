package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

// TestBooking_TextIsNoChoice: the server refuses a text without a choice and answers with
// what matches; a choice survives a refusal of another field.
// Falsification: read the id alone in mountBooking, or drop Chosen from customerLookup.
func TestBooking_TextIsNoChoice(t *testing.T) {
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	cookie := loginCookie(t, h)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	_, token, _ := strings.Cut(do(http.MethodGet, bookingPath, "").Body.String(), `id="`+bookingID+`"`)
	_, token, _ = strings.Cut(token, `name="`+components.CSRFField+`" value="`)
	token, _, _ = strings.Cut(token, `"`)
	send := func(id, text, note string) *httptest.ResponseRecorder {
		return do(http.MethodPost, bookingSave, url.Values{components.CSRFField: {token}, bookingCustomer: {id}, components.LookupText(bookingCustomer): {text}, bookingFor: {note}}.Encode())
	}
	typed := send("c7", "harbour pottery", "Hall").Body.String()
	for _, want := range []string{"Choose the customer from the list.", `value="harbour pottery"`, `<input type="radio" name="customer" value="c81">`, "more, type further", `value="Hall"`} {
		if !strings.Contains(typed, want) {
			t.Errorf("a text without a choice: no %s", want)
		}
	}
	if kept := send("c2", "", "").Body.String(); !strings.Contains(kept, `value="c2" checked`) || !strings.Contains(kept, "Say what is booked.") {
		t.Error("the choice is lost with a refused form")
	}
	if forged := send("c9999", "", "Hall").Body.String(); !strings.Contains(forged, "Say who books.") {
		t.Error("an unknown id is taken")
	}
	if saved := send("c2", "", "Hall"); saved.Code != http.StatusSeeOther {
		t.Errorf("saved: %d", saved.Code)
	}
}
