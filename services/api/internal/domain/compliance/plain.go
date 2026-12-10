package compliance

// Plain is a control explained for someone who isn't a security engineer:
// what is wrong, in everyday words, and what could happen because of it.
type Plain struct {
	Problem string
	Risk    string
}

// PlainLanguage returns the everyday explanation of a failed control. The
// technical Title stays the source of truth; this is for people deciding
// what to fix first.
func PlainLanguage(controlID string) (Plain, bool) {
	p, ok := plain[controlID]
	return p, ok
}

var plain = map[string]Plain{
	"CD-FW-001":    {"The firewall is switched off on at least one network type.", "Anyone on the same network can reach services on this PC directly."},
	"CD-FW-002":    {"The firewall lets unknown incoming connections in.", "A service you never meant to expose can be found and attacked from the network."},
	"CD-AV-001":    {"Microsoft Defender isn't watching files as they open.", "Malware can run without being stopped."},
	"CD-AV-002":    {"Antivirus definitions are out of date.", "Recent malware won't be recognised."},
	"CD-UAC-001":   {"User Account Control is off.", "Every program runs with full admin power, so one bad download can take over the PC."},
	"CD-UAC-002":   {"Admins aren't asked before programs get admin rights.", "Malware can silently give itself full control."},
	"CD-UAC-003":   {"Local admin accounts keep full rights when used over the network.", "One stolen local password lets an attacker hop between machines."},
	"CD-LSA-001":   {"The process that holds sign-in secrets isn't protected.", "Tools like Mimikatz can read passwords and hashes from memory."},
	"CD-LSA-002":   {"Windows stores an old, weak form of passwords.", "Stored passwords can be cracked in minutes."},
	"CD-LSA-003":   {"Old, weak network sign-in methods are still allowed.", "Captured network sign-ins can be cracked or replayed."},
	"CD-LSA-004":   {"Anyone on the network can list this PC's accounts and shares.", "Attackers get a ready-made list of usernames to try."},
	"CD-VBS-001":   {"Credential Guard isn't running.", "Sign-in secrets sit in normal memory where attackers can steal them."},
	"CD-VBS-002":   {"Memory integrity is off.", "Malicious drivers can load and hide deep inside Windows."},
	"CD-RDP-001":   {"Remote Desktop is on without checking who you are first.", "Attackers can reach the Windows login screen and attack it before signing in."},
	"CD-SMB-001":   {"The old SMBv1 file-sharing protocol is still enabled.", "This is how WannaCry spread; it has known, wormable flaws."},
	"CD-SMB-002":   {"File sharing doesn't require signed traffic.", "Someone on the network can intercept and relay sign-ins to this PC."},
	"CD-LOG-001":   {"PowerShell activity isn't being recorded.", "If an attacker uses PowerShell, there's no trail to investigate."},
	"CD-ACC-001":   {"The Guest account is enabled.", "Anyone can sign in without a password of their own."},
	"CD-ACC-002":   {"The built-in Administrator account is enabled.", "It's the first account attackers try, and it can't be locked out."},
	"CD-ACC-003":   {"An account can sign in with no password.", "Anyone with physical or network access can walk straight in."},
	"CD-ACC-004":   {"Too many accounts have admin rights.", "Each one is another way to take full control if its password leaks."},
	"CD-UPD-001":   {"Windows hasn't installed updates recently.", "Publicly known security holes stay open."},
	"CD-BOOT-001":  {"Secure Boot is off.", "Malware can load before Windows starts and hide from antivirus."},
	"CD-BOOT-002":  {"There's no active TPM security chip.", "Disk encryption and Windows Hello lose their hardware protection."},
	"CD-DISK-001":  {"The system drive isn't encrypted with BitLocker.", "A lost or stolen laptop gives away every file on it."},
	"CD-WINRM-001": {"Remote management allows weak or unencrypted sign-ins.", "Passwords can travel the network in a readable form."},
	"CD-AUTO-001":  {"USB drives and discs can run programs automatically.", "Plugging in an infected USB stick can infect the PC."},
	"CD-NET-001":   {"An old remote-access service that sends passwords in clear text is running.", "Anyone watching the network can read the password."},
	"CD-WDIG-001":  {"Windows can keep your sign-in password in memory in readable form.", "Attackers who get in can read the actual password, not just a hash."},
	"CD-LLMNR-001": {"The PC answers name lookups from anyone on the network.", "An attacker on the same Wi-Fi can trick it into sending sign-in hashes."},
	"CD-SMB-003":   {"This PC doesn't insist on signed file-sharing traffic.", "Connections to file servers can be intercepted and tampered with."},
	"CD-PSV-001":   {"The old PowerShell 2.0 is still installed.", "Attackers use it to dodge modern logging and antivirus checks."},
	"CD-PWD-001":   {"Short local passwords are allowed.", "Short passwords are guessed or cracked quickly."},
	"CD-LOCK-001":  {"Accounts don't lock after repeated wrong passwords.", "Attackers can keep guessing passwords forever."},
	"CD-AUD-001":   {"Windows doesn't record which programs start.", "After an incident you can't tell what the attacker ran."},
	"CD-ASR-001":   {"Defender doesn't block programs from reading sign-in secrets.", "Password-stealing tools can grab credentials from memory."},
	"CD-AUD-002":   {"Windows records that a program started, but not what it was told to do.", "After an incident you can't see the commands an attacker ran, such as copying the password database."},
	"CD-AV-003":    {"Parts of Defender that watch running programs and scripts are switched off.", "Attacks that never write a known-bad file to disk go unnoticed."},
	"CD-ASR-002":   {"Defender doesn't stop programs being started through WMI or PsExec.", "Attackers can launch programs in a way that hides where they came from."},
	"CD-ASR-003":   {"Defender doesn't stop WMI being used to make attacks restart by themselves.", "An attacker's command can run again and again, even after a reboot, with nothing in the usual startup places."},
	"CD-ASR-004":   {"Defender doesn't block scrambled (obfuscated) scripts.", "Malicious PowerShell disguised to dodge signatures can run."},
	"CD-ASR-005":   {"Defender doesn't stop known-vulnerable drivers being dropped onto the PC.", "An attacker with admin rights can use one to reach the core of Windows and switch off security software."},
	"CD-ASR-006":   {"Scripts are allowed to start programs they downloaded.", "A malicious script attachment can fetch and run malware."},
	"CD-ASR-007":   {"Copies of Windows' own tools can run from any folder.", "Attackers rename or copy system programs to slip past security rules."},
}
