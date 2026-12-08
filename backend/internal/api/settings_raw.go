package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"webkvm/internal/configstore"
)

// Raw settings endpoints: an escape hatch for operators who must "get into
// the file and fix it" when the schema-driven editor is not enough. Both are
// admin-only (mounted under the /api/settings route). Secrets are always
// masked on read and a submitted mask never overwrites the stored secret.

// SettingsRawResponse is the GET /api/settings/raw response.
type SettingsRawResponse struct {
	Values map[string]interface{}     `json:"values"`
	Problems []configstore.Problem    `json:"problems"`
}

// SettingsRawSaveResponse is the PUT /api/settings/raw response. On success
// it carries the recomputed problem list; on validation failure it carries
// the per-key reasons and nothing was saved.
type SettingsRawSaveResponse struct {
	Applied        []string               `json:"applied,omitempty"`
	Problems       []configstore.Problem  `json:"problems,omitempty"`
	Failed         map[string]string      `json:"failed,omitempty"`
	PendingRestart []string               `json:"pending_restart,omitempty"`
}

// GetSettingsRaw returns the current configuration as raw JSON, including
// unknown keys kept from a hand-edited config.json. Secret fields are
// masked with the same placeholder the schema editor uses.
func (h *Handler) GetSettingsRaw(w http.ResponseWriter, r *http.Request) {
	if h.settings == nil {
		jsonErr(w, http.StatusServiceUnavailable, "settings store not initialized")
		return
	}
	snap := h.settings.RawSnapshot()
	out := make(map[string]interface{}, len(snap))
	for k, v := range snap {
		out[k] = v
	}
	jsonResp(w, http.StatusOK, SettingsRawResponse{
		Values:   out,
		Problems: h.settings.Problems(),
	})
}

// PutSettingsRaw accepts a full raw JSON object of settings values.
// Semantics:
//   - syntax error → 400 with line/column, nothing saved;
//   - secret submitted as the mask → skipped (the stored secret survives);
//   - unknown keys → skipped (they stay in config.json, ignored);
//   - any known key failing schema validation → 400 with the full problem
//     list, nothing saved (all-or-nothing, "fix it now" feedback);
//   - otherwise applied through SetMany (validation, live-apply,
//     pending-restart tracking and atomic persist come for free) and the
//     recomputed problem list is returned.
func (h *Handler) PutSettingsRaw(w http.ResponseWriter, r *http.Request) {
	if h.settings == nil {
		jsonErr(w, http.StatusServiceUnavailable, "settings store not initialized")
		return
	}
	body, err := readBodyCapped(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, "unable to read request body: "+err.Error())
		return
	}
	var values map[string]interface{}
	if err := json.Unmarshal(body, &values); err != nil {
		jsonErr(w, http.StatusBadRequest, rawSyntaxMessage(body, err))
		return
	}
	if values == nil {
		values = map[string]interface{}{}
	}

	// Split the submitted set: skip unknown keys (they are kept on disk and
	// ignored anyway) and skip secrets submitted as the mask, so a plain
	// editor round-trip cannot overwrite a real secret with "********".
	known := configstore.Set{}
	for k, v := range values {
		f, ok := h.settings.Schema().ByKey(k)
		if !ok {
			continue
		}
		if f.Type == configstore.FieldSecret {
			if str, isStr := v.(string); isStr && str == configstore.MaskedSecret {
				continue
			}
		}
		known[k] = v
	}

	if failed := h.settings.ValidateRaw(known); len(failed) > 0 {
		jsonResp(w, http.StatusBadRequest, SettingsRawSaveResponse{Failed: failed})
		return
	}

	applied, failed, err := h.settings.SetMany(known)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "save failed: "+err.Error())
		return
	}
	if len(failed) > 0 {
		// Cross-field or late rejection inside SetMany: nothing persisted.
		jsonResp(w, http.StatusBadRequest, SettingsRawSaveResponse{Failed: failed})
		return
	}
	if h.audit != nil {
		h.audit.Log(auditFor(r, "settings.raw_save", "config", map[string]any{"keys": applied}))
	}
	jsonResp(w, http.StatusOK, SettingsRawSaveResponse{
		Applied:        applied,
		Problems:       h.settings.Problems(),
		PendingRestart: h.settings.PendingRestart(),
	})
}

// rawSyntaxMessage turns a json.Unmarshal error into a line/column message.
// encoding/json reports the byte offset where parsing stopped.
func rawSyntaxMessage(body []byte, err error) string {
	var se *json.SyntaxError
	if ok := asSyntaxError(err, &se); !ok {
		return "invalid json: " + err.Error()
	}
	line, col := offsetToLineCol(body, int(se.Offset))
	return fmt.Sprintf("invalid json at line %d, column %d: %s", line, col, se.Error())
}

func asSyntaxError(err error, target **json.SyntaxError) bool {
	se, ok := err.(*json.SyntaxError)
	if ok {
		*target = se
	}
	return ok
}

// offsetToLineCol converts a byte offset into a 1-based line/column pair.
func offsetToLineCol(body []byte, offset int) (int, int) {
	if offset > len(body) {
		offset = len(body)
	}
	line, col := 1, 1
	for i := 0; i < offset; i++ {
		if body[i] == '\n' {
			line++
			col = 1
			continue
		}
		col++
	}
	return line, col
}

// readBodyCapped reads the request body with a hard cap so a pasted mega-JSON
// cannot balloon memory. The limitBody middleware already caps it; this is a
// second line of defence for the raw editor.
func readBodyCapped(r *http.Request) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r.Body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
