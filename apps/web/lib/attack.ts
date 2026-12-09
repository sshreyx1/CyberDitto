// MITRE ATT&CK Enterprise reference data used to lay out the heatmap:
// tactic order, and which tactic(s) each technique the product can mention
// belongs to. This is static reference taxonomy, not results — every
// outcome on the heatmap comes from the API.
//
// Source: MITRE ATT&CK® Enterprise matrix (https://attack.mitre.org/),
// © The MITRE Corporation, used under its terms of use. Only IDs, tactic
// membership and names are reproduced. A technique not listed here still
// shows, in an "Unmapped" column, rather than being dropped.

export interface Tactic {
  id: string;
  shortname: string;
  name: string;
}

export const TACTICS: Tactic[] = [
  { id: "TA0043", shortname: "reconnaissance", name: "Reconnaissance" },
  { id: "TA0042", shortname: "resource-development", name: "Resource Development" },
  { id: "TA0001", shortname: "initial-access", name: "Initial Access" },
  { id: "TA0002", shortname: "execution", name: "Execution" },
  { id: "TA0003", shortname: "persistence", name: "Persistence" },
  { id: "TA0004", shortname: "privilege-escalation", name: "Privilege Escalation" },
  // ATT&CK split Defense Evasion: Stealth keeps TA0005, Defense
  // Impairment is new. Labels follow the version the catalog is pinned to.
  { id: "TA0005", shortname: "stealth", name: "Stealth" },
  { id: "", shortname: "defense-impairment", name: "Defense Impairment" },
  { id: "TA0006", shortname: "credential-access", name: "Credential Access" },
  { id: "TA0007", shortname: "discovery", name: "Discovery" },
  { id: "TA0008", shortname: "lateral-movement", name: "Lateral Movement" },
  { id: "TA0009", shortname: "collection", name: "Collection" },
  { id: "TA0011", shortname: "command-and-control", name: "Command and Control" },
  { id: "TA0010", shortname: "exfiltration", name: "Exfiltration" },
  { id: "TA0040", shortname: "impact", name: "Impact" },
];

export const UNMAPPED_TACTIC: Tactic = { id: "", shortname: "unmapped", name: "Unmapped" };

/**
 * Parent technique → name and tactic shortnames; sub-techniques inherit.
 * Generated from MITRE's own tactic assignments (kill_chain_phases) in the
 * Atomic Red Team index at the commit the attack catalog is pinned to, so
 * every technique the catalog can run sits in its ATT&CK tactic(s).
 */
const PARENTS: Record<string, { name: string; tactics: string[] }> = {
  T1003: { name: "OS Credential Dumping", tactics: ["credential-access"] },
  T1005: { name: "Data from Local System", tactics: ["collection"] },
  T1006: { name: "Direct Volume Access", tactics: ["stealth"] },
  T1007: { name: "System Service Discovery", tactics: ["discovery"] },
  T1012: { name: "Query Registry", tactics: ["discovery"] },
  T1014: { name: "Rootkit", tactics: ["stealth"] },
  T1016: { name: "System Network Configuration Discovery", tactics: ["discovery"] },
  T1018: { name: "Remote System Discovery", tactics: ["discovery"] },
  T1021: { name: "Remote Services", tactics: ["lateral-movement"] },
  T1025: { name: "Data from Removable Media", tactics: ["collection"] },
  T1027: { name: "Obfuscated Files or Information", tactics: ["stealth"] },
  T1033: { name: "System Owner/User Discovery", tactics: ["discovery"] },
  T1036: { name: "Masquerading", tactics: ["stealth"] },
  T1037: { name: "Boot or Logon Initialization Scripts", tactics: ["persistence", "privilege-escalation"] },
  T1040: { name: "Network Sniffing", tactics: ["credential-access", "discovery"] },
  T1046: { name: "Network Service Discovery", tactics: ["discovery"] },
  T1047: { name: "Windows Management Instrumentation", tactics: ["execution"] },
  T1049: { name: "System Network Connections Discovery", tactics: ["discovery"] },
  T1053: { name: "Scheduled Task/Job", tactics: ["execution", "persistence", "privilege-escalation"] },
  T1056: { name: "Input Capture", tactics: ["credential-access", "collection"] },
  T1057: { name: "Process Discovery", tactics: ["discovery"] },
  T1059: { name: "Command and Scripting Interpreter", tactics: ["execution"] },
  T1068: { name: "Exploitation for Privilege Escalation", tactics: ["privilege-escalation"] },
  T1069: { name: "Permission Groups Discovery", tactics: ["discovery"] },
  T1070: { name: "Indicator Removal", tactics: ["stealth"] },
  T1078: { name: "Valid Accounts", tactics: ["initial-access", "persistence", "privilege-escalation", "stealth"] },
  T1082: { name: "System Information Discovery", tactics: ["discovery"] },
  T1083: { name: "File and Directory Discovery", tactics: ["discovery"] },
  T1087: { name: "Account Discovery", tactics: ["discovery"] },
  T1091: { name: "Replication Through Removable Media", tactics: ["initial-access", "lateral-movement"] },
  T1098: { name: "Account Manipulation", tactics: ["persistence", "privilege-escalation"] },
  T1110: { name: "Brute Force", tactics: ["credential-access"] },
  T1112: { name: "Modify Registry", tactics: ["persistence", "defense-impairment"] },
  T1113: { name: "Screen Capture", tactics: ["collection"] },
  T1115: { name: "Clipboard Data", tactics: ["collection"] },
  T1119: { name: "Automated Collection", tactics: ["collection"] },
  T1120: { name: "Peripheral Device Discovery", tactics: ["discovery"] },
  T1123: { name: "Audio Capture", tactics: ["collection"] },
  T1124: { name: "System Time Discovery", tactics: ["discovery"] },
  T1125: { name: "Video Capture", tactics: ["collection"] },
  T1133: { name: "External Remote Services", tactics: ["initial-access", "persistence"] },
  T1135: { name: "Network Share Discovery", tactics: ["discovery"] },
  T1136: { name: "Create Account", tactics: ["persistence"] },
  T1137: { name: "Office Application Startup", tactics: ["persistence"] },
  T1140: { name: "Deobfuscate/Decode Files or Information", tactics: ["stealth"] },
  T1201: { name: "Password Policy Discovery", tactics: ["discovery"] },
  T1202: { name: "Indirect Command Execution", tactics: ["stealth"] },
  T1203: { name: "Exploitation for Client Execution", tactics: ["execution"] },
  T1204: { name: "User Execution", tactics: ["execution"] },
  T1205: { name: "Traffic Signaling", tactics: ["persistence", "stealth", "command-and-control"] },
  T1210: { name: "Exploitation of Remote Services", tactics: ["lateral-movement"] },
  T1216: { name: "System Script Proxy Execution", tactics: ["stealth"] },
  T1217: { name: "Browser Information Discovery", tactics: ["discovery"] },
  T1218: { name: "System Binary Proxy Execution", tactics: ["stealth"] },
  T1222: { name: "File and Directory Permissions Modification", tactics: ["defense-impairment"] },
  T1484: { name: "Domain or Tenant Policy Modification", tactics: ["privilege-escalation", "defense-impairment"] },
  T1485: { name: "Data Destruction", tactics: ["impact"] },
  T1486: { name: "Data Encrypted for Impact", tactics: ["impact"] },
  T1490: { name: "Inhibit System Recovery", tactics: ["impact"] },
  T1491: { name: "Defacement", tactics: ["impact"] },
  T1495: { name: "Firmware Corruption", tactics: ["impact"] },
  T1497: { name: "Virtualization/Sandbox Evasion", tactics: ["stealth", "discovery"] },
  T1498: { name: "Network Denial of Service", tactics: ["impact"] },
  T1499: { name: "Endpoint Denial of Service", tactics: ["impact"] },
  T1505: { name: "Server Software Component", tactics: ["persistence"] },
  T1518: { name: "Software Discovery", tactics: ["discovery"] },
  T1529: { name: "System Shutdown/Reboot", tactics: ["impact"] },
  T1542: { name: "Pre-OS Boot", tactics: ["persistence", "stealth"] },
  T1543: { name: "Create or Modify System Process", tactics: ["persistence", "privilege-escalation"] },
  T1546: { name: "Event Triggered Execution", tactics: ["persistence", "privilege-escalation"] },
  T1547: { name: "Boot or Logon Autostart Execution", tactics: ["persistence", "privilege-escalation"] },
  T1548: { name: "Abuse Elevation Control Mechanism", tactics: ["privilege-escalation"] },
  T1550: { name: "Use Alternate Authentication Material", tactics: ["lateral-movement"] },
  T1552: { name: "Unsecured Credentials", tactics: ["credential-access"] },
  T1555: { name: "Credentials from Password Stores", tactics: ["credential-access"] },
  T1557: { name: "Adversary-in-the-Middle", tactics: ["credential-access", "collection"] },
  T1559: { name: "Inter-Process Communication", tactics: ["execution"] },
  T1560: { name: "Archive Collected Data", tactics: ["collection"] },
  T1561: { name: "Disk Wipe", tactics: ["impact"] },
  T1562: { name: "Impair Defenses", tactics: ["stealth"] },
  T1564: { name: "Hide Artifacts", tactics: ["stealth"] },
  T1569: { name: "System Services", tactics: ["execution"] },
  T1574: { name: "Hijack Execution Flow", tactics: ["execution", "stealth"] },
  T1592: { name: "Gather Victim Host Information", tactics: ["reconnaissance"] },
  T1614: { name: "System Location Discovery", tactics: ["discovery"] },
  T1615: { name: "Group Policy Discovery", tactics: ["discovery"] },
  T1622: { name: "Debugger Evasion", tactics: ["stealth", "discovery"] },
  T1649: { name: "Steal or Forge Authentication Certificates", tactics: ["credential-access"] },
  T1652: { name: "Device Driver Discovery", tactics: ["discovery"] },
  T1653: { name: "Power Settings", tactics: ["persistence"] },
  T1654: { name: "Log Enumeration", tactics: ["discovery"] },
  T1680: { name: "Local Storage Discovery", tactics: ["discovery"] },
  T1685: { name: "Disable or Modify Tools", tactics: ["defense-impairment"] },
  T1686: { name: "Disable or Modify System Firewall", tactics: ["defense-impairment"] },
  T1690: { name: "Prevent Command History Logging", tactics: ["defense-impairment"] },
};

const SUB_NAMES: Record<string, string> = {
  "T1003.001": "OS Credential Dumping: LSASS Memory",
  "T1003.002": "OS Credential Dumping: Security Account Manager",
  "T1003.003": "OS Credential Dumping: NTDS",
  "T1003.005": "OS Credential Dumping: Cached Domain Credentials",
  "T1016.002": "System Network Configuration Discovery: Wi-Fi Discovery",
  "T1021.001": "Remote Services: Remote Desktop Protocol",
  "T1021.002": "SMB/Windows Admin Shares",
  "T1021.006": "Windows Remote Management",
  "T1027.009": "Obfuscated Files or Information: Embedded Payloads",
  "T1027.013": "Obfuscated Files or Information: Encrypted/Encoded File",
  "T1027.018": "Obfuscated Files or Information: Invisible Unicode",
  "T1036.002": "Masquerading: Right-to-Left Override",
  "T1036.003": "Masquerading: Rename Legitimate Utilities",
  "T1036.004": "Masquerading: Masquerade Task or Service",
  "T1036.005": "Masquerading: Match Legitimate Resource Name or Location",
  "T1037.001": "Boot or Logon Initialization Scripts: Logon Script (Windows)",
  "T1053.002": "Scheduled Task/Job: At",
  "T1053.005": "Scheduled Task/Job: Scheduled Task",
  "T1056.002": "Input Capture: GUI Input Capture",
  "T1059.001": "Command and Scripting Interpreter: PowerShell",
  "T1059.003": "Command and Scripting Interpreter: Windows Command Shell",
  "T1069.001": "Permission Groups Discovery: Local Groups",
  "T1069.002": "Permission Groups Discovery: Domain Groups",
  "T1070.001": "Clear Windows Event Logs",
  "T1070.003": "Indicator Removal: Clear Command History",
  "T1070.004": "Indicator Removal: File Deletion",
  "T1070.005": "Indicator Removal: Network Share Connection Removal",
  "T1070.006": "Indicator Removal: Timestomp",
  "T1070.008": "Indicator Removal: Clear Mailbox Data",
  "T1078.001": "Valid Accounts: Default Accounts",
  "T1078.003": "Valid Accounts: Local Accounts",
  "T1087.001": "Account Discovery: Local Account",
  "T1087.002": "Account Discovery: Domain Account",
  "T1110.002": "Password Cracking",
  "T1136.001": "Create Account: Local Account",
  "T1136.002": "Create Account: Domain Account",
  "T1204.002": "Malicious File",
  "T1205.002": "Traffic Signaling: Socket Filters",
  "T1216.002": "System Script Proxy Execution: SyncAppvPublishingServer",
  "T1218.005": "System Binary Proxy Execution: Mshta",
  "T1218.011": "System Binary Proxy Execution: Rundll32",
  "T1218.013": "System Binary Proxy Execution: Mavinject",
  "T1222.001": "File and Directory Permissions Modification: Windows Permissions",
  "T1484.001": "Domain or Tenant Policy Modification: Group Policy Modification",
  "T1497.001": "Virtualization/Sandbox Evasion: System Checks",
  "T1505.005": "Server Software Component: Terminal Services DLL",
  "T1518.001": "Software Discovery: Security Software Discovery",
  "T1542.001": "Pre-OS Boot: System Firmware",
  "T1542.003": "Bootkit",
  "T1543.003": "Create or Modify System Process: Windows Service",
  "T1546.001": "Event Triggered Execution: Change Default File Association",
  "T1546.003": "Event Triggered Execution: Windows Management Instrumentation Event Subscription",
  "T1546.008": "Event Triggered Execution: Accessibility Features",
  "T1546.011": "Event Triggered Execution: Application Shimming",
  "T1546.012": "Event Triggered Execution: Image File Execution Options Injection",
  "T1546.015": "Event Triggered Execution: Component Object Model Hijacking",
  "T1547.001": "Boot or Logon Autostart Execution: Registry Run Keys / Startup Folder",
  "T1547.004": "Boot or Logon Autostart Execution: Winlogon Helper DLL",
  "T1547.005": "Boot or Logon Autostart Execution: Security Support Provider",
  "T1547.006": "Boot or Logon Autostart Execution: Kernel Modules and Extensions",
  "T1547.009": "Boot or Logon Autostart Execution: Shortcut Modification",
  "T1547.014": "Boot or Logon Autostart Execution: Active Setup",
  "T1548.002": "Abuse Elevation Control Mechanism: Bypass User Account Control",
  "T1550.002": "Pass the Hash",
  "T1552.001": "Unsecured Credentials: Credentials In Files",
  "T1552.002": "Unsecured Credentials: Credentials in Registry",
  "T1552.004": "Unsecured Credentials: Private Keys",
  "T1555.003": "Credentials from Password Stores: Credentials from Web Browsers",
  "T1555.004": "Credentials from Password Stores: Windows Credential Manager",
  "T1555.005": "Credentials from Password Stores: Password Managers",
  "T1557.001": "LLMNR/NBT-NS Poisoning and SMB Relay",
  "T1561.001": "Disk Content Wipe",
  "T1562.001": "Disable or Modify Tools",
  "T1562.004": "Disable or Modify System Firewall",
  "T1564.001": "Hide Artifacts: Hidden Files and Directories",
  "T1564.002": "Hide Artifacts: Hidden Users",
  "T1564.003": "Hide Artifacts: Hidden Window",
  "T1564.004": "Hide Artifacts: NTFS File Attributes",
  "T1569.002": "System Services: Service Execution",
  "T1574.001": "Hijack Execution Flow: DLL",
  "T1574.011": "Hijack Execution Flow: Services Registry Permissions Weakness",
  "T1592.001": "Gather Victim Host Information: Hardware",
  "T1614.001": "System Location Discovery: System Language Discovery",
  "T1685.001": "Disable or Modify Tools: Disable or Modify Windows Event Log",
  "T1685.003": "Disable or Modify Tools: Modify or Spoof Tool UI",
};

export function parentOf(techniqueId: string): string {
  return techniqueId.split(".")[0] ?? techniqueId;
}

/** Tactic shortnames for a technique; empty when it is not in the table. */
export function tacticsFor(techniqueId: string): string[] {
  return PARENTS[parentOf(techniqueId)]?.tactics ?? [];
}

/** Best available display name; `fallback` (e.g. from the catalog) wins. */
export function techniqueName(techniqueId: string, fallback?: string): string {
  if (fallback) return fallback;
  const parent = PARENTS[parentOf(techniqueId)];
  const sub = SUB_NAMES[techniqueId];
  if (parent && sub) return `${parent.name}: ${sub}`;
  return parent?.name ?? techniqueId;
}

export function attackUrl(techniqueId: string): string {
  return `https://attack.mitre.org/techniques/${techniqueId.replace(".", "/")}/`;
}
