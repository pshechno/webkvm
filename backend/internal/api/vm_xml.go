package api

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/compute"
)

// maxDomainXMLBytes caps the raw XML the admin editor may submit. A
// libvirt domain descriptor is typically well under 100 KB; 4 MiB leaves
// generous headroom without allowing unbounded bodies.
const maxDomainXMLBytes int64 = 4 << 20

// GetVMXML returns the persistent (inactive) domain XML of a VM. Admin
// only: the XML contains the full hardware definition, disk paths
// included, and the PUT twin redefines the domain from arbitrary XML.
func (h *Handler) GetVMXML(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	xmlStr, err := h.compute.GetDomainXMLInactive(id)
	if err != nil {
		if errors.Is(err, compute.ErrNotImplemented) {
			jsonErr(w, http.StatusNotImplemented, "raw XML editing is not available for this instance type")
			return
		}
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResp(w, http.StatusOK, map[string]string{"xml": xmlStr})
}

// PutVMXML redefines an EXISTING domain from raw XML. Deliberate design:
//   - admin-only (mounted under RequireRole admin in mountVMRoutes);
//   - TrustedDomain policy in the libvirt layer — no SanitizeDomainXML,
//     which would strip legitimate admin options;
//   - it is a redefine of the same domain (same name/UUID): libvirt
//     matches on the identifier, no disks are created, volumes.json /
//     ownership / pool metadata are untouched;
//   - libvirt's own error text is passed through on failure so the
//     operator sees exactly what the hypervisor rejected.
func (h *Handler) PutVMXML(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	r.Body = http.MaxBytesReader(w, r.Body, maxDomainXMLBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			jsonErr(w, http.StatusBadRequest, "XML too large (limit 4 MiB)")
			return
		}
		jsonErr(w, http.StatusBadRequest, "unable to read request body: "+err.Error())
		return
	}
	if len(bytes.TrimSpace(body)) == 0 {
		jsonErr(w, http.StatusBadRequest, "request body must be the domain XML")
		return
	}
	if line, msg, bad := firstXMLSyntaxError(body); bad {
		jsonErr(w, http.StatusBadRequest, "XML is not well-formed (line "+strconv.Itoa(line)+"): "+msg)
		return
	}
	if err := h.compute.SetDomainXML(id, string(body)); err != nil {
		if errors.Is(err, compute.ErrNotImplemented) {
			jsonErr(w, http.StatusNotImplemented, "raw XML editing is not available for this instance type")
			return
		}
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		// A libvirt define error is exactly the "told immediately what is
		// wrong" feedback this editor exists for: return it as 400 text.
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	h.audit.Log(auditFor(r, "vm.xml_define", id, map[string]interface{}{"bytes": len(body)}))
	jsonResp(w, http.StatusOK, map[string]string{"status": "domain redefined"})
}

// firstXMLSyntaxError checks the body is well-formed XML by decoding every
// token up to EOF. Returns (line, message, true) when a syntax error was
// found; (0, "", false) when the document parsed cleanly.
func firstXMLSyntaxError(body []byte) (int, string, bool) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return 0, "", false
		}
		if err != nil {
			var se *xml.SyntaxError
			if errors.As(err, &se) {
				return se.Line, se.Error(), true
			}
			return 0, err.Error(), true
		}
	}
}

