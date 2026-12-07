package libvirt

// Fork-only clone features kept through the upstream merge:
//   - CloneDomainFromSnapshot: clone a VM from a snapshot state
//     (internal via qemu-img convert -l, external via the overlay).
//   - KeepMAC cloning: rewriteCloneXML keeps the source MACs when the
//     request asks for it (upstream always regenerates).
//   - nextNVMEDev: NVMe-namespace target naming for bus='nvme' disks.

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"libvirt.org/go/libvirt"

	"github.com/google/uuid"

	"webkvm/internal/models"
)

func (c *Connector) CloneDomainFromSnapshot(id, snapID string, req models.CloneFromSnapshotRequest) (models.VM, error) {
	dom, err := c.lookupDomain(id)
	if err != nil {
		return models.VM{}, err
	}
	defer dom.Free()

	snap, serr := dom.SnapshotLookupByName(snapID, 0)
	if serr != nil {
		return models.VM{}, fmt.Errorf("lookup snapshot %q: %w", snapID, serr)
	}
	snapXML, serr := snap.GetXMLDesc(0)
	snap.Free()
	if serr != nil {
		return models.VM{}, fmt.Errorf("get snapshot %q XML: %w", snapID, serr)
	}
	// dev (sda/sdb/...) -> external overlay file holding the state at
	// snapshot time; disks marked snapshot='no' are listed as excluded.
	overlays, excluded := snapshotExternalDiskOverlays(snapXML)

	return c.cloneDomainDiskCopy(id, models.CloneVMRequest{Name: req.Name, Pool: req.Pool, KeepMAC: req.KeepMAC}, func(srcPath, dstPath, format, dev string) error {
		overlay := overlays[dev]
		if overlay == "" && excluded[dev] {
			// Disk excluded from the snapshot (snapshot='no', e.g. a
			// cdrom): nothing to export, skip it like non-qcow2 disks.
			slog.Warn("clone_from_snapshot_skipped_disk", "snapshot", snapID, "dev", dev, "reason", "snapshot=no")
			return nil
		}
		return convertDiskFromSnapshot(srcPath, dstPath, format, snapID, overlay)
	})
}

func (c *Connector) cloneDomainDiskCopy(id string, req models.CloneVMRequest, copyDisk func(srcPath, dstPath, format, dev string) error) (models.VM, error) {
	dom, err := c.lookupDomain(id)
	if err != nil {
		return models.VM{}, err
	}
	defer dom.Free()

	if state, _, serr := dom.GetState(); serr == nil && state != libvirt.DOMAIN_SHUTOFF {
		return models.VM{}, ErrDomainMustBeStoppedToClone
	}

	xmlDesc, err := dom.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE)
	if err != nil {
		xmlDesc, _ = dom.GetXMLDesc(0)
	}
	if xmlDesc == "" {
		return models.VM{}, fmt.Errorf("cannot get domain XML")
	}

	newUUID := uuid.New().String()
	newName := req.Name
	if !diskBasename(newName) || strings.Contains(newName, "\\") || strings.Contains(newName, "..") {
		return models.VM{}, fmt.Errorf("invalid VM name %q", newName)
	}
	if _, busy := cloneNames.LoadOrStore(newName, struct{}{}); busy {
		return models.VM{}, fmt.Errorf("clone target %q is already being created: %w", newName, os.ErrExist)
	}
	defer cloneNames.Delete(newName)

	xmlDesc = rewriteCloneXML(xmlDesc, newName, newUUID, req.KeepMAC)
	// Remove NVRAM path — libvirt regenerates it from the template on
	// first define of a domain that has none.
	xmlDesc = regexp.MustCompile(`<nvram>[^<]*</nvram>`).ReplaceAllString(xmlDesc, "")

	if req.Network != "" {
		xmlDesc = regexp.MustCompile(`(<source\s+network=)['"][^'"]+['"]`).
			ReplaceAllString(xmlDesc, "${1}'"+xmlEscape(req.Network)+"'")
	}

	poolName := req.Pool
	if poolName == "" {
		poolName = c.DiskPoolName()
	}
	poolPath, err := c.GetPoolPath(poolName)
	if err != nil {
		return models.VM{}, fmt.Errorf("get pool path: %w", err)
	}

	// Clone every <disk device='disk'> block, not just the first —
	// VMs with a secondary data disk used to silently lose it on
	// clone (the new domain referenced the *original*'s second disk
	// file, sharing writable state between two running domains).
	diskRe := regexp.MustCompile(`<disk\b[^>]+device='disk'[^>]*>[\s\S]*?<source\b[^>]*file='([^']+)'[^>]*/>[\s\S]*?</disk>`)
	matches := diskRe.FindAllStringSubmatch(xmlDesc, -1)

	clonedPaths := make([]string, 0, len(matches))
	cleanupAll := func() {
		for _, p := range clonedPaths {
			_ = os.Remove(p)
		}
	}

	for i, dm := range matches {
		fullMatch := dm[0]
		oldDiskPath := dm[1]

		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf("-%d", i+1)
		}
		newDiskName := newName + suffix + ".qcow2"
		newDiskPath := filepath.Join(poolPath, newDiskName)
		if rel, rerr := filepath.Rel(poolPath, newDiskPath); rerr != nil || strings.HasPrefix(rel, "..") || rel == ".." {
			cleanupAll()
			return models.VM{}, fmt.Errorf("invalid disk path")
		}

		originalFormat := "qcow2"
		if fm := regexp.MustCompile(`<driver[^>]*type='([^']+)'`).FindStringSubmatch(fullMatch); len(fm) > 1 {
			originalFormat = fm[1]
		}

		dev := ""
		if tm := regexp.MustCompile(`<target\b[^>]*dev='([^']+)'`).FindStringSubmatch(fullMatch); len(tm) > 1 {
			dev = tm[1]
		}

		if err := copyDisk(oldDiskPath, newDiskPath, originalFormat, dev); err != nil {
			cleanupAll()
			return models.VM{}, fmt.Errorf("clone disk %s: %w", filepath.Base(oldDiskPath), err)
		}
		clonedPaths = append(clonedPaths, newDiskPath)

		// Only the first occurrence of oldDiskPath is replaced so
		// disks that happen to share a source file (rare, but not
		// impossible with hand-edited XML) don't get double-replaced.
		xmlDesc = strings.Replace(xmlDesc, oldDiskPath, newDiskPath, 1)
	}

	if len(clonedPaths) > 0 {
		if pool, perr := c.conn.LookupStoragePoolByName(poolName); perr == nil {
			if rerr := pool.Refresh(0); rerr != nil {
				slog.Warn("clone_pool_refresh_failed", "pool", poolName, "err", rerr.Error())
			}
			pool.Free()
		}
	}

	newDom, err := c.defineDomain(xmlDesc, TrustedDomain)
	if err != nil {
		cleanupAll()
		return models.VM{}, fmt.Errorf("define cloned domain: %w", err)
	}
	defer newDom.Free()

	return c.domainToVM(newDom)
}

func convertDiskFromSnapshot(srcPath, dstPath, format, snapshot, overlay string) error {
	if strings.Contains(srcPath, "..") || strings.Contains(dstPath, "..") {
		return fmt.Errorf("invalid disk path: traversal not allowed")
	}
	if format != "qcow2" {
		return fmt.Errorf("snapshot clone requires qcow2 disks: %s is %s", filepath.Base(srcPath), format)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if overlay != "" {
		if _, err := os.Stat(overlay); err != nil {
			_ = os.Remove(dstPath)
			return fmt.Errorf("snapshot %q is external, overlay file %s not readable: %w", snapshot, overlay, err)
		}
		cmd := exec.CommandContext(ctx, "qemu-img", "convert", "-O", format, "-q", overlay, dstPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			_ = os.Remove(dstPath)
			return fmt.Errorf("qemu-img convert (external snapshot %s, overlay %s): %w (%s)", snapshot, overlay, err, strings.TrimSpace(string(out)))
		}
		return nil
	}

	cmd := exec.CommandContext(ctx, "qemu-img", "convert", "-l", snapshot, "-O", format, "-q", srcPath, dstPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(dstPath)
		outStr := strings.TrimSpace(string(out))
		if strings.Contains(outStr, "Can't find snapshot") {
			return fmt.Errorf("qemu-img convert -l %s: snapshot %q not found inside %s (is it an external snapshot without a matching overlay?): %w (%s)",
				snapshot, snapshot, filepath.Base(srcPath), err, outStr)
		}
		return fmt.Errorf("qemu-img convert -l %s: %w (%s)", snapshot, err, outStr)
	}
	return nil
}

func nextNVMEDev(dom *libvirt.Domain) string {
	xmlDesc, err := dom.GetXMLDesc(0)
	if err != nil {
		return "nvme0n1"
	}
	re := regexp.MustCompile(`<target\b[^>]*dev='nvme(\d+)n\d+'`)
	max := -1
	for _, m := range re.FindAllStringSubmatch(xmlDesc, -1) {
		if i, err := strconv.Atoi(m[1]); err == nil && i > max {
			max = i
		}
	}
	return fmt.Sprintf("nvme%dn1", max+1)
}

func rewriteCloneXML(xmlDesc, newName, newUUID string, keepMACs bool) string {
	xmlDesc = regexp.MustCompile(`<name>[^<]+</name>`).ReplaceAllString(xmlDesc, "<name>"+xmlEscape(newName)+"</name>")
	xmlDesc = regexp.MustCompile(`<uuid>[^<]+</uuid>`).ReplaceAllString(xmlDesc, "<uuid>"+newUUID+"</uuid>")
	xmlDesc = regexp.MustCompile(`<title>[^<]*</title>`).ReplaceAllString(xmlDesc, "")
	if !keepMACs {
		xmlDesc = regexp.MustCompile(`<mac\b[^/]*/>\s*`).ReplaceAllString(xmlDesc, "")
	}
	return xmlDesc
}

func snapshotExternalDiskOverlays(snapshotXML string) (overlays map[string]string, excluded map[string]bool) {
	overlays = map[string]string{}
	excluded = map[string]bool{}

	diskRe := regexp.MustCompile(`<disk\b([^>]*)>([\s\S]*?)</disk>`)
	for _, dm := range diskRe.FindAllStringSubmatch(snapshotXML, -1) {
		attrs, body := dm[1], dm[2]
		// Snapshot <disks> blocks carry the dev as name='vda'; the
		// embedded <domain> disks use <target dev='vda'/>. Prefer the
		// target, fall back to the name attribute.
		dev := ""
		if tm := regexp.MustCompile(`<target\b[^>]*dev='([^']+)'`).FindStringSubmatch(body); len(tm) > 1 {
			dev = tm[1]
		} else if nm := regexp.MustCompile(`\bname='([^']+)'`).FindStringSubmatch(attrs); len(nm) > 1 {
			dev = nm[1]
		}
		if dev == "" {
			continue
		}
		mode := ""
		if am := regexp.MustCompile(`\bsnapshot='([^']+)'`).FindStringSubmatch(attrs); len(am) > 1 {
			mode = am[1]
		}
		switch mode {
		case "external":
			if sm := regexp.MustCompile(`<source\b[^>]*file='([^']+)'`).FindStringSubmatch(body); len(sm) > 1 {
				overlays[dev] = sm[1]
			}
		case "no":
			excluded[dev] = true
		}
	}
	return overlays, excluded
}
