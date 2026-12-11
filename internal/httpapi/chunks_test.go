package httpapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestReadUserChunks(t *testing.T) {
	reader := json.NewDecoder(strings.NewReader(
		"{\"index\":1,\"users\":[{\"email\":\"one-a\"}]}\n" +
			"{\"index\":0,\"users\":[{\"email\":\"zero\"}]}\n" +
			"{\"index\":1,\"users\":[{\"email\":\"one-b\"}]}\n" +
			"{\"index\":2,\"last\":true,\"users\":[{\"email\":\"two\"}]}\n"))
	got, err := readUserChunks(reader)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, user := range got {
		order = append(order, user.Email)
	}
	if want := []string{"zero", "one-a", "one-b", "two"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("got %v, want %v", order, want)
	}
}

func TestIncompleteUserChunks(t *testing.T) {
	for _, raw := range []string{
		`{"index":0,"users":[{"email":"partial"}]}`,
		`{"index":1,"last":true,"users":[{"email":"skip"}]}`,
		`{"index":0,"last":true,"users":[]}`,
		`{"index":18446744073709551615,"last":true,"users":[{"email":"overflow"}]}`,
		`{"index":0,"last":true,"users":[`,
	} {
		if users, err := readUserChunks(json.NewDecoder(strings.NewReader(raw))); err == nil || users != nil {
			t.Fatalf("accepted incomplete or invalid chunks: %q, %v", raw, err)
		}
	}
}
