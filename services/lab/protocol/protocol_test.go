package protocol

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const twin = "11111111-2222-3333-4444-555555555555"

func keys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func job(kind Kind, payload any) Job {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	raw, _ := json.Marshal(payload)
	if payload == nil {
		raw = nil
	}
	return Job{ID: "job-00000001", TwinID: twin, Kind: kind, IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute), Payload: raw}
}

func validTest() RunTest {
	return RunTest{RunID: "run-12345678", TestGUID: "0f8b0d39-3a5a-4b8a-9ac5-1c1a2b3c4d5e", TechniqueID: "T1003.001",
		Executor: "powershell", Command: "Write-Output hi", TimeoutSecs: 60}
}

func TestSignVerifyRoundTrip(t *testing.T) {
	pub, priv := keys(t)
	j := job(KindRunTest, validTest())
	sj, err := Sign(priv, j)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Verify(pub, twin, sj, j.IssuedAt.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodePayload[RunTest](got)
	if err != nil || p.Command != "Write-Output hi" {
		t.Fatalf("payload = %+v, %v", p, err)
	}
}

func TestVerifyRejects(t *testing.T) {
	pub, priv := keys(t)
	otherPub, otherPriv := keys(t)
	_ = otherPub
	j := job(KindPing, nil)
	sj, _ := Sign(priv, j)
	at := j.IssuedAt.Add(time.Minute)

	t.Run("signed by another key", func(t *testing.T) {
		forged, _ := Sign(otherPriv, j)
		if _, err := Verify(pub, twin, forged, at); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("body tampered after signing", func(t *testing.T) {
		evil := j
		evil.Kind = KindRunTest
		evil.Payload, _ = json.Marshal(RunTest{Command: "format c:"})
		body, _ := json.Marshal(evil)
		tampered := SignedJob{Body: base64.StdEncoding.EncodeToString(body), Signature: sj.Signature}
		if _, err := Verify(pub, twin, tampered, at); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("addressed to another twin", func(t *testing.T) {
		if _, err := Verify(pub, "99999999-2222-3333-4444-555555555555", sj, at); !errors.Is(err, ErrWrongTwin) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("expired", func(t *testing.T) {
		if _, err := Verify(pub, twin, sj, j.ExpiresAt.Add(2*time.Minute)); !errors.Is(err, ErrExpired) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("not yet valid", func(t *testing.T) {
		if _, err := Verify(pub, twin, sj, j.IssuedAt.Add(-2*time.Minute)); !errors.Is(err, ErrExpired) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("empty signature", func(t *testing.T) {
		if _, err := Verify(pub, twin, SignedJob{Body: sj.Body}, at); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestSignRefusesInvalidJobs(t *testing.T) {
	_, priv := keys(t)
	cases := map[string]Job{
		"unknown kind":        job("exec_shell", nil),
		"too long lifetime":   func() Job { j := job(KindPing, nil); j.ExpiresAt = j.IssuedAt.Add(time.Hour); return j }(),
		"bad executor":        job(KindRunTest, func() RunTest { p := validTest(); p.Executor = "bash"; return p }()),
		"unresolved input":    job(KindRunTest, func() RunTest { p := validTest(); p.Command = "echo #{target}"; return p }()),
		"timeout too long":    job(KindRunTest, func() RunTest { p := validTest(); p.TimeoutSecs = 600; return p }()),
		"bad technique":       job(KindRunTest, func() RunTest { p := validTest(); p.TechniqueID = "X"; return p }()),
		"registry outside":    job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "registry_set", Path: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, Name: "x", Type: "REG_SZ", Value: "evil.exe"}}}),
		"registry traversal":  job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "registry_set", Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\..\..\Services`, Name: "x", Type: "REG_DWORD", Value: "0x1"}}}),
		"registry prefix ext": job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "registry_set", Path: `HKLM\SYSTEM\CurrentControlSet\Control\LsaExtra`, Name: "x", Type: "REG_DWORD", Value: "0x1"}}}),
		"bad dword":           job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "registry_set", Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "1; rm"}}}),
		"unknown op":          job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "script", Value: "whoami"}}}),
		"defender pref":       job(KindApplyConfig, ApplyConfig{Settings: []Setting{{Op: "defender_pref", Name: "ExclusionPath", Value: "C:\\"}}}),
	}
	for name, j := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Sign(priv, j); err == nil {
				t.Fatal("Sign accepted an invalid job")
			}
		})
	}
}

func TestVerifyRejectsUnknownPayloadFields(t *testing.T) {
	pub, priv := keys(t)
	j := job(KindRunTest, validTest())
	var m map[string]any
	_ = json.Unmarshal(j.Payload, &m)
	m["shell"] = "cmd /c whoami"
	j.Payload, _ = json.Marshal(m)
	body, _ := json.Marshal(j)
	sj := SignedJob{Body: base64.StdEncoding.EncodeToString(body), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, body))}
	if _, err := Verify(pub, twin, sj, j.IssuedAt); err == nil {
		t.Fatal("Verify accepted a payload with an unknown field")
	}
}

func TestRegistryPathAllowedIsCaseInsensitive(t *testing.T) {
	if !RegistryPathAllowed(`hklm\system\currentcontrolset\control\lsa`) {
		t.Fatal("lower-case allowed path rejected")
	}
	if !RegistryPathAllowed(`HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging`) {
		t.Fatal("subkey of allowed prefix rejected")
	}
}

func TestEgressIsolated(t *testing.T) {
	if (EgressProbeResult{}).Isolated() {
		t.Fatal("an empty probe must not count as isolated")
	}
	r := EgressProbeResult{Attempts: []EgressAttempt{{Target: "1.1.1.1:443"}, {Target: "8.8.8.8:53", Reached: true}}}
	if r.Isolated() {
		t.Fatal("a reached target must fail isolation")
	}
	r.Attempts[1].Reached = false
	if !r.Isolated() {
		t.Fatal("all failed attempts should be isolated")
	}
}

func TestVBSSettingsAreRefused(t *testing.T) {
	refused := []Setting{
		{Op: OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`, Name: "EnableVirtualizationBasedSecurity", Type: "REG_DWORD", Value: "0x1"},
		{Op: OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, Name: "Enabled", Type: "REG_DWORD", Value: "0x1"},
		{Op: OpRegistrySet, Path: `HKLM\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard`, Name: "EnableVirtualizationBasedSecurity", Type: "REG_DWORD", Value: "0x1"},
		{Op: OpRegistrySet, Path: `hklm\system\currentcontrolset\control\lsa`, Name: "lsacfgflags", Type: "REG_DWORD", Value: "0x1"},
	}
	for _, s := range refused {
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "virtualization-based security") {
			t.Errorf("%s %s: Validate() = %v, want a VBS lab protection", s.Path, s.Name, err)
		}
	}
	ok := Setting{Op: OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "0x1"}
	if err := ok.Validate(); err != nil {
		t.Errorf("RunAsPPL refused: %v", err)
	}
}
