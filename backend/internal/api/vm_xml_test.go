package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/audit"
	"webkvm/internal/compute"
)

const inactiveDomainXML = `<domain type='kvm'><name>web</name><uuid>u1</uuid></domain>`

type xmlBackend struct {
	compute.Backend
	defineErr   error
	lastDefine  string
	defineCalls int
}

func (b *xmlBackend) GetDomainXMLInactive(string) (string, error) {
	if b.defineErr != nil && b.defineErr == compute.ErrNotFound {
		return "", compute.ErrNotFound
	}
	return inactiveDomainXML, nil
}

func (b *xmlBackend) SetDomainXML(_ string, xml string) error {
	b.defineCalls++
	b.lastDefine = xml
	return b.defineErr
}

func newXMLHandler(t *testing.T, b compute.Backend) (*Handler, *chi.Mux, *audit.Logger) {
	t.Helper()
	logger, err := audit.New(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logger.Close() })
	h := &Handler{compute: b, audit: logger}
	r := chi.NewRouter()
	r.Get("/vms/{id}/xml", h.GetVMXML)
	r.Put("/vms/{id}/xml", h.PutVMXML)
	return h, r, logger
}

// TestGetVMXMLReturnsInactiveXML: GET streams the persistent definition.
func TestGetVMXMLReturnsInactiveXML(t *testing.T) {
	_, r, _ := newXMLHandler(t, &xmlBackend{})
	req := httptest.NewRequest(http.MethodGet, "/vms/web/xml", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		XML string `json:"xml"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.XML != inactiveDomainXML {
		t.Fatalf("xml = %s, want the inactive domain XML", body.XML)
	}
}

// TestPutVMXMLNotWellFormedRejected: broken XML is a 400 naming the line,
// and libvirt is never called.
func TestPutVMXMLNotWellFormedRejected(t *testing.T) {
	b := &xmlBackend{}
	_, r, _ := newXMLHandler(t, b)
	body := "<domain>\n  <name>web</name>\n</broken>"
	req := httptest.NewRequest(http.MethodPut, "/vms/web/xml", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not well-formed") {
		t.Fatalf("body = %s, want a not-well-formed message", rec.Body.String())
	}
	if b.defineCalls != 0 {
		t.Fatal("define must not be reached with malformed XML")
	}
}

// TestPutVMXMLDefineErrorPassedThrough: a libvirt define error is returned as
// a 400 carrying the hypervisor's own text — the "told immediately what is
// wrong" contract of the editor.
func TestPutVMXMLDefineErrorPassedThrough(t *testing.T) {
	b := &xmlBackend{defineErr: errors.New("INTERNAL_ERROR: unsupported configuration for machine type")}
	_, r, _ := newXMLHandler(t, b)
	req := httptest.NewRequest(http.MethodPut, "/vms/web/xml", strings.NewReader(inactiveDomainXML))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "unsupported configuration") {
		t.Fatalf("body = %s, want the libvirt error text", rec.Body.String())
	}
}

// TestPutVMXMLAuditRecordsActionAndSize: a successful define is audited as
// vm.xml_define with the byte size, never the XML content.
func TestPutVMXMLAuditRecordsActionAndSize(t *testing.T) {
	b := &xmlBackend{}
	_, r, logger := newXMLHandler(t, b)
	req := httptest.NewRequest(http.MethodPut, "/vms/web/xml", strings.NewReader(inactiveDomainXML))
	req.Header.Set("X-User", "admin")
	req.Header.Set("X-Role", "admin")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if b.lastDefine != inactiveDomainXML {
		t.Fatal("define received different XML than submitted")
	}
	rows, _, err := logger.List(audit.ListOptions{}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Action != "vm.xml_define" {
		t.Fatalf("audit rows = %+v err = %v", rows, err)
	}
	if len(rows[0].Detail) == 0 || strings.Contains(rows[0].Resource, "<domain") {
		t.Fatalf("audit must carry size detail, got %+v", rows[0].Detail)
	}
}

// TestPutVMXMLNotFound: an unknown domain maps to 404 (seam returns
// compute.ErrNotFound), not 500.
func TestPutVMXMLNotFound(t *testing.T) {
	b := &xmlBackend{defineErr: compute.ErrNotFound}
	_, r, _ := newXMLHandler(t, b)
	req := httptest.NewRequest(http.MethodPut, "/vms/ghost/xml", strings.NewReader(inactiveDomainXML))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

// TestHumanizeStartErrorPatterns: the new actionable patterns turn raw
// libvirt blobs into advice, including a pointer at the XML tab.
func TestHumanizeStartErrorPatterns(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"libvirt error: XML document is not well-formed: line 42", "not well-formed"},
		{"unsupported configuration: cpu mode 'host-passthrough' is not supported", "unsupported configuration"},
		{"internal error: process exited: Permission denied on /var/lib/nvram/x.fd", "Permission denied"},
		{"Cannot read /volumes/ghost.qcow2: No such file or directory", "missing or unreadable"},
		{"failed to find socket for emulator /usr/bin/qemu-system-x86_64-v9", "emulator"},
		{"PCI device 0000:03:00.0 does not exist: iommu not enabled", "IOMMU"},
		{"usb device could not be found: 1234:5678", "USB device"},
		{"duplicate MAC address 52:54:00:aa:bb:cc is in use by domain other", "MAC address"},
	}
	for _, tc := range cases {
		out := humanizeStartError(errors.New(tc.in))
		if !strings.Contains(out, tc.want) {
			t.Errorf("humanizeStartError(%q) = %q, want it to contain %q", tc.in, out, tc.want)
		}
	}
}
