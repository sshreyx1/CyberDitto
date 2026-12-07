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
  { id: "TA0005", shortname: "defense-evasion", name: "Defense Evasion" },
  { id: "TA0006", shortname: "credential-access", name: "Credential Access" },
  { id: "TA0007", shortname: "discovery", name: "Discovery" },
  { id: "TA0008", shortname: "lateral-movement", name: "Lateral Movement" },
  { id: "TA0009", shortname: "collection", name: "Collection" },
  { id: "TA0011", shortname: "command-and-control", name: "Command and Control" },
  { id: "TA0010", shortname: "exfiltration", name: "Exfiltration" },
  { id: "TA0040", shortname: "impact", name: "Impact" },
];

export const UNMAPPED_TACTIC: Tactic = { id: "", shortname: "unmapped", name: "Unmapped" };

/** Parent technique → name and tactic shortnames. Sub-techniques inherit. */
const PARENTS: Record<string, { name: string; tactics: string[] }> = {
  T1003: { name: "OS Credential Dumping", tactics: ["credential-access"] },
  T1005: { name: "Data from Local System", tactics: ["collection"] },
  T1014: { name: "Rootkit", tactics: ["defense-evasion"] },
  T1016: { name: "System Network Configuration Discovery", tactics: ["discovery"] },
  T1021: { name: "Remote Services", tactics: ["lateral-movement"] },
  T1040: { name: "Network Sniffing", tactics: ["credential-access", "discovery"] },
  T1046: { name: "Network Service Discovery", tactics: ["discovery"] },
  T1053: { name: "Scheduled Task/Job", tactics: ["execution", "persistence", "privilege-escalation"] },
  T1057: { name: "Process Discovery", tactics: ["discovery"] },
  T1059: { name: "Command and Scripting Interpreter", tactics: ["execution"] },
  T1068: { name: "Exploitation for Privilege Escalation", tactics: ["privilege-escalation"] },
  T1069: { name: "Permission Groups Discovery", tactics: ["discovery"] },
  T1070: { name: "Indicator Removal", tactics: ["defense-evasion"] },
  T1078: { name: "Valid Accounts", tactics: ["initial-access", "persistence", "privilege-escalation", "defense-evasion"] },
  T1082: { name: "System Information Discovery", tactics: ["discovery"] },
  T1087: { name: "Account Discovery", tactics: ["discovery"] },
  T1091: { name: "Replication Through Removable Media", tactics: ["initial-access", "lateral-movement"] },
  T1110: { name: "Brute Force", tactics: ["credential-access"] },
  T1112: { name: "Modify Registry", tactics: ["defense-evasion"] },
  T1133: { name: "External Remote Services", tactics: ["initial-access", "persistence"] },
  T1136: { name: "Create Account", tactics: ["persistence"] },
  T1203: { name: "Exploitation for Client Execution", tactics: ["execution"] },
  T1204: { name: "User Execution", tactics: ["execution"] },
  T1210: { name: "Exploitation of Remote Services", tactics: ["lateral-movement"] },
  T1218: { name: "System Binary Proxy Execution", tactics: ["defense-evasion"] },
  T1485: { name: "Data Destruction", tactics: ["impact"] },
  T1486: { name: "Data Encrypted for Impact", tactics: ["impact"] },
  T1490: { name: "Inhibit System Recovery", tactics: ["impact"] },
  T1491: { name: "Defacement", tactics: ["impact"] },
  T1495: { name: "Firmware Corruption", tactics: ["impact"] },
  T1498: { name: "Network Denial of Service", tactics: ["impact"] },
  T1499: { name: "Endpoint Denial of Service", tactics: ["impact"] },
  T1529: { name: "System Shutdown/Reboot", tactics: ["impact"] },
  T1542: { name: "Pre-OS Boot", tactics: ["persistence", "defense-evasion"] },
  T1543: { name: "Create or Modify System Process", tactics: ["persistence", "privilege-escalation"] },
  T1547: { name: "Boot or Logon Autostart Execution", tactics: ["persistence", "privilege-escalation"] },
  T1548: { name: "Abuse Elevation Control Mechanism", tactics: ["privilege-escalation", "defense-evasion"] },
  T1550: { name: "Use Alternate Authentication Material", tactics: ["defense-evasion", "lateral-movement"] },
  T1557: { name: "Adversary-in-the-Middle", tactics: ["credential-access", "collection"] },
  T1561: { name: "Disk Wipe", tactics: ["impact"] },
  T1562: { name: "Impair Defenses", tactics: ["defense-evasion"] },
};

const SUB_NAMES: Record<string, string> = {
  "T1003.001": "LSASS Memory",
  "T1003.002": "Security Account Manager",
  "T1021.001": "Remote Desktop Protocol",
  "T1021.002": "SMB/Windows Admin Shares",
  "T1021.006": "Windows Remote Management",
  "T1053.005": "Scheduled Task",
  "T1059.001": "PowerShell",
  "T1069.001": "Local Groups",
  "T1070.001": "Clear Windows Event Logs",
  "T1070.004": "File Deletion",
  "T1078.001": "Default Accounts",
  "T1078.003": "Local Accounts",
  "T1087.001": "Local Account",
  "T1110.002": "Password Cracking",
  "T1136.001": "Local Account",
  "T1204.002": "Malicious File",
  "T1218.011": "Rundll32",
  "T1542.003": "Bootkit",
  "T1543.003": "Windows Service",
  "T1547.001": "Registry Run Keys / Startup Folder",
  "T1548.002": "Bypass User Account Control",
  "T1550.002": "Pass the Hash",
  "T1557.001": "LLMNR/NBT-NS Poisoning and SMB Relay",
  "T1561.001": "Disk Content Wipe",
  "T1562.001": "Disable or Modify Tools",
  "T1562.004": "Disable or Modify System Firewall",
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
