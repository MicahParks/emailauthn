package delivery

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestSNSCertURL(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
	}{
		"AWS":            {raw: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-9c6465fa7f48f5cacd23014631ec1136.pem", want: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-9c6465fa7f48f5cacd23014631ec1136.pem"},
		"China":          {raw: "https://sns.cn-north-1.amazonaws.com.cn/SimpleNotificationService-abc.pem", want: "https://sns.cn-north-1.amazonaws.com.cn/SimpleNotificationService-abc.pem"},
		"fragment":       {raw: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem#filler"},
		"empty fragment": {raw: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem#"},
		"query":          {raw: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem?x=1"},
		"empty query":    {raw: "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem?"},
		"userinfo":       {raw: "https://filler@sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem"},
		"port":           {raw: "https://sns.us-east-1.amazonaws.com:443/SimpleNotificationService-abc.pem"},
		"other path":     {raw: "https://sns.us-east-1.amazonaws.com/cert.pem"},
		"nested path":    {raw: "https://sns.us-east-1.amazonaws.com/x/SimpleNotificationService-abc.pem"},
		"http":           {raw: "http://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem"},
		"other host":     {raw: "https://sns.us-east-1.amazonaws.com.evil.example/SimpleNotificationService-abc.pem"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := snsCertURL(tc.raw)
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("snsCertURL(%s) = %q, %v; want %q", tc.raw, got, ok, tc.want)
			}
		})
	}
}

type certServer struct {
	mu      sync.Mutex
	pem     []byte
	fetches map[string]int
}

func (c *certServer) RoundTrip(r *http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.fetches[r.URL.String()]++
	c.mu.Unlock()
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(c.pem)), Header: http.Header{}, Request: r}, nil
}

func (c *certServer) count(url string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetches[url]
}

func TestSNSVerifierCache(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	server := &certServer{pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), fetches: map[string]int{}}
	verifier := &SNSVerifier{Client: &http.Client{Transport: server}}
	envelope := func(certURL string, signed bool) SNSEnvelope {
		e := SNSEnvelope{Type: "Notification", MessageID: "m-1", TopicArn: "arn:aws:sns:us-east-1:1:t", Message: "{}", Timestamp: "2026-11-08T00:00:00Z", SigningCertURL: certURL, SignatureVersion: "2"}
		digest := sha256.Sum256([]byte(e.Canonical()))
		if !signed {
			digest = sha256.Sum256([]byte("something else"))
		}
		signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		e.Signature = base64.StdEncoding.EncodeToString(signature)
		return e
	}
	certURL := func(i int) string {
		return fmt.Sprintf("https://sns.us-east-1.amazonaws.com/SimpleNotificationService-%x.pem", i)
	}

	first := certURL(0)
	for range 2 {
		if err := verifier.VerifySNS(envelope(first, true)); err != nil {
			t.Fatal(err)
		}
	}
	if got := server.count(first); got != 1 {
		t.Fatalf("a verified certificate was fetched %d times, want 1", got)
	}

	unverified := certURL(1)
	for range 2 {
		if err := verifier.VerifySNS(envelope(unverified, false)); err == nil {
			t.Fatal("a wrong signature verified")
		}
	}
	if got := server.count(unverified); got != 2 {
		t.Fatalf("a certificate no signature verified was fetched %d times, want 2: it was cached", got)
	}

	if err := verifier.VerifySNS(envelope(first+"#"+string(bytes.Repeat([]byte("x"), 1<<10)), true)); err == nil {
		t.Fatal("a certificate URL with a fragment was accepted")
	}

	for i := range 3 * maxSNSCerts {
		if err := verifier.VerifySNS(envelope(certURL(i+2), true)); err != nil {
			t.Fatal(err)
		}
	}
	verifier.mu.Lock()
	held := len(verifier.certs)
	verifier.mu.Unlock()
	if held > maxSNSCerts {
		t.Fatalf("the cache holds %d certificates, more than %d", held, maxSNSCerts)
	}
}
