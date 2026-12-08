package libvirt

import (
	"fmt"
	"regexp"
	"strings"
)

// Boot order has two mutually exclusive styles in libvirt:
//
//   - the legacy <boot dev='hd'/> element inside <os> (one per device TYPE), and
//   - per-device <boot order='N'/> elements inside <disk>/<interface>/...
//
// libvirt refuses to define a domain that mixes both styles, so switching
// between them must strip the other style first. These helpers operate on
// domain XML strings so they can be unit-tested without a hypervisor.

var (
	// osBootDevRE matches the legacy <boot dev='…'/> element (present in
	// <os>; per-device boots use order=, never dev=).
	osBootDevRE = regexp.MustCompile(`<boot dev='[^']*'/>`)

	// perDeviceBootRE matches a per-device <boot order='N'/> element.
	perDeviceBootRE = regexp.MustCompile(`<boot order='[0-9]+'/>`)

	// bootOrderRE extracts the order from a per-device boot element.
	bootOrderRE = regexp.MustCompile(`<boot\b[^>]*\border='([0-9]+)'[^>]*/>`)

	// diskOpenTagDeviceRE extracts device= from a <disk> open tag.
	diskOpenTagDeviceRE = regexp.MustCompile(`<disk\b[^>]*\bdevice='([^']+)'[^>]*>`)

	// diskTargetTagRE matches the <target dev='…'/> element inside a disk.
	diskTargetTagRE = regexp.MustCompile(`<target\b[^>]*/>`)

	// fullDiskBlockRE matches a whole <disk>…</disk> block.
	fullDiskBlockRE = regexp.MustCompile(`(?s)<disk\b[^>]*>.*?</disk>`)

	// bootDevAttrRE extracts the dev= attribute from a self-closing tag.
	bootDevAttrRE = regexp.MustCompile(`\bdev='([^']+)'`)

	// bootDiskTargetRE whitelists a <target dev> value before it is used to
	// locate a disk block: it is matched with QuoteMeta inside
	// findDiskBlockByTarget, so this is defence in depth, not the only line.
	bootDiskTargetRE = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,20}$`)
)

// removeOSBootDev strips the legacy <boot dev='…'/> element from <os>.
func removeOSBootDev(xmlDesc string) string {
	return osBootDevRE.ReplaceAllString(xmlDesc, "")
}

// removeAllPerDeviceBoot strips every per-device <boot order='N'/> element
// from disks, cdroms and interfaces.
func removeAllPerDeviceBoot(xmlDesc string) string {
	return perDeviceBootRE.ReplaceAllString(xmlDesc, "")
}

// bootDiskTargetFromXML returns the target of the <disk device='disk'> that
// carries the lowest per-device <boot order>, or "" when no disk has one
// (legacy type-based boot mode). cdrom devices never count as the boot disk.
func bootDiskTargetFromXML(xmlDesc string) string {
	best, bestOrder := "", -1
	for _, block := range fullDiskBlockRE.FindAllString(xmlDesc, -1) {
		dm := diskOpenTagDeviceRE.FindStringSubmatch(block)
		if len(dm) < 2 || dm[1] != "disk" {
			continue
		}
		tm := diskTargetTagRE.FindStringSubmatch(block)
		if len(tm) == 0 {
			continue
		}
		target := devAttrValue(tm[0])
		if target == "" {
			continue
		}
		for _, om := range bootOrderRE.FindAllStringSubmatch(block, -1) {
			order := atoiSafe(om[1])
			if best == "" || order < bestOrder {
				best, bestOrder = target, order
			}
		}
	}
	return best
}

// devAttrValue extracts the dev= attribute value from a self-closing tag.
func devAttrValue(tag string) string {
	m := bootDevAttrRE.FindStringSubmatch(tag)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// setBootDiskXML rewrites xmlDesc so that the disk with <target dev='{target}'>
// becomes the sole boot device via a per-device <boot order='1'/>. The legacy
// <boot dev> element and any other per-device boot orders are removed: libvirt
// rejects a definition mixing both boot styles.
func setBootDiskXML(xmlDesc, target string) (string, error) {
	xmlDesc = removeOSBootDev(xmlDesc)
	xmlDesc = removeAllPerDeviceBoot(xmlDesc)

	block, err := findDiskBlockByTarget(xmlDesc, target)
	if err != nil {
		return "", err
	}
	// Only real disks are bootable this way: a cdrom target must fall back
	// to the legacy <boot dev='cdrom'/> style instead.
	if dm := diskOpenTagDeviceRE.FindStringSubmatch(block); len(dm) >= 2 && dm[1] != "disk" {
		return "", fmt.Errorf("disk %s not found (target belongs to a %s device)", target, dm[1])
	}

	tm := diskTargetTagRE.FindString(block)
	if tm == "" {
		return "", fmt.Errorf("disk %s has no <target> element", target)
	}
	newBlock := strings.Replace(block, tm, tm+"<boot order='1'/>", 1)
	return strings.Replace(xmlDesc, block, newBlock, 1), nil
}
