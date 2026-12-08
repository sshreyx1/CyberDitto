package labd

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

const (
	twinA = "aaaaaaaa-1111-2222-3333-444444444444"
	twinB = "bbbbbbbb-1111-2222-3333-444444444444"
)

func TestQEMUArgsAreIsolated(t *testing.T) {
	sock := "/lab/twins/" + twinA + "/agent.sock"
	args := QEMUArgs(twinA, "/ovmf", "/d.qcow2", "/v.qcow2", "/tpm.sock", "/g.iso", "/qmp.sock", netdevArg(sock))
	if iso := CheckNetArgs(args, sock); !iso.Verified {
		t.Fatalf("our own VM definition failed the isolation check: %s", iso.Detail)
	}
	if !strings.Contains(netdevArg(sock), "restrict=on") {
		t.Fatal("netdev must be restrict=on")
	}
}

func TestCheckNetArgsRejects(t *testing.T) {
	sock := "/lab/twins/" + twinA + "/agent.sock"
	cases := map[string][]string{
		"no restrict":       {"-netdev", "user,id=n0,guestfwd=tcp:10.0.2.100:443-cmd:socat STDIO UNIX-CONNECT:" + sock},
		"hostfwd added":     {"-netdev", netdevArg(sock) + ",hostfwd=tcp::3389-:3389"},
		"second netdev":     {"-netdev", netdevArg(sock), "-netdev", "user,id=n1"},
		"bridge":            {"-netdev", "bridge,id=n0,br=br0"},
		"legacy -nic":       {"-netdev", netdevArg(sock), "-nic", "user"},
		"other twin sock":   {"-netdev", netdevArg("/lab/twins/" + twinB + "/agent.sock")},
		"no network at all": {},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if iso := CheckNetArgs(args, sock); iso.Verified {
				t.Fatalf("accepted: %v", args)
			}
		})
	}
}

// TestGatewayMTLS runs the real gateway over TLS: the agent of twin A gets
// A's job; a client holding twin B's certificate is refused; a client with
// no certificate can't even complete the handshake.
func TestGatewayMTLS(t *testing.T) {
	longPoll = 2 * time.Second
	pki, err := LoadOrCreatePKI(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mb := newMailbox()
	srv := serveGateway(ln, pki, twinA, mb)
	defer srv.Close()
	url := "https://" + ln.Addr().String()

	client := func(twin string) *http.Client {
		cfg := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}
		if twin != "" {
			c, k, err := pki.IssueClient(twin)
			if err != nil {
				t.Fatal(err)
			}
			cert, err := tls.X509KeyPair(c, k)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Certificates = []tls.Certificate{cert}
		}
		return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 5 * time.Second}
	}

	// Twin B's certificate is valid (same CA) but for another twin.
	resp, err := client(twinB).Get(url + "/agent/v1/next")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("twin B on twin A's gateway: %s", resp.Status)
	}

	if _, err := client("").Get(url + "/agent/v1/next"); err == nil {
		t.Fatal("client without a certificate was served")
	}

	// A job delivered to the mailbox reaches twin A's agent, and its
	// result reaches the waiter.
	sj := protocol.SignedJob{Body: "Ym9keQ==", Signature: "c2ln"}
	got := make(chan protocol.Result, 1)
	go func() {
		r, err := mb.Deliver(context.Background(), "job-00000001", sj)
		if err != nil {
			t.Error(err)
		}
		got <- r
	}()
	ca := client(twinA)
	resp, err = ca.Get(url + "/agent/v1/next")
	if err != nil {
		t.Fatal(err)
	}
	var delivered protocol.SignedJob
	_ = json.NewDecoder(resp.Body).Decode(&delivered)
	resp.Body.Close()
	if delivered != sj {
		t.Fatalf("delivered %+v", delivered)
	}
	body, _ := json.Marshal(protocol.Result{JobID: "job-00000001", OK: true})
	resp, err = ca.Post(url+"/agent/v1/result", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	select {
	case r := <-got:
		if !r.OK || r.JobID != "job-00000001" {
			t.Fatalf("result %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("result never reached the waiter")
	}
	if mb.LastSeen().IsZero() {
		t.Fatal("agent contact not recorded")
	}
	// A reboot forgets it, so the old boot's poll can't count as connected.
	mb.forget()
	if !mb.LastSeen().IsZero() {
		t.Fatal("contact from a previous boot survived forget")
	}

	// A result nobody waits for is rejected rather than silently dropped.
	resp, err = ca.Post(url+"/agent/v1/result", "application/json", strings.NewReader(`{"job_id":"job-unknown-1","ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("unsolicited result: %s", resp.Status)
	}
}
