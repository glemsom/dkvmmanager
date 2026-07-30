# Feature: Guest VM Hiding — EAC-focused anti-VM detection countermeasures

## Decisions

| # | Decision | Choice |
|---|---|---|
| 1 | HideKVM semantics | Change to emit **both** `kvm=off` and `-hypervisor` |
| 2 | SMBIOS fetching timing | At `LoadRunConfigFromRepo` (runner creation), stored in `RunConfig` |
| 3 | SMBIOS toggle location | CPU Options form, new section header "Hardware Identity" |
| 4 | Disk model override | Automatic plausible defaults in scsi-hd vendor/product fields |
| 5 | Toggle unification | Single toggle "Use host DMI" covers SMBIOS + disk model |
| 6 | ACPI approach | Step 1: SLIC table override for RSDT/FADT ; Step 2: full DSDT replacement (later) |
| 7 | SLIC table generation | Build ACPI table header bytes in Go code at runtime |

## Detection vectors prioritised

1. CPUID hypervisor bit (ECX bit 31) — **critical**, checked by everything
2. SMBIOS/DMI strings — **critical**, checked by EAC
3. Disk model strings — **high**, commonly checked
4. ACPI table identifiers — **medium**, checked by some engines (deferred DSDT)
