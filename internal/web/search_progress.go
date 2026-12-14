package web

import (
	"context"
	"encoding/json"
	"net/http"

	"zzz_helper/internal/lab"
)

const searchStreamType = "application/x-ndjson"

type searchProgressKey struct{}

// The browser's POST owns both the search and its progress stream. Closing it
// cancels the existing request context, including the solver and report write.
func streamSearch[O any](w http.ResponseWriter, r *http.Request, run func(context.Context) (O, error)) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	w.Header().Set("Content-Type", searchStreamType+"; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	encoder := json.NewEncoder(w)
	writer := http.NewResponseController(w)
	type event struct {
		Progress *lab.SearchProgress `json:"progress,omitempty"`
		Result   *O                  `json:"result,omitempty"`
		Error    string              `json:"error,omitempty"`
	}
	send := func(e event) {
		if ctx.Err() == nil {
			if err := encoder.Encode(e); err != nil || writer.Flush() != nil {
				cancel()
			}
		}
	}
	notify := func(p lab.SearchProgress) { send(event{Progress: &p}) }
	out, err := run(context.WithValue(ctx, searchProgressKey{}, notify))
	if err != nil {
		send(event{Error: err.Error()})
		return
	}
	send(event{Result: &out})
}
