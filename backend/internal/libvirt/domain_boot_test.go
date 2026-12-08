package libvirt

import (
	"strings"
	"testing"
)

const bootTestXML = `<domain type='kvm'>
  <name>vm1</name>
  <os>
    <type arch='x86_64' machine='q35'>hvm</type>
    <boot dev='hd'/>
  </os>
  <devices>
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2'/>
      <source file='/var/lib/libvirt/images/vm1.qcow2'/>
      <target dev='vda' bus='virtio'/>
      <boot order='2'/>
    </disk>
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2'/>
      <source file='/var/lib/libvirt/images/vm1-b.qcow2'/>
      <target dev='vdb' bus='virtio'/>
    </disk>
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='/var/lib/libvirt/images/install.iso'/>
      <target dev='sda' bus='sata'/>
      <readonly/>
    </disk>
    <interface type='bridge'>
      <source bridge='vmbr0'/>
      <target dev='tap0'/>
      <boot order='3'/>
    </interface>
  </devices>
</domain>`

func TestSetBootDiskXML_PinsSingleDisk(t *testing.T) {
	out, err := setBootDiskXML(bootTestXML, "vdb")
	if err != nil {
		t.Fatalf("setBootDiskXML: %v", err)
	}
	if strings.Contains(out, "<boot dev=") {
		t.Error("legacy <boot dev> element should be removed from <os>")
	}
	if strings.Count(out, "<boot order=") != 1 {
		t.Errorf("want exactly one per-device boot, got: %s", out)
	}
	if !strings.Contains(out, `<target dev='vdb' bus='virtio'/><boot order='1'/>`) {
		t.Errorf("boot order='1' not inserted after vdb target: %s", out)
	}
	if strings.Contains(out, "order='2'") || strings.Contains(out, "order='3'") {
		t.Errorf("foreign per-device boot orders should be stripped: %s", out)
	}
	// Roundtrip: the pinned disk is what the parser reports.
	if got := bootDiskTargetFromXML(out); got != "vdb" {
		t.Errorf("bootDiskTargetFromXML = %q, want vdb", got)
	}
	if got := bootOrderFromXML(out); got != "disk" {
		t.Errorf("bootOrderFromXML = %q, want default disk", got)
	}
}

func TestSetBootDiskXML_ReplacesPreviousBootDisk(t *testing.T) {
	pinned, err := setBootDiskXML(bootTestXML, "vda")
	if err != nil {
		t.Fatalf("setBootDiskXML(vda): %v", err)
	}
	out, err := setBootDiskXML(pinned, "vdb")
	if err != nil {
		t.Fatalf("setBootDiskXML(vdb): %v", err)
	}
	if got := bootDiskTargetFromXML(out); got != "vdb" {
		t.Errorf("bootDiskTargetFromXML = %q, want vdb after re-pin", got)
	}
	if strings.Count(out, "<boot order=") != 1 {
		t.Errorf("want exactly one per-device boot, got: %s", out)
	}
}

func TestSetBootDiskXML_Errors(t *testing.T) {
	if _, err := setBootDiskXML(bootTestXML, "vdz"); err == nil {
		t.Error("unknown target should error")
	}
	if _, err := setBootDiskXML(bootTestXML, ""); err == nil {
		t.Error("empty target should error")
	}
	// cdrom targets are not valid per-disk boot candidates.
	if _, err := setBootDiskXML(bootTestXML, "sda"); err == nil {
		t.Error("cdrom target should error")
	}
}

func TestBootDiskTargetFromXML(t *testing.T) {
	if got := bootDiskTargetFromXML(bootTestXML); got != "vda" {
		t.Errorf("bootDiskTargetFromXML = %q, want vda (order 2 < interface order 3)", got)
	}
	if got := bootDiskTargetFromXML(strings.Replace(bootTestXML, `<boot dev='hd'/>`, "", 1)); got != "vda" {
		t.Errorf("bootDiskTargetFromXML = %q, want vda without os boot too", got)
	}
	noPerDevice := removeAllPerDeviceBoot(bootTestXML)
	if got := bootDiskTargetFromXML(noPerDevice); got != "" {
		t.Errorf("bootDiskTargetFromXML = %q, want empty when no per-device boot", got)
	}
	// cdrom with a boot order must not be reported as boot disk.
	cdromBooted := strings.Replace(bootTestXML, `<target dev='sda' bus='sata'/>`,
		`<target dev='sda' bus='sata'/><boot order='1'/>`, 1)
	if got := bootDiskTargetFromXML(cdromBooted); got != "vda" {
		t.Errorf("bootDiskTargetFromXML = %q, want vda (cdrom must not count)", got)
	}
}

func TestRemoveAllPerDeviceBoot(t *testing.T) {
	out := removeAllPerDeviceBoot(bootTestXML)
	if strings.Contains(out, "<boot order=") {
		t.Errorf("per-device boots should be stripped: %s", out)
	}
	if !strings.Contains(out, "<boot dev='hd'/>") {
		t.Error("legacy <boot dev> must be preserved")
	}
}

// TestSanitize_PerDeviceBootOrderAllowed proves the import sanitizer lets a
// per-device <boot order='1'/> through on a disk: SetBootDisk relies on the
// element surviving sanitisation wherever untrusted XML is re-defined.
func TestSanitize_PerDeviceBootOrderAllowed(t *testing.T) {
	in := generatedXML(t, "seabios", "i440fx", "vnc")
	marker := `<target dev='vda' bus='virtio'/>`
	if !strings.Contains(in, marker) {
		t.Fatalf("generated XML has no %s target: %s", marker, in)
	}
	in = strings.Replace(in, marker, marker+"<boot order='1'/>", 1)
	out, err := SanitizeDomainXML(in, untrusted())
	if err != nil {
		t.Fatalf("SanitizeDomainXML rejected per-device boot order: %v", err)
	}
	if !strings.Contains(out, `<boot order='1'/>`) {
		t.Errorf("per-device boot order lost in sanitisation: %s", out)
	}
}
