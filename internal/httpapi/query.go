package httpapi

import (
	"errors"
	"net/http"
	"net/url"
)

var errInvalidQuery = errors.New("invalid request query")

func singleQuery(r *http.Request, allowed ...string) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, errInvalidQuery
	}
	for name, values := range q {
		if len(values) != 1 {
			return nil, errInvalidQuery
		}
		known := false
		for _, field := range allowed {
			if name == field {
				known = true
				break
			}
		}
		if !known {
			return nil, errInvalidQuery
		}
	}
	return q, nil
}
