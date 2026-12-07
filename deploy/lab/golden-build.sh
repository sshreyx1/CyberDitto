#!/bin/sh
# Builds the CyberDitto golden Windows image from a user-obtained evaluation
# ISO, fully unattended, inside the lab container (docs/lab.md).
#
#   golden-build [ISO]        default ISO: /lab/iso/win11-ltsc-eval.iso
#
# Output (all under the /lab volume, none of it ever leaves the host):
#   /lab/golden/base.qcow2      installed, provisioned, powered-off Windows
#   /lab/golden/vars.qcow2      UEFI variable store (Secure Boot keys enrolled)
#   /lab/golden/tpm/            swtpm state the twins start from
#   /lab/secrets/admin-password random local admin password (0600)
#   /lab/golden/screen.png      latest screenshot, for watching progress
#
# The VM has no network route at all during the build: user-mode networking
# with restrict=on and nothing forwarded.
set -eu

ISO=${1:-/lab/iso/win11-ltsc-eval.iso}
G=/lab/golden
S=/lab/secrets
UNATTEND=/opt/cyberditto/unattend
CODE=/usr/share/OVMF/OVMF_CODE_4M.secboot.fd
VARS_TEMPLATE=/usr/share/OVMF/OVMF_VARS_4M.ms.fd
TIMEOUT_SECS=${GOLDEN_TIMEOUT_SECS:-10800}

[ -c /dev/kvm ] || { echo "golden-build: /dev/kvm missing (run the container with --device /dev/kvm)" >&2; exit 2; }
[ -f "$ISO" ] || { echo "golden-build: ISO not found: $ISO" >&2; exit 2; }
if [ -f "$G/base.qcow2" ] && [ -f "$G/.complete" ]; then
	echo "golden-build: $G/base.qcow2 already complete; delete $G to rebuild"; exit 0
fi

rm -rf "$G"; mkdir -p "$G/tpm" "$G/work/config" "$S"; chmod 700 "$S"

if [ ! -s "$S/admin-password" ]; then
	# 20 chars from an unambiguous alphabet, plus a fixed class mix so it
	# always satisfies Windows' complexity policy.
	pw=$(tr -dc 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789' </dev/urandom | head -c 20)
	umask 077; printf '%s!9aA' "$pw" >"$S/admin-password"
fi
pw=$(cat "$S/admin-password")

cp -r "$UNATTEND/cyberditto" "$G/work/config/"
sed "s|__ADMIN_PASSWORD__|$pw|g" "$UNATTEND/autounattend.xml" >"$G/work/config/autounattend.xml"
xorriso -as mkisofs -quiet -J -R -V CDCONFIG -o "$G/work/config.iso" "$G/work/config"
rm -rf "$G/work/config"   # the rendered answer file holds the password

qemu-img create -q -f qcow2 "$G/base.qcow2" 64G
qemu-img convert -q -f raw -O qcow2 "$VARS_TEMPLATE" "$G/vars.qcow2"

swtpm socket --tpm2 --tpmstate dir="$G/tpm" --ctrl type=unixio,path="$G/work/swtpm.sock" --daemon
sleep 1

qemu-system-x86_64 \
	-name cyberditto-golden -machine q35,smm=on,accel=kvm -cpu host -smp 2 -m 4096 \
	-global ICH9-LPC.disable_s3=1 -global driver=cfi.pflash01,property=secure,value=on \
	-drive if=pflash,format=raw,unit=0,readonly=on,file="$CODE" \
	-drive if=pflash,format=qcow2,unit=1,file="$G/vars.qcow2" \
	-chardev socket,id=chrtpm,path="$G/work/swtpm.sock" -tpmdev emulator,id=tpm0,chardev=chrtpm -device tpm-tis,tpmdev=tpm0 \
	-device ahci,id=ahci \
	-drive if=none,id=os,format=qcow2,file="$G/base.qcow2",discard=unmap,detect-zeroes=unmap -device ide-hd,bus=ahci.0,drive=os,bootindex=1 \
	-drive if=none,id=inst,media=cdrom,readonly=on,file="$ISO" -device ide-cd,bus=ahci.1,drive=inst,bootindex=0 \
	-drive if=none,id=cfg,media=cdrom,readonly=on,file="$G/work/config.iso" -device ide-cd,bus=ahci.2,drive=cfg \
	-netdev user,id=n0,restrict=on -device e1000e,netdev=n0 \
	-display none -vga std -qmp unix:"$G/work/qmp.sock",server=on,wait=off \
	-daemonize -pidfile "$G/work/qemu.pid"

qmp() { printf '{"execute":"qmp_capabilities"}%s' "$1" | socat -t2 - UNIX-CONNECT:"$G/work/qmp.sock" >/dev/null 2>&1 || true; }

# UEFI CD boot waits for "press any key"; tap Enter for the first 25 s only
# (later reboots must fall through to the installed disk).
i=0; while [ $i -lt 25 ]; do qmp '{"execute":"send-key","arguments":{"keys":[{"type":"qcode","data":"ret"}]}}'; sleep 1; i=$((i+1)); done

pid=$(cat "$G/work/qemu.pid"); start=$(date +%s)
echo "golden-build: Windows setup running (pid $pid); progress screenshot at $G/screen.png"
while kill -0 "$pid" 2>/dev/null; do
	qmp "{\"execute\":\"screendump\",\"arguments\":{\"filename\":\"$G/screen.png\",\"format\":\"png\"}}"
	if [ $(( $(date +%s) - start )) -gt "$TIMEOUT_SECS" ]; then
		echo "golden-build: timed out after ${TIMEOUT_SECS}s" >&2; kill "$pid"; exit 1
	fi
	sleep 30
done

[ -f "$G/tpm/tpm2-00.permall" ] || echo "golden-build: warning: no TPM state written" >&2
rm -rf "$G/work"
touch "$G/.complete"
echo "golden-build: done in $(( ($(date +%s) - start) / 60 )) min: $(qemu-img info "$G/base.qcow2" | grep 'disk size')"
