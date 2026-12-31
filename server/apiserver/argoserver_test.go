package apiserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/utilities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newFormPost(path, override string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("a=b"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if override != "" {
		r.Header.Set("X-HTTP-Method-Override", override)
	}
	return r
}

func TestStripMethodOverride(t *testing.T) {
	for _, override := range []string{http.MethodDelete, http.MethodGet} {
		t.Run(override, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Empty(t, r.Header.Values("X-HTTP-Method-Override"))
				assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))
			})

			stripMethodOverride(next).ServeHTTP(httptest.NewRecorder(), newFormPost("/api/v1/foo", override))

			assert.True(t, called)
		})
	}
}

func TestGatewayIgnoresMethodOverride(t *testing.T) {
	pattern, err := runtime.NewPattern(1, []int{int(utilities.OpLitPush), 0}, []string{"foo"}, "")
	require.NoError(t, err)

	newMux := func(mux *runtime.ServeMux) (*runtime.ServeMux, map[string]int) {
		calls := map[string]int{}
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			mux.Handle(method, pattern, func(w http.ResponseWriter, r *http.Request, _ map[string]string) {
				calls[method]++
			})
		}
		return mux, calls
	}

	t.Run("UnprotectedMuxIsRerouted", func(t *testing.T) {
		mux, calls := newMux(runtime.NewServeMux())
		mux.ServeHTTP(httptest.NewRecorder(), newFormPost("/foo", http.MethodDelete))
		assert.Equal(t, 1, calls[http.MethodDelete])
	})

	for _, override := range []string{"", http.MethodDelete, http.MethodGet} {
		t.Run("Override="+override, func(t *testing.T) {
			mux, calls := newMux(newGatewayServeMux())
			w := httptest.NewRecorder()

			stripMethodOverride(mux).ServeHTTP(w, newFormPost("/foo", override))

			assert.Empty(t, calls)
			assert.NotEqual(t, http.StatusOK, w.Code)
		})
	}

	t.Run("RegisteredMethodStillServed", func(t *testing.T) {
		mux, calls := newMux(newGatewayServeMux())
		w := httptest.NewRecorder()

		stripMethodOverride(mux).ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/foo", nil))

		assert.Equal(t, map[string]int{http.MethodDelete: 1}, calls)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
