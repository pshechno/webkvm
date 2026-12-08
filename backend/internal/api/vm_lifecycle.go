package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/compute"
	"webkvm/internal/models"
	"webkvm/internal/safego"
)

const shutdownConfirmTimeout = 30 * time.Second

// humanizeStartError takes the raw libvirt error returned by
// StartDomain and turns it into something an operator can act on.
// The default virError(Code=..., Domain=..., Message=...) blob is
// technically complete but hostile to read, especially the "Cannot
// access storage file" case which is the most common failure mode
// after a fresh import (a CDROM ISO is missing on the destination).
func humanizeStartError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "Cannot access storage file"):
		// Pull the path out of the libvirt error blob so we can
		// show a clean "ISO is missing" / "disk is missing" hint.
		if i := strings.Index(msg, "'/"); i >= 0 {
			if j := strings.Index(msg[i+1:], "'"); j >= 0 {
				path := msg[i+1 : i+1+j]
				_, statErr := os.Stat(path)
				if os.IsNotExist(statErr) {
					return fmt.Sprintf("Cannot start VM: storage file does not exist on this host: %s. Upload the ISO via the Storage page and attach it, or remove the disk/CDROM device from the VM configuration.", path)
				}
				return fmt.Sprintf("Cannot start VM: storage file is not readable: %s. Check file permissions and that the libvirt process can access it.", path)
			}
		}
		return "Cannot start VM: one of the configured storage files is missing or unreadable. Check the VM's disk and CDROM configuration."
	case strings.Contains(msg, "machine type"):
		return fmt.Sprintf("Cannot start VM: %s. The destination hypervisor does not support the machine type in the VM definition. Re-import the VM from a host with a compatible qemu version.", msg)
	case strings.Contains(msg, "Cannot find 'efi' firmware"):
		return "Cannot start VM: OVMF/EFI firmware is not installed on this host. Install the ovmf package (e.g. apt install ovmf) and try again."

	// --- Actionable patterns for the XML editor era (2026-12) ----------
	//
	// Everything below keeps the existing style: one-line diagnosis plus
	// a concrete next step. Patterns are matched case-insensitively
	// against the raw libvirt error blob; the more specific cases come
	// first. The XML tab is the escape hatch when the structured editor
	// cannot express the fix.
	case strings.Contains(strings.ToLower(msg), "not well-formed") || strings.Contains(strings.ToLower(msg), "invalid xml"):
		return "Cannot start VM: the domain definition contains invalid XML. Open the XML tab in the VM detail page (or DATA_DIR-side virsh dumpxml), fix the reported line and re-define: " + msg
	case strings.Contains(strings.ToLower(msg), "unsupported configuration"):
		return fmt.Sprintf("Cannot start VM: the hypervisor rejected the configuration. Common causes: a device or machine feature this qemu build does not support, or an option only valid for another domain type. Review the last change (or the XML tab) and remove the unsupported part. Detail: %s", msg)
	case strings.Contains(strings.ToLower(msg), "permission denied"):
		return fmt.Sprintf("Cannot start VM: access to a file or device was denied. Check ownership/permissions of the disk/ISO paths (libvirt runs qemu as its own user) and, if AppArmor is active, whether the profile allows the path. Detail: %s", msg)
	case strings.Contains(strings.ToLower(msg), "could not read") || strings.Contains(strings.ToLower(msg), "no such file or directory"):
		return fmt.Sprintf("Cannot start VM: a file referenced by the VM definition is missing or unreadable. Check that the disk/ISO path exists on this host, or edit the VM (or the XML tab) to point at a valid file. Detail: %s", msg)
	case strings.Contains(strings.ToLower(msg), "failed to find socket") || strings.Contains(strings.ToLower(msg), "emulator"):
		return fmt.Sprintf("Cannot start VM: the emulator referenced by the VM definition is not usable on this host. Install the matching qemu-system package or switch the VM to an emulator this host provides (hardware settings, or the XML tab). Detail: %s", msg)
	case strings.Contains(strings.ToLower(msg), "iommu") || strings.Contains(strings.ToLower(msg), "does not exist") && strings.Contains(strings.ToLower(msg), "pci"):
		return "Cannot start VM: a PCI host device is not available for passthrough on this host. Verify IOMMU is enabled in the kernel command line (intel_iommu=on / amd_iommu=on) and that the device still exists and is not bound to another driver."
	case strings.Contains(strings.ToLower(msg), "usb device could not be found") || (strings.Contains(strings.ToLower(msg), "usb") && strings.Contains(strings.ToLower(msg), "does not exist")):
		return "Cannot start VM: a USB device attached to the VM is not connected to the host. Replug the device or remove it from the VM's USB devices."
	case strings.Contains(strings.ToLower(msg), "duplicate mac") || strings.Contains(strings.ToLower(msg), "mac address") && strings.Contains(strings.ToLower(msg), "in use"):
		return "Cannot start VM: the network interface uses a MAC address already in use by another domain. Change the MAC in the VM's network settings (or the XML tab)."
	case strings.Contains(strings.ToLower(msg), "already exists") && (strings.Contains(strings.ToLower(msg), "domain") || strings.Contains(strings.ToLower(msg), "uuid")):
		return "Cannot start VM: the definition conflicts with another domain carrying the same name or UUID. This usually means a clone/import used a non-unique UUID; change it in the XML tab or re-create the conflicting VM."
	case strings.Contains(strings.ToLower(msg), "unable to find any master var store") || strings.Contains(strings.ToLower(msg), "nvram"):
		return "Cannot start VM: the UEFI NVRAM template for this firmware is missing. Install/complete the ovmf package or switch the VM firmware to BIOS (hardware settings, or the XML tab)."
	}
	return msg
}

// vmActionErr writes the right HTTP status for an instance operation:
// compute.ErrNotImplemented → 501 (the hypervisor backend does not
// support this operation, e.g. an LXD container before Fase 2), anything
// else → 500. Keeps containers from surfacing confusing internal errors.
// isNotFoundError recognizes a missing instance/pool/volume across the
// libvirt, Incus and filesystem layers.
func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, compute.ErrNotFound) || errors.Is(err, compute.ErrDeviceNotFound) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, needle := range []string{
		"domain not found", "no domain with matching", "instance not found",
		"storage pool not found", "no storage pool with matching",
		"volume not found", "no storage volume with matching",
		"no such file or directory",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func (h *Handler) vmActionErr(w http.ResponseWriter, err error, humanize func(error) string) {
	if errors.Is(err, compute.ErrNotImplemented) {
		jsonErr(w, http.StatusNotImplemented, err.Error())
		return
	}
	if isNotFoundError(err) {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	// State conflicts (start while running, force-off while stopped,
	// resume while not paused, ...) are a 409, not a 500.
	if errors.Is(err, compute.ErrDomainNotRunning) ||
		errors.Is(err, compute.ErrDomainNotPaused) ||
		errors.Is(err, compute.ErrDomainAlreadyPaused) ||
		errors.Is(err, compute.ErrDomainAlreadyRunning) {
		jsonErr(w, http.StatusConflict, err.Error())
		return
	}
	if humanize != nil {
		jsonErr(w, http.StatusInternalServerError, humanize(err))
		return
	}
	jsonErr(w, http.StatusInternalServerError, err.Error())
}

func (h *Handler) StartVM(w http.ResponseWriter, r *http.Request) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	node := r.URL.Query().Get("node")
	op, release, err := h.operatorFor(node)
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	if isLocalNode(node) {
		if err := h.checkStartQuota(id); err != nil {
			jsonErr(w, http.StatusConflict, err.Error())
			return
		}
	}
	if err := op.StartDomain(id); err != nil {
		h.vmActionErr(w, err, humanizeStartError)
		return
	}
	// Re-apply the firewall so port forwards for this VM take effect
	// once it boots and grabs its IP. Local only (a remote node owns its
	// own firewall). Best-effort: a failure here is logged, never fatal.
	if isLocalNode(node) && h.fwMgr != nil {
		if _, ferr := h.fwMgr.Apply(); ferr != nil {
			h.logError("firewall_reapply_after_start_failed", ferr, id)
		}
	}
	h.audit.Log(auditFor(r, "vm.start", id, nil))
	jsonResp(w, http.StatusOK, map[string]string{"status": "started"})
}

func (h *Handler) ShutdownVM(w http.ResponseWriter, r *http.Request) {
	h.shutdownVM(w, r, shutdownConfirmTimeout)
}

func (h *Handler) shutdownVM(w http.ResponseWriter, r *http.Request, timeout time.Duration) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	op, release, err := h.operatorFor(r.URL.Query().Get("node"))
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	if err := op.ShutdownDomain(id); err != nil {
		h.vmActionErr(w, err, nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	confirmed := h.pollShutdown(ctx, op, id, release)
	release = nil
	select {
	case stopped := <-confirmed:
		if stopped && ctx.Err() == nil {
			// Eject installer media / clear install mode (fork).
			h.ejectISOsAfterShutdown(id)
			h.audit.Log(auditFor(r, "vm.shutdown", id, nil))
			jsonResp(w, http.StatusOK, map[string]string{"status": "shutdown"})
			return
		}
	case <-ctx.Done():
	}
	h.audit.Log(auditFor(r, "vm.shutdown", id, map[string]any{"confirmed": false}))
	jsonResp(w, http.StatusAccepted, map[string]any{"status": "shutdown_requested", "confirmed": false})
}

func (h *Handler) pollShutdown(ctx context.Context, op domainOperator, id string, release func()) <-chan bool {
	confirmed := make(chan bool, 1)
	// GetDomain cannot take a context. Keep the operator alive until any
	// in-flight read returns, even if the request has already stopped waiting.
	go func() {
		defer safego.Recover("vm_shutdown_confirmation")
		defer close(confirmed)
		defer release()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for ctx.Err() == nil {
			vm, err := op.GetDomain(id)
			if err != nil {
				h.logError("vm_shutdown_state_read_failed", err, id)
				return
			}
			if vm.State == models.VMStateShutoff {
				confirmed <- true
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return confirmed
}

func (h *Handler) ForceOffVM(w http.ResponseWriter, r *http.Request) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	op, release, err := h.operatorFor(r.URL.Query().Get("node"))
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	if err := op.ForceOffDomain(id); err != nil {
		if errors.Is(err, compute.ErrDomainNotRunning) {
			h.audit.Log(auditFor(r, "vm.forceoff", id, map[string]interface{}{"note": "already stopped"}))
			jsonResp(w, http.StatusOK, map[string]string{"status": "force off"})
			return
		}
		h.vmActionErr(w, err, nil)
		return
	}
	// Eject installer media / clear install mode (fork).
	h.ejectISOsAfterShutdown(id)
	h.audit.Log(auditFor(r, "vm.forceoff", id, nil))
	jsonResp(w, http.StatusOK, map[string]string{"status": "force off"})
}

func (h *Handler) RebootVM(w http.ResponseWriter, r *http.Request) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	node := r.URL.Query().Get("node")
	op, release, err := h.operatorFor(node)
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	if err := op.RebootDomain(id); err != nil {
		h.vmActionErr(w, err, nil)
		return
	}
	if isLocalNode(node) && h.fwMgr != nil {
		if _, ferr := h.fwMgr.Apply(); ferr != nil {
			h.logError("firewall_reapply_after_reboot_failed", ferr, id)
		}
	}
	h.audit.Log(auditFor(r, "vm.reboot", id, nil))
	jsonResp(w, http.StatusOK, map[string]string{"status": "reboot"})
}

func (h *Handler) SuspendVM(w http.ResponseWriter, r *http.Request) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	op, release, err := h.operatorFor(r.URL.Query().Get("node"))
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	if err := op.SuspendDomain(id); err != nil {
		h.vmActionErr(w, err, nil)
		return
	}
	h.audit.Log(auditFor(r, "vm.suspend", id, nil))
	jsonResp(w, http.StatusOK, map[string]string{"status": "suspended"})
}

func (h *Handler) ResumeVM(w http.ResponseWriter, r *http.Request) {
	if err := h.requirePermission(r, "control_power"); err != nil {
		jsonErr(w, http.StatusForbidden, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	if h.rejectPacemakerManaged(w, r, id) {
		return
	}
	node := r.URL.Query().Get("node")
	op, release, err := h.operatorFor(node)
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	if isLocalNode(node) {
		if err := h.checkStartQuota(id); err != nil {
			jsonErr(w, http.StatusConflict, err.Error())
			return
		}
	}
	if err := op.ResumeDomain(id); err != nil {
		h.vmActionErr(w, err, nil)
		return
	}
	h.audit.Log(auditFor(r, "vm.resume", id, nil))
	jsonResp(w, http.StatusOK, map[string]string{"status": "resumed"})
}

func (h *Handler) GetBootDevice(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	device, err := h.compute.GetBootDevice(id)
	if err != nil {
		if errors.Is(err, compute.ErrNotImplemented) {
			jsonResp(w, http.StatusOK, map[string]string{"boot_device": ""})
			return
		}
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResp(w, http.StatusOK, map[string]string{"boot_device": device})
}

// GetVMLogs returns the trailing lines of the VM's hypervisor / guest log.
func (h *Handler) GetVMLogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	lines := 200
	if l := r.URL.Query().Get("lines"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			lines = n
		}
	}
	node := r.URL.Query().Get("node")
	if !isLocalNode(node) && !h.isLocalTarget(node) {
		h.remoteUnsupported(w, "hypervisor_logs_local_only")
		return
	}
	op, release, err := h.operatorFor(node)
	if err != nil {
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer release()
	logs, err := op.GetDomainLog(id, lines)
	if err != nil {
		h.vmActionErr(w, err, nil)
		return
	}
	jsonResp(w, http.StatusOK, map[string]string{"logs": logs})
}

func (h *Handler) SetBootDevice(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Device string `json:"device"`
	}
	if err := decodeBody(r, &req); err != nil {
		jsonErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Device == "" {
		jsonErr(w, http.StatusBadRequest, "device is required")
		return
	}
	if req.Device != "disk" && req.Device != "hd" && req.Device != "cdrom" && req.Device != "network" {
		jsonErr(w, http.StatusBadRequest, "device must be one of: disk, hd, cdrom, network")
		return
	}
	if err := h.compute.SetBootDevice(id, req.Device); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit.Log(auditFor(r, "vm.boot_set", id, map[string]interface{}{"device": req.Device}))
	jsonResp(w, http.StatusOK, map[string]string{"status": "boot device updated"})
}

// SetBootDisk pins the boot to one specific disk, e.g. {"target":"sdb"}.
// Same persistence semantics and permission level as SetBootDevice; the
// audit trail records the chosen target under vm.boot_disk_set.
func (h *Handler) SetBootDisk(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Target string `json:"target"`
	}
	if err := decodeBody(r, &req); err != nil {
		jsonErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Target == "" {
		jsonErr(w, http.StatusBadRequest, "target is required")
		return
	}
	// Reject unknown targets (or cdroms) before touching libvirt: only
	// real disks are valid per-device boot candidates.
	vm, err := h.compute.GetDomain(id)
	if err != nil {
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	valid := false
	for _, d := range vm.Disks {
		if d.Target == req.Target && d.Device == "disk" {
			valid = true
			break
		}
	}
	if !valid {
		jsonErr(w, http.StatusBadRequest, "target must name an existing disk (not a cdrom)")
		return
	}
	if err := h.compute.SetBootDisk(id, req.Target); err != nil {
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit.Log(auditFor(r, "vm.boot_disk_set", id, map[string]interface{}{"target": req.Target}))
	jsonResp(w, http.StatusOK, map[string]string{"status": "boot disk updated"})
}

// GetAutostart returns the libvirtd autostart flag for a VM.
func (h *Handler) GetAutostart(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	enabled, err := h.compute.GetDomainAutostart(id)
	if err != nil {
		if isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResp(w, http.StatusOK, map[string]bool{"autostart": enabled})
}

// SetAutostart toggles the libvirtd autostart flag for a VM.
func (h *Handler) SetAutostart(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		jsonErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.compute.SetDomainAutostart(id, req.Enabled); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit.Log(auditFor(r, "vm.autostart_set", id, map[string]interface{}{"enabled": req.Enabled}))
	jsonResp(w, http.StatusOK, map[string]bool{"autostart": req.Enabled})
}

// ejectISOsAfterShutdown implements two per-VM post-shutdown options
// (fork):
//
//   - eject_iso_on_shutdown: every cdrom drive that still has media
//     inserted is emptied so a leftover ISO doesn't boot again.
//   - install_mode: a freshly created VM booted from its installer ISO;
//     after the first successful shutdown the media is ejected, boot
//     order goes back to the disk and the flag clears, so the installed
//     OS boots normally from then on.
//
// Best-effort only: a failed step is logged, never fails the shutdown,
// and containers (incus) are skipped implicitly — they expose neither
// WebKVM metadata nor cdrom drives.
func (h *Handler) ejectISOsAfterShutdown(id string) {
	// Best-effort by contract: a backend that cannot answer metadata
	// (or a partial test double) must never fail a shutdown that
	// already succeeded.
	defer safego.Recover("iso_eject_after_shutdown")
	meta, err := h.compute.GetVMMeta(id)
	if err != nil || (!meta.EjectISOOnShutdown && !meta.InstallMode) {
		return
	}
	vm, err := h.compute.GetDomain(id)
	if err != nil {
		h.logError("iso_eject_meta_domain_lookup_failed", err, id)
		return
	}
	for _, d := range vm.Disks {
		if d.Device != "cdrom" || d.Source == "" {
			continue
		}
		if err := h.compute.UpdateDiskSource(id, d.Target, ""); err != nil {
			h.logError("iso_eject_after_shutdown_failed", err, id+"/"+d.Target)
			continue
		}
		slog.Info("iso_ejected_after_shutdown", "vm_id", id, "target", d.Target, "source", d.Source)
	}
	if meta.InstallMode {
		if err := h.compute.SetBootDevice(id, "disk"); err != nil {
			h.logError("install_mode_boot_reset_failed", err, id)
		} else {
			slog.Info("install_mode_boot_reset_to_disk", "vm_id", id)
		}
		installed := false
		if _, err := h.compute.UpdateVMMeta(id, models.VMMetaUpdate{InstallMode: &installed}); err != nil {
			h.logError("install_mode_clear_failed", err, id)
		}
	}
}
