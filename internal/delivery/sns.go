package delivery

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/MicahParks/emailauthn/internal/egress"
)

var (
	snsHost     = regexp.MustCompile(`^sns\.[a-z0-9-]+\.amazonaws\.com(\.cn)?$`)
	snsCertPath = regexp.MustCompile(`^/SimpleNotificationService-[0-9a-f]{1,64}\.pem$`)
)

const maxSNSCerts = 32

func SNSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && snsHost.MatchString(u.Host)
}

func snsCertURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !snsHost.MatchString(u.Host) || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || !snsCertPath.MatchString(u.Path) {
		return "", false
	}
	return "https://" + u.Host + u.Path, true
}

type SNSVerifier struct {
	Client *http.Client

	mu    sync.Mutex
	certs map[string]*x509.Certificate
}

func (v *SNSVerifier) fetch(certURL string) (*x509.Certificate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, certURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch SNS signing certificate: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch SNS signing certificate: status %d", resp.StatusCode)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("the SNS signing certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse SNS signing certificate: %w", err)
	}
	return cert, nil
}

func (v *SNSVerifier) VerifySNS(e SNSEnvelope) error {
	certURL, ok := snsCertURL(e.SigningCertURL)
	if !ok {
		return errors.New("the signing certificate is not served by Amazon SNS")
	}
	v.mu.Lock()
	cert, cached := v.certs[certURL]
	v.mu.Unlock()
	if !cached {
		var err error
		if cert, err = v.fetch(certURL); err != nil {
			return err
		}
	}
	if err := verifySNS(cert, e); err != nil {
		return err
	}
	if !cached {
		v.mu.Lock()
		if v.certs == nil || len(v.certs) >= maxSNSCerts {
			v.certs = map[string]*x509.Certificate{}
		}
		v.certs[certURL] = cert
		v.mu.Unlock()
	}
	return nil
}

func verifySNS(cert *x509.Certificate, e SNSEnvelope) error {
	public, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("the SNS signing certificate does not hold an RSA key")
	}
	signature, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil {
		return errors.New("the SNS signature is not base64")
	}
	canonical := []byte(e.Canonical())
	if e.SignatureVersion == "2" {
		digest := sha256.Sum256(canonical)
		return rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], signature)
	}
	digest := sha1.Sum(canonical)
	return rsa.VerifyPKCS1v15(public, crypto.SHA1, digest[:], signature)
}

func ConfirmSNS(ctx context.Context, client *http.Client, subscribeURL string) error {
	if !SNSURL(subscribeURL) {
		return errors.New("the SubscribeURL is not served by Amazon SNS")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, subscribeURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reach Amazon SNS: %w", egress.WithoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("SNS answered " + resp.Status)
	}
	return nil
}
