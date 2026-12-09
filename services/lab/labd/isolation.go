package labd

import "strconv"

// netdevArg is the twin's only network: user-mode, restrict=on (no route
// to anything), with exactly one forwarded address that runs socat to this
// twin's own gateway socket. This string is what VerifyIsolation inspects.
func netdevArg(sock string) string {
	return "user,id=n0,restrict=on,guestfwd=tcp:10.0.2.100:443-cmd:socat STDIO UNIX-CONNECT:" + sock
}

// QEMUArgs is the full VM definition. Exported for the isolation test.
func QEMUArgs(name, ovmfCode, disk, vars, tpmSock, guestISO, qmpSock, netArg string) []string {
	return []string{
		"-name", "twin-" + name, "-machine", "q35,smm=on,accel=kvm", "-cpu", "host", "-smp", "2", "-m", "4096",
		"-global", "ICH9-LPC.disable_s3=1", "-global", "driver=cfi.pflash01,property=secure,value=on",
		"-drive", "if=pflash,format=raw,unit=0,readonly=on,file=" + ovmfCode,
		"-drive", "if=pflash,format=qcow2,unit=1,file=" + vars,
		"-chardev", "socket,id=chrtpm,path=" + tpmSock, "-tpmdev", "emulator,id=tpm0,chardev=chrtpm", "-device", "tpm-tis,tpmdev=tpm0",
		"-device", "ahci,id=ahci",
		"-drive", "if=none,id=os,format=qcow2,file=" + disk + ",discard=unmap,detect-zeroes=unmap", "-device", "ide-hd,bus=ahci.0,drive=os,bootindex=0",
		"-drive", "if=none,id=guest,media=cdrom,readonly=on,file=" + guestISO, "-device", "ide-cd,bus=ahci.1,drive=guest",
		"-netdev", netArg, "-device", "e1000e,netdev=n0",
		"-display", "none", "-vga", "std", "-usb", "-device", "usb-tablet",
		"-qmp", "unix:" + qmpSock + ",server=on,wait=off",
		"-no-user-config", "-nodefaults",
		// seccomp: the guest runs hostile code by design, so QEMU may not
		// use obsolete syscalls or change resource controls. Spawning and
		// elevateprivileges stay allowed: the guestfwd above runs socat in a
		// child that calls setsid(), which elevateprivileges=deny blocks
		// (the agent then never connects). Privilege gain is ruled out by
		// the container instead: no capabilities, no-new-privileges.
		"-sandbox", "on,obsolete=deny,resourcecontrol=deny",
	}
}

// Isolation is labd's half of the isolation check: the VM it launched has
// exactly the restricted network it was meant to have. The other half is
// the in-guest egress probe, a signed job sent by the control plane.
type Isolation struct {
	Verified bool   `json:"verified"`
	Detail   string `json:"detail"`
}

// CheckNetArgs verifies a QEMU argument vector has exactly one network
// backend, it is user-mode with restrict=on, and its only forward is this
// twin's gateway socket. Any other -netdev/-nic/-net is a failure.
func CheckNetArgs(args []string, sock string) Isolation {
	var netdevs []string
	for i, a := range args {
		switch a {
		case "-nic", "-net":
			return Isolation{Verified: false, Detail: "VM has an extra network option " + a}
		case "-netdev":
			if i+1 < len(args) {
				netdevs = append(netdevs, args[i+1])
			}
		}
	}
	if len(netdevs) != 1 {
		return Isolation{Verified: false, Detail: "VM must have exactly one network backend, has " + strconv.Itoa(len(netdevs))}
	}
	if netdevs[0] != netdevArg(sock) {
		return Isolation{Verified: false, Detail: "VM network backend is not the restricted lab network: " + netdevs[0]}
	}
	return Isolation{Verified: true, Detail: "QEMU user-mode network with restrict=on; the only forward is this twin's agent gateway socket"}
}
