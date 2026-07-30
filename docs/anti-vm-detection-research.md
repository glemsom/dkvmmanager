# Anti-VM Detection Research: Hiding KVM/QEMU Virtualisation from Windows Gaming Guests

> **Purpose:** Comprehensive reference for countering anti-cheat and anti-VM mechanisms
> in Windows gaming VMs on KVM/QEMU, covering detection vectors, host-side
> hardening, guest-side hardening, and available tooling.

---

## Table of Contents

1. [What Anti-Cheat Engines Look For](#1-what-anti-cheat-engines-look-for)
2. [QEMU/Libvirt Configuration Countermeasures](#2-qemulibvirt-configuration-countermeasures)
3. [Guest-Side Countermeasures](#3-guest-side-countermeasures)
4. [Tools and Projects](#4-tools-and-projects)
5. [Trade-Offs](#5-trade-offs)
6. [References](#6-references)

---

## 1. What Anti-Cheat Engines Look For

Anti-cheat engines (EAC, BattlEye, Vanguard, Denuvo, Xigncode3) enumerate
virtualisation artefacts across several independent dimensions. Any single
un-hidden signal can flag the environment as a VM.

### 1.1 CPUID Leaves

**Leaf 1 — ECX — Hypervisor Bit (bit 31)**

| Register | Bit | Meaning                          |
|----------|-----|----------------------------------|
| ECX      | 31  | 1 = running under a hypervisor   |

When CPUID leaf `0x01` is executed (standard CPU feature enumeration), ECX
bit 31 is set to 1 if the CPU is virtualised. This is the single most
universal check.

- **Source:** Intel SDM Vol. 2A, CPUID instruction — "A hypervisor
  typically sets this bit to indicate its presence to the guest OS."

**Hypervisor Leaf — 0x40000000 Series**

Guests interrogate leaves `0x40000000`–`0x400000ff` to identify the
hypervisor vendor:

| Leaf        | Register | Value (ASCII)  | Meaning         |
|-------------|----------|----------------|-----------------|
| 0x40000000  | EBX:ECX:EDX | "KVMKVMKVM" | KVM signature   |
| 0x40000000  | EBX:ECX:EDX | "TCGTCGTCG" | QEMU TCG (TCG)  |
| 0x40000001  | EAX      | Feature flags  | KVM features    |

KVM returns `0x4b4d564b` (EBX), `0x564b4d56` (ECX), `0x0000004d` (EDX) =
"KVMKVMKVM".  The maximum leaf in EAX tells the guest how far to probe.

- **Source:** <https://www.kernel.org/doc/html/latest/virt/kvm/x86/cpuid.html>

**Leaf 0x80000001 — ECX bit 0 (SVM flag)**

AMD SVM virtualisation bit. Set on bare metal when SVM is available; KVM
can mask it. Presence on Intel hardware (no SVM) is an immediate VM
detection.

**Leaf 0x1 — ECX bits 5, 7 (VMX/SVM flags)**

If VMX (Intel) or SVM (AMD) features are reported in a guest that shouldn't
have nested virtualisation enabled, it strongly implies a VM.

### 1.2 MSRs (Model-Specific Registers)

KVM exposes custom MSRs in the range `0x4b564d00`–`0x4b564dff`:

| MSR Address      | Name                    | Purpose                          |
|------------------|-------------------------|----------------------------------|
| 0x4b564d00       | MSR_KVM_WALL_CLOCK_NEW | Wall-clock time (kvmclock)       |
| 0x4b564d01       | MSR_KVM_SYSTEM_TIME    | System time                      |
| 0x4b564d03       | MSR_KVM_STEAL_TIME     | Steal-time accounting            |
| 0x4b564d04       | MSR_KVM_EOI_EN         | PV EOI optimisation              |
| 0x11             | MSR_KVM_WALL_CLOCK     | Deprecated wall-clock            |
| 0x12             | MSR_KVM_SYSTEM_TIME    | Deprecated system time           |

Windows drivers can probe for the presence and behaviour of these MSRs.
E.g. checking whether writing to `0x4b564d00` produces expected kvmclock
semantics.

- **Source:** <https://www.kernel.org/doc/html/latest/virt/kvm/x86/msr.html>

### 1.3 DMI/SMBIOS Strings

By default QEMU writes its own identity into SMBIOS/DMI tables:

| SMBIOS Type | Field            | Default QEMU Value         |
|-------------|------------------|----------------------------|
| Type 0      | BIOS Vendor      | "SeaBIOS" or "EFI Development Kit II" |
| Type 0      | BIOS Version     | "rel-1.16.2-0-gea1b7a073390-prebuilt.qemu.org" |
| Type 1      | Manufacturer     | "QEMU"                     |
| Type 1      | Product Name     | "Standard PC (Q35 + ICH9, 2009)" or "Standard PC (i440FX + PIIX, 1996)" |
| Type 1      | Version          | "pc-q35-7.2" or similar    |
| Type 2      | Manufacturer     | "QEMU"                     |
| Type 2      | Product Name     | "Standard PC (Q35 + ICH9, 2009)" |
| Type 3      | Manufacturer     | "QEMU"                     |
| Type 3      | Version          | "pc-q35-7.2"               |

These are read from sysfs on Linux (`/sys/class/dmi/id/`) or via WMI/SMBIOS
on Windows (e.g. `wmic bios get manufacturer`).

### 1.4 ACPI Tables

CCSR (ACPI Root System Description Table) signature is fixed, but the
**OEM ID** and **OEM Table ID** fields often leak:

```text
RSDT @ 0x???? (6 bytes OEM ID: "BOCHS "
    8 bytes OEM Table ID: "BXPC    "
    4 bytes OEM Revision: 0x1
    4 bytes Creator ID: "BXPC"
    4 bytes Creator Revision: 0x1
```

QEMU's default ACPI tables carry "BOCHS" / "BXPC" identifiers.

Other tables of interest:
- **FADT** — `OEM_ID: "BOCHS "`, `Creator_ID: "BXPC"`
- **APIC** / **MADT** — often contains "BOCHS" if unmodified

### 1.5 PCI Device IDs

Paravirtualised devices use Red Hat / QEMU vendor IDs:

| Vendor ID | Device ID(s)       | Driver            |
|-----------|--------------------|-------------------|
| 0x1af4    | 0x1000–0x1042      | Virtio (all types)|
| 0x1af4    | 0x1041             | virtio-net        |
| 0x1af4    | 0x1042             | virtio-blk        |
| 0x1af4    | 0x1043             | virtio-console    |
| 0x1af4    | 0x1044             | virtio-scsi       |
| 0x1af4    | 0x1045             | virtio-balloon    |
| 0x1af4    | 0x1048             | virtio-gpu        |
| 0x1af4    | 0x1049             | virtio-input      |
| 0x1af4    | 0x104a             | virtio-sound      |
| 0x1af4    | 0x104d             | virtio-mem        |
| 0x1234    | 0x1111             | QEMU VGA (Bochs)  |
| 0x1234    | 0x1111             | QEMU XHCI         |

Real hardware uses real vendor IDs (e.g. `0x10de` for NVIDIA, `0x8086` for
Intel). The presence of `0x1af4` anywhere in `lspci` / Device Manager is a
strong VM indicator.

### 1.6 MAC Address OUIs

QEMU guest network adapters default to MAC prefix `52:54:00`, which is
the QEMU virtual NIC OUI registered to the QEMU project.

| OUI         | Assignment     |
|-------------|----------------|
| 52:54:00    | QEMU (registered) |
| 08:00:27    | Oracle (VirtualBox) |
| 00:50:56    | VMware         |
| 00:0c:29    | VMware         |
| 00:15:5d    | Hyper-V        |
| 00:03:ff    | Microsoft Hyper-V |
| 00:1c:42    | Parallels      |
| 00:0f:4b    | Virtual Iron   |

### 1.7 Disk Model Strings

QEMU's virtual disk backends report identifiable model strings:

| Storage backend | Model string example          |
|-----------------|-------------------------------|
| virtio-blk      | "QEMU HARDDISK"               |
| virtio-scsi     | "QEMU HARDDISK"               |
| SATA (AHCI)     | "QEMU HARDDISK"               |
| NVMe            | "QEMU NVMe Ctrl"              |
| IDE             | "QEMU DVD-ROM" / "QEMU HARDDISK" |

In Windows, `wmic diskdrive get model` or PowerShell
`Get-PhysicalDisk` will show these strings.

### 1.8 Windows Registry Artifacts

Commonly checked registry keys:

```reg
HKLM\HARDWARE\DESCRIPTION\System\BIOS
  - SystemManufacturer  → "QEMU"
  - SystemProductName   → "Standard PC ..."

HKLM\HARDWARE\DEVICEMAP\Scsi\Scsi Port 0\Scsi Bus 0\Target Id 0\Logical Unit Id 0
  - Identifier          → "QEMU     HARDDISK"

HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion
  - ProductName         → sometimes leaks

HKLM\SYSTEM\CurrentControlSet\Services\Disk\Enum
  - "0"                 → contains driver string, may include "qemu"

HKLM\SYSTEM\CurrentControlSet\Enum\PCI
  - Sub-keys for 1AF4 (Red Hat virtio) devices

HKLM\SYSTEM\CurrentControlSet\Services\*virtio*
  - Presence of vioscsi, viostor, viorng, vioser, netkvm, etc.
```

### 1.9 Timing Attacks (RDTSC)

The guest's Time-Stamp Counter (TSC) can reveal virtualisation:

- **High latency RDTSCP/RDTSC**: VM exits for TSC access (unless TSC
  scaling or TSC offsetting is used) add measurable overhead.
- **TSC frequency mismatch**: the guest sees a TSC frequency that
  corresponds to the host's frequency rather than a plausible mobile/desktop
  CPU frequency.
- **TSC dead time**: some anti-cheat engines execute RDTSC before and after
  a known-cheap operation (e.g. CPUID) and measure the delta.  A high delta
  (because CPUID traps to the host) implies VM.

### 1.10 Presence of Paravirtualised Drivers

Windows driver inventory (e.g. `driverquery` or WMI) is checked for:

```text
vioscsi.sys    — VirtIO SCSI pass-through
viostor.sys    — VirtIO block storage
viorng.sys     — VirtIO RNG
vioser.sys     — VirtIO serial
netkvm.sys     — VirtIO network
balloon.sys    — VirtIO memory balloon
pvpanic.sys    — PV panic device
```

---

## 2. QEMU/Libvirt Configuration Countermeasures

### 2.1 SMBIOS Overrides

Override SMBIOS fields in the libvirt domain XML (`<sysinfo>` element) or
via QEMU command-line flags:

**libvirt XML:**

```xml
<os>
  <smbios mode='sysinfo'/>
  ...
</os>

<sysinfo type='smbios'>
  <bios>
    <entry name='vendor'>American Megatrends Inc.</entry>
    <entry name='version'>F15</entry>
    <entry name='date'>09/15/2023</entry>
    <entry name='release'>5.17</entry>
  </bios>
  <system>
    <entry name='manufacturer'>Gigabyte Technology Co., Ltd.</entry>
    <entry name='product'>Z690 AORUS PRO</entry>
    <entry name='version'>1.0</entry>
    <entry name='serial'>S123456789</entry>
    <entry name='uuid'>00000000-0000-0000-0000-000000000000</entry>
    <entry name='sku'>SKU123</entry>
    <entry name='family'>Z690</entry>
  </system>
  <baseBoard>
    <entry name='manufacturer'>Gigabyte Technology Co., Ltd.</entry>
    <entry name='product'>Z690 AORUS PRO</entry>
    <entry name='version'>1.0</entry>
    <entry name='serial'>S987654321</entry>
  </baseBoard>
  <chassis>
    <entry name='manufacturer'>Gigabyte Technology Co., Ltd.</entry>
    <entry name='version'>1.0</entry>
    <entry name='serial'>C123456789</entry>
    <entry name='asset'>No Asset Tag</entry>
    <entry name='sku'>Default string</entry>
  </chassis>
</sysinfo>
```

**QEMU command-line equivalents:**

```bash
# SMBIOS type 0 (BIOS)
-smbios type=0,vendor="American Megatrends Inc.",version="F15",date="09/15/2023",release=5.17

# SMBIOS type 1 (System)
-smbios type=1,manufacturer="Gigabyte Technology Co., Ltd.",product="Z690 AORUS PRO",\
        version="1.0",serial="S123456789",uuid="00000000-0000-0000-0000-000000000000",\
        sku="SKU123",family="Z690"

# SMBIOS type 2 (Baseboard)
-smbios type=2,manufacturer="Gigabyte Technology Co., Ltd.",product="Z690 AORUS PRO",\
        version="1.0",serial="S987654321"

# SMBIOS type 3 (Chassis)
-smbios type=3,manufacturer="Gigabyte Technology Co., Ltd.",version="1.0",\
        serial="C123456789",asset="No Asset Tag",sku="Default string"
```

- **Source:** <https://libvirt.org/formatdomain.html#smbios-system-information>

### 2.2 CPU Model Tuning

**Option A: Host Passthrough (best compatibility, but least hiding)**

```xml
<cpu mode='host-passthrough' check='none'>
  <feature policy='disable' name='hypervisor'/>
</cpu>
```

`host-passthrough` forwards the exact host CPUID to the guest. This gives
maximum performance but leaks host CPU details (e.g. an AMD host exposed to
a guest that expects Intel).

The `hypervisor` flag (bit 31 of ECX, leaf 1) can be *removed* from the
guest view using `<feature policy='disable' name='hypervisor'/>`.

**Option B: Custom CPU Model (most hiding)**

```xml
<cpu mode='custom' match='exact'>
  <model fallback='allow'>EPYC-Rome</model>
  <feature policy='disable' name='hypervisor'/>
  <feature policy='disable' name='svm'/>
  <feature policy='disable' name='vmx'/>
  <feature policy='disable' name='kvm'/>
</cpu>
```

Disable these CPUID features:
| Feature flag | CPUID leaf / bit | Why hide it            |
|-------------|------------------|------------------------|
| `hypervisor`| Leaf 1, ECX [31] | Hypervisor presence    |
| `svm`       | Leaf 0x80000001, ECX [0] | AMD virtualisation (on Intel hosts) |
| `vmx`       | Leaf 1, ECX [5]  | Intel VMX (on AMD hosts) |
| `kvm`       | Leaf 0x40000001  | KVM feature leaf presence |

You can model the CPU as an older mainstream desktop CPU (e.g. Intel
Core i7-8700K, AMD Ryzen 7 5800X) that doesn't exist as a server/VM CPU.

**Option C: Identifier-based CPU models**

Hide the signature completely by providing a baseline CPU only found in
real desktop hardware:

```xml
<cpu mode='custom' match='exact'>
  <model fallback='forbid'>Nehalem</model>
  <feature policy='disable' name='hypervisor'/>
</cpu>
```

### 2.3 ACPI Table Overrides

QEMU supports loading custom ACPI tables:

```bash
# Override DSDT
-acpitable sig=DSDT,file=/path/to/custom/DSDT.aml

# Override any table
-acpitable sig=APIC,file=/path/to/custom/APIC.aml
```

The goal is to strip or change OEM identifiers from `"BOCHS "` /
`"BXPC"` to values matching real hardware (e.g. `"ALASKA"` / `"A M I "`).

#### SLIC Table Override (Implemented)

A minimal SLIC (Software Licensing) table is injected via `-acpitable file=<path>`.
QEMU propagates the SLIC table's `oem_id` and `oem_table_id` to its RSDT and FADT,
replacing the default `"BOCHS "` / `"BXPC"` identifiers without needing full DSDT
replacement.

The table is built at runtime by `internal/vm/slic.go`:

- `BuildSLICTable(oemID, oemTableID string) []byte` — produces a valid ACPI table
  header + minimal SLIC data.
- `ComputeACPIChecksum(data []byte) byte` — computes the ACPI checksum such that
  all bytes (including checksum) sum to zero modulo 256.
- The table is written to the VM data directory as `slic.dat`.
- Gated behind the existing **Use host DMI** toggle — enabled alongside SMBIOS
  injection.

**Benefits over full DSDT replacement:**
- No need for external tools (iasl) at build time.
- Zero-copy header propagation — QEMU handles table forwarding.
- Minimal overhead: a 84-byte table with a valid checksum.

**Tools for table manipulation:**
- **iasl** (Intel ACPI Source Language compiler/decompiler) — decompile,
  edit, recompile tables.
- **ACPIe** (Linux tool) for runtime table inspection.

### 2.4 Device Hiding

#### 2.4.1 Avoid Virtio Entirely

Replace all virtio devices with emulated devices:

| Function          | Virtio device (avoid) | Emulated alternative    | QEMU device flag                   |
|-------------------|------------------------|-------------------------|-------------------------------------|
| Network           | virtio-net             | e1000e or rtl8139       | `-nic user,model=e1000e`           |
| Storage           | virtio-blk / virtio-scsi | SATA AHCI or IDE      | `-drive ...,if=ide` or `-device ahci` |
| Graphics          | virtio-gpu             | QXL or VGA              | `-vga qxl` or `-vga std`           |
| Balloon           | virtio-balloon         | — (omit)                | —                                   |
| RNG               | virtio-rng             | — (omit)                | —                                   |
| Input             | virtio-input           | USB tablet              | `-device usb-tablet`                |
| Serial            | virtio-serial          | ISA serial              | `-serial ...`                       |
| SCSI controller   | virtio-scsi            | LSI 53C895A (mptsas)    | `-device mptsas1068`                |

**Performance impact:** Emulated devices add CPU overhead. VFIO
passthrough of a real NIC/storage controller is the safest alternative
(see below).

#### 2.4.2 VFIO Passthrough

Pass through a real PCI device (GPU, NVMe, USB controller) to the guest.
The guest sees real hardware with real vendor/device IDs, DMI strings from
the device itself, and none of the QEMU virtio artifice.

```xml
<hostdev mode='subsystem' type='pci' managed='yes'>
  <source>
    <address domain='0x0000' bus='0x01' slot='0x00' function='0x0'/>
  </source>
</hostdev>
```

- **Source:** <https://wiki.archlinux.org/title/PCI_passthrough_via_OVMF>

**Caveats:** Requires IOMMU (VT-d/AMD-Vi), a spare GPU, ACS support on the
motherboard, and often a vendor-specific ROM for the GPU.

#### 2.4.3 Hybrid Approach (Emulated NIC + Passthrough GPU)

A common gaming-VM pattern:

1. **GPU:** VFIO passthrough (real NVIDIA/AMD hardware)
2. **Storage:** `virtio-scsi` for the OS disk (tolerable risk) or NVMe
   passthrough
3. **Network:** Emulated `e1000e` NIC (less common than virtio-net in
   anti-cheat telemetry)
4. **Audio:** Pass through the GPU's HDMI/DP audio or a real USB audio
   device
5. **USB:** Pass through a real USB controller for keyboard/mouse

### 2.5 MAC Address OUI Choices

Avoid `52:54:00` (QEMU). Use a MAC from a real NIC manufacturer:

```xml
<mac address='00:15:5d:XX:XX:XX'/>  <!-- Hyper-V range — works but hints at VM -->
<mac address='74:d0:2b:XX:XX:XX'/>  <!-- ASIX (real USB NIC vendor) -->
<mac address='fc:aa:14:XX:XX:XX'/>  <!-- Intel (desirable) -->
<mac address='70:85:c2:XX:XX:XX'/>  <!-- Realtek -->
<mac address='e0:d5:5e:XX:XX:XX'/>  <!-- Broadcom -->
```

**Note:** The first three octets (OUI) need to be looked up in the IEEE
OUI database. Using an OUI registered to a company known for consumer
hardware is best.

### 2.6 TPM / fTPM

Windows 11 requires a TPM 2.0. QEMU provides a software TPM (swtpm):

```xml
<tpm model='tpm-crb'>
  <backend type='emulator' version='2.0'/>
</tpm>
```

A software TPM is detectable (the device is `TPM 2.0 Device` on the system
but manifests in SW TPM-specific ACPI entries).  For maximum concealment,
use a discrete TPM passthrough or a real hardware TPM module via SPI
passthrough.  The software TPM is rarely checked by anti-cheat, but a
hardware TPM is preferable.

### 2.7 UEFI (OVMF) vs Legacy BIOS

| Feature     | OVMF (UEFI)              | SeaBIOS (legacy)       |
|-------------|--------------------------|------------------------|
| Detections  | UEFI variables accessible via `efibootmgr`, some contain QEMU strings | BIOS DMI strings as described |
| Hiding      | Clear UEFI variables (`efi_variables`), some DMI overrides in OVMF don't work | Full SMBIOS control via `-smbios` |
| Performance | Better, required for GPU passthrough with Resizable BAR | Worse for modern OSes |
| Recommendation | **Use OVMF** but carefully clean UEFI variables | Avoid |

UEFI variables from OVMF can be cleaned by copying `OVMF_VARS.fd` and
patching known strings before first boot.

### 2.8 Kernel Parameters

The KVM kernel module (`kvm.ko` / `kvm_amd.ko` / `kvm_intel.ko`) supports
several parameters that affect detectability:

```bash
# /etc/modprobe.d/kvm.conf

# Hide KVM from the guest (older approach, limited effect)
options kvm ignore_msrs=1

# KVM Intel/AMD specific
options kvm_intel nested=0            # Disable nested virtualisation
options kvm_amd nested=0

# Prevent kvmclock from being advertised
# (this is controlled at the VM level, not module params)
```

**Important parameters:**

| Parameter          | Effect                                      |
|--------------------|---------------------------------------------|
| `ignore_msrs=1`    | KVM will not inject #GP for unhandled MSR accesses; can mask MSR probing |
| `nested=0`         | Disables nested VMX/SVM advertisement        |
| `ept=1` / `npt=1`  | 2nd-level address translation (performance)  |

`ignore_msrs=1` can be set per-VM in libvirt:

```xml
<features>
  <hyperv>
    ...
  </hyperv>
  <kvm>
    <hidden state='on'/>
  </kvm>
  ...
</features>
```

The `<hidden state='on'/>` element tells KVM to clear ECX bit 31 on CPUID
leaf 1 — i.e. to hide the hypervisor bit.

```bash
# QEMU equivalent
-cpu host,hv_relaxed,hv_spinlocks=0x1fff,hv_vapic,hv_time,\
  hv_vpindex,hv_reset,hv_synic,hv_stimer,hv_frequencies,\
  +kvm_pv_eoi,-hypervisor
```

---

## 3. Guest-Side Countermeasures

### 3.1 Windows Registry Hacks

After first boot and SMBIOS/device overrides, the remaining Windows
registry artefacts need cleaning:

**Remove KVM/QEMU registry traces:**

```reg
Windows Registry Editor Version 5.00

; --- Fix BIOS info ---
[HKEY_LOCAL_MACHINE\HARDWARE\DESCRIPTION\System\BIOS]
"SystemManufacturer"="Gigabyte Technology Co., Ltd."
"SystemProductName"="Z690 AORUS PRO"
"SystemVersion"="1.0"
"BaseBoardManufacturer"="Gigabyte Technology Co., Ltd."
"BaseBoardProduct"="Z690 AORUS PRO"

; --- Remove virtio driver traces ---
; Delete this whole key structure if possible
; (requires taking ownership of the service keys)
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\vioscsi]
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\viostor]
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\netkvm]
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\balloon]
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\vioser]
[-HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\viorng]

; --- Fix disk identification ---
[HKEY_LOCAL_MACHINE\HARDWARE\DEVICEMAP\Scsi\Scsi Port 0\Scsi Bus 0\Target Id 0\Logical Unit Id 0]
"Identifier"="Samsung SSD 870 EVO 1TB"
"Inquiry Data"="Samsung SSD 870 EVO 1TB               "

; --- Remove QEMU from Boot Configuration Data ---
; C:\Windows\System32\bcdedit /set {current} description "Windows Boot Manager"
```

**Important:** Removing virtio drivers will break the system if the VM
boots from a virtio disk. Do this only if using emulated storage or
passthrough devices.

### 3.2 Hyper-V Enlightenments

Paradoxically, enabling Hyper-V enlightenments both improves performance
**and** helps hide KVM — because Windows expects these MSR/CPUID
interfaces from Hyper-V and treats them as "native" when present.

Enable in libvirt:

```xml
<features>
  <hyperv>
    <relaxed state='on'/>
    <vapic state='on'/>
    <spinlocks state='on' retries='8191'/>
    <vpindex state='on'/>
    <synic state='on'/>
    <stimer state='on'>
      <direct state='on'/>
    </stimer>
    <reset state='on'/>
    <frequencies state='on'/>
    <reenlightenment state='on'/>
    <tlbflush state='on'/>
    <ipi state='on'/>
    <evmcs state='on'/>
  </hyperv>
  <kvm>
    <hidden state='on'/>
  </kvm>
</features>
```

**QEMU command-line equivalent:**

```bash
-cpu host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_vpindex,\
  hv_synic,hv_stimer,hv_reset,hv_frequencies,hv_reenlightenment,\
  hv_tlbflush,hv_ipi,hv_evmcs,-hypervisor,kvm=off
```

**Explanation of key enlightenments:**

| Flag                 | Effect                                    | Hiding benefit                    |
|----------------------|-------------------------------------------|-----------------------------------|
| `hv_relaxed`         | Relaxes ALTERNATIVE_1 MSR access          | Simulates Hyper-V behaviour       |
| `hv_vapic`           | Virtual APIC access via MSRs              | Windows expects this on Hyper-V   |
| `hv_spinlocks`       | Paravirtual spinlock handling             | Performance + simulation          |
| `hv_synic`           | Synthetic interrupt controller            | Hard to distinguish from Hyper-V  |
| `hv_stimer`          | Synthetic timers                          | Needed by Windows 10+             |
| `hv_time`            | Hyper-V time reference (reference TSC page)| Masks clock source detection     |
| `hv_reset`           | Paravirtual reset                         | Windows uses this                 |
| `hv_vpindex`         | Virtual processor index MSR               | Hyper-V uses this                 |
| `hv_frequencies`     | Reports TSC/APIC/bus frequencies via Hyper-V MSRs | Avoids raw CPUID for freq |
| `hv_reenlightenment` | Required for Hyper-V migration scenarios  |                                    |
| `hv_tlbflush`        | Paravirtual TLB flush                     | Performance                        |
| `hv_ipi`             | Paravirtual IPI send                      | Performance                        |

The flag `-hypervisor` removes ECX bit 31 (hypervisor bit). The flag
`kvm=off` removes the KVM signature leaf entirely (0x40000000 → no longer
returns "KVMKVMKVM"). **These two flags together are the most important
single countermeasure.**

### 3.3 Driver-Level Hiding

For deep anti-cheat engines (Vanguard, EAC) that do kernel-level checks,
more aggressive driver-level hiding is needed:

1. **Unload virtio drivers** — If using emulated/passthrough devices,
   unload or prevent loading of all virtio drivers (`vioscsi`, `viostor`,
   `netkvm`, `balloon`, `viorng`, `vioser`, `pvpanic`).

2. **Driver file hiding** — rename or delete driver `.sys` files from
   `C:\Windows\System32\drivers\` (after switching to real hardware).

3. **Bypass the HAL (Hardware Abstraction Layer) check** — Windows HAL
   (`hal.dll`) detects a VM at boot and sets `HKLM\SYSTEM\CurrentControlSet\Enum\ACPI_HAL\...`.
   Switching from ACPI HAL to a different HAL (e.g. MPS) is not recommended
   but was historically used.

4. **Custom kernel driver hooks** — Very advanced: write a kernel driver
   that hooks `NtQuerySystemInformation` to filter out VM artefacts from
   the returned data.

### 3.4 Power Management Configuration

Windows 10/11 expects modern power management:

```xml
<powermanagement>
  <suspend-to-mem enabled='no'/>
  <suspend-to-disk enabled='no'/>
</powermanagement>
```

Ensure ACPI power states are properly configured. Modern desktop hardware
supports S3 sleep; a VM that advertises no ACPI sleep states can look
suspicious.

---

## 4. Tools and Projects

### 4.1 HvDeceptor (Hyper-V Deceptor)

- **GitHub:** Various community forks (search "HvDeceptor")
- **Purpose:** A Windows driver that intercepts and modifies CPUID/MSR
  queries to hide VM presence.
- **Mechanism:** Loads as a driver early in the boot process and hooks
  `KeQueryActiveProcessors`, CPUID instructions, and MSR reads.
- **Status:** Cat-and-mouse with anti-cheat engines; requires updates.

### 4.2 kvm-knock

- **GitHub:** Various VFIO community repos
- **Purpose:** A Linux kernel module or systemd service that applies KVM
  hiding parameters at runtime.
- **Key features:**
  - Sets `ignore_msrs=1` dynamically
  - Sets CPU-specific workarounds
  - Applies KVM module reload sequences to toggle hiding
- **Status:** Scriptable; often used in libvirt hooks.

### 4.3 Libvirt Hooks

Libvirt's hook system (placed in `/etc/libvirt/hooks/`) can execute scripts
at VM lifecycle events.  Common hooks:

```bash
#!/bin/bash
# /etc/libvirt/hooks/qemu — called on qemu domain start/stop

case "$2" in
  prepare)
    # Bind VFIO devices, set CPU governor, etc.
    echo 0 > /sys/module/kvm/parameters/ignore_msrs
    echo 1 > /sys/module/kvm_intel/parameters/ignore_msrs
    ;;
  release)
    # Clean up after VM stops
    ;;
esac
```

**Hook points:** `prepare`, `start`, `started`, `stopped`, `release`,
`migrate`, `attach`, `detach`.

### 4.4 Anti-Anti-VM Projects

| Project          | Description                                      |
|------------------|--------------------------------------------------|
| **Gaming-VM-Bypass** | Collection of scripts and registry tweaks for VFIO gaming |
| **Anti-VM-Cheat** by dipcore | (Note: repo may no longer be available) Tool for patching common VM artefacts |
| **VirtDetect**    | A detection tool used by anti-cheat researchers to find VM traces |
| **Al-Khaser**     | Open-source suite of VM detection tests (can be used to verify your hiding effectiveness) |
| **pafish**        | Pafish (Paranoid Fish) — tests common VM artefacts from a userland perspective |
| **VMDE**          | VM Detection and Evasion framework               |

### 4.5 pafish & Al-Khaser

Use these to **audit** your VM after applying countermeasures:

```bash
# Clone pafish
git clone https://github.com/lordqor/pafish
# Compile and run in the Windows guest

# Al-Khaser
git clone https://github.com/LordNoteworthy/al-khaser
# Compile and run in the Windows guest
```

Both check: CPUID bits, DMI/SMBIOS strings, MAC OUIs, disk model strings,
registry artefacts, timing differences, debugger presence, and many other
environment markers.

---

## 5. Trade-Offs

### 5.1 Performance vs Detection Risk

| Configuration            | Performance | Detection Risk | Maintainability |
|--------------------------|-------------|----------------|-----------------|
| Host-passthrough + all virtio | Excellent | Very high | Low             |
| Custom CPU + emulated devices  | Moderate | Medium | Moderate        |
| VFIO passthrough GPU only     | Excellent | Low | High            |
| Full VFIO (GPU + NVMe + USB) | Excellent | Very low | Very high       |
| Hyper-V enlightenments + hidden | Very good | Low | Moderate        |

### 5.2 What Can Be Hidden Effectively

| Vector                | Difficulty | Confidence |
|-----------------------|------------|------------|
| CPUID hypervisor bit  | Easy       | Very high  |
| KVM CPUID signature   | Easy       | Very high  |
| SMBIOS/DMI strings    | Easy       | High       |
| ACPI table IDs        | Moderate   | High       |
| MAC OUI               | Easy       | High       |
| Disk model strings    | Easy       | High       |
| Virtio PCI devices    | Moderate   | High (if removed completely) |
| Registry artefacts    | Moderate   | High       |
| Hyper-V MSR traces    | Moderate   | Moderate   |
| RDTSC timing          | Hard       | Low–Moderate |
| Kernel-mode hooks     | Very hard  | Low        |

### 5.3 What Cannot Be Hidden

The following are **extremely difficult to fully hide**:

1. **RDTSCP instructions** — even with TSC scaling, the guest-to-host VM
   exit penalty for CPUID + RDTSC cannot be eliminated. Anti-cheat engines
   measure instruction latency and compare against bare-metal profiles.

2. **Memory access latency** — L1/L2/L3 cache and main memory access
   patterns differ between native and 2nd-level paging (EPT/NPT).

3. **Hardware performance counters** — if the anti-cheat has kernel-level
   access, it can read PMU counters that reveal VM-exit rates.

4. **Scheduling irregularities** — guest vCPU co-scheduling and
   pre-emption cause timing jitter that differs from native execution.

5. **Guest physical memory layout** — the guest physical address space
   layout can reveal the presence of the hypervisor's memory management
   structures (e.g. Intel EPT violations, AMD NPT table walks).

6. **Hyper-V synth devices** — if Hyper-V enlightenments are used, the
   synthetic devices (SynIC, SynthTimer) are visible in the guest ACPI
   namespace as `MSHV` devices.

### 5.4 Maintainability

**High-maintenance items:**
- Custom CPUID profiles (need updating when anti-cheat engines change
  detection heuristics)
- Driver-level hiding (may break with Windows updates)
- SMBIOS/ACPI table patching (must be redone after VM template changes)

**Low-maintenance items:**
- MAC OUI selection (set once)
- Device selection (remove virtio, pick emulated NIC — static)
- Hyper-V enlightenments (set once, benefit both performance and hiding)

---

## 6. References

### Kernel / Hypervisor Documentation

1. **KVM CPUID Bits** — <https://www.kernel.org/doc/html/latest/virt/kvm/x86/cpuid.html>
2. **KVM MSRs** — <https://www.kernel.org/doc/html/latest/virt/kvm/x86/msr.html>
3. **KVM API Documentation** — <https://www.kernel.org/doc/html/latest/virt/kvm/api.html>
4. **Intel SDM** — CPUID instruction, VMX architecture, APIC virtualization
5. **AMD APM** — SVM (Secure Virtual Machine) specification

### QEMU / Libvirt References

6. **QEMU Man Page** — <https://qemu-project.gitlab.io/qemu/system/qemu-manpage.html>
7. **libvirt Domain XML Format** — <https://libvirt.org/formatdomain.html>
8. **libvirt SMBIOS System Information** — <https://libvirt.org/formatdomain.html#smbios-system-information>
9. **Arch Wiki: PCI Passthrough via OVMF** — <https://wiki.archlinux.org/title/PCI_passthrough_via_OVMF>

### Community Resources

10. **r/VFIO Wiki** — <https://www.reddit.com/r/VFIO/wiki/index>
11. **LookingGlass Project** — <https://github.com/gnif/LookingGlass>
12. **pafish** (VM detection tester) — <https://github.com/lordqor/pafish>
13. **Al-Khaser** (anti-VM detection suite) — <https://github.com/LordNoteworthy/al-khaser>

### Anti-Cheat / Malware Research

14. **Al-Khaser VM detection methods** — CPUID, TSC, MAC, SMBIOS checks
    <https://github.com/LordNoteworthy/al-khaser/tree/master/al-khaser/Tricks/VM>

---

> **Disclaimer:** This document is for research and educational purposes.
> Bypassing anti-cheat mechanisms may violate the Terms of Service of the
> corresponding games. The techniques described are intended for
> legitimate use cases such as VFIO gaming on single-GPU setups, running
> Windows-only software in a VM, and understanding how anti-cheat systems
> operate.
