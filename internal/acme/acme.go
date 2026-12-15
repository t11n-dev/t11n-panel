// Package acme obtains and renews Let's Encrypt certificates (HTTP-01 via
// a shared webroot that every t11n nginx site exposes).
package acme

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/http/webroot"
	"github.com/go-acme/lego/v4/registration"
)

const (
	Webroot  = "/var/lib/t11n-acme"
	accDir   = "/etc/t11n/acme"
	CertRoot = "/etc/t11n/certs"
)

type account struct {
	Email        string                 `json:"email"`
	KeyPEM       string                 `json:"key"`
	Registration *registration.Resource `json:"registration"`
	key          crypto.PrivateKey
}

func (a *account) GetEmail() string                        { return a.Email }
func (a *account) GetRegistration() *registration.Resource { return a.Registration }
func (a *account) GetPrivateKey() crypto.PrivateKey        { return a.key }

// Meta is stored next to each certificate.
type Meta struct {
	Domains  []string  `json:"domains"`
	Email    string    `json:"email"`
	NotAfter time.Time `json:"not_after"`
}

var mu sync.Mutex // one ACME operation at a time

func caURL() string {
	if os.Getenv("T11N_ACME_STAGING") == "1" {
		return lego.LEDirectoryStaging
	}
	return lego.LEDirectoryProduction
}

func loadAccount(email string) (*account, error) {
	p := filepath.Join(accDir, "account.json")
	var a account
	if b, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(b, &a); err != nil {
			return nil, err
		}
		blk, _ := pem.Decode([]byte(a.KeyPEM))
		if blk == nil {
			return nil, errors.New("bad account key")
		}
		k, err := x509.ParseECPrivateKey(blk.Bytes)
		if err != nil {
			return nil, err
		}
		a.key = k
		if email == "" || a.Email == email {
			return &a, nil
		}
		// email changed: register a new account with the same key
		a.Email, a.Registration = email, nil
		return &a, nil
	}
	if email == "" {
		return nil, errors.New("set a Let's Encrypt email in Settings first")
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, _ := x509.MarshalECPrivateKey(k)
	a = account{Email: email, KeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), key: k}
	return &a, nil
}

func saveAccount(a *account) error {
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(a, "", "  ")
	return os.WriteFile(filepath.Join(accDir, "account.json"), b, 0o600)
}

func CertDir(site string) string { return filepath.Join(CertRoot, site) }

// HasCert reports whether a certificate covering all domains exists.
func HasCert(site string, domains []string) bool {
	m, err := ReadMeta(site)
	if err != nil {
		return false
	}
	have := map[string]bool{}
	for _, d := range m.Domains {
		have[d] = true
	}
	for _, d := range domains {
		if !have[d] {
			return false
		}
	}
	return true
}

func ReadMeta(site string) (Meta, error) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(CertDir(site), "meta.json"))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

// Obtain requests a certificate for domains and stores it under CertDir(site).
func Obtain(ctx context.Context, site, email string, domains []string, log func(string)) error {
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Join(Webroot, ".well-known", "acme-challenge"), 0o755); err != nil {
		return err
	}
	acc, err := loadAccount(email)
	if err != nil {
		return err
	}
	cfg := lego.NewConfig(acc)
	cfg.CADirURL = caURL()
	cfg.Certificate.KeyType = certcrypto.EC256
	client, err := lego.NewClient(cfg)
	if err != nil {
		return err
	}
	prov, err := webroot.NewHTTPProvider(Webroot)
	if err != nil {
		return err
	}
	if err := client.Challenge.SetHTTP01Provider(prov); err != nil {
		return err
	}
	if acc.Registration == nil {
		log("▸ Registering Let's Encrypt account " + acc.Email)
		reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		if err != nil {
			return fmt.Errorf("register: %w", err)
		}
		acc.Registration = reg
		if err := saveAccount(acc); err != nil {
			return err
		}
	}
	log(fmt.Sprintf("▸ Requesting certificate for %v", domains))
	res, err := client.Certificate.Obtain(certificate.ObtainRequest{Domains: domains, Bundle: true})
	if err != nil {
		return fmt.Errorf("obtain: %w (DNS must point to this server and port 80 must be open)", err)
	}
	notAfter := time.Now().Add(90 * 24 * time.Hour)
	if certs, err := certcrypto.ParsePEMBundle(res.Certificate); err == nil && len(certs) > 0 {
		notAfter = certs[0].NotAfter
	}
	dir := CertDir(site)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "privkey.pem"), res.PrivateKey, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "fullchain.pem"), res.Certificate, 0o644); err != nil {
		return err
	}
	mb, _ := json.Marshal(Meta{Domains: domains, Email: acc.Email, NotAfter: notAfter})
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), mb, 0o600); err != nil {
		return err
	}
	log("✓ Certificate valid until " + notAfter.Format("2006-01-02"))
	return nil
}

func Remove(site string) { os.RemoveAll(CertDir(site)) }

// RenewLoop renews certificates expiring within 30 days, then calls reload.
func RenewLoop(ctx context.Context, reload func()) {
	t := time.NewTimer(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		renewed := false
		ents, _ := os.ReadDir(CertRoot)
		for _, e := range ents {
			m, err := ReadMeta(e.Name())
			if err != nil || time.Until(m.NotAfter) > 30*24*time.Hour {
				continue
			}
			err = Obtain(ctx, e.Name(), m.Email, m.Domains, func(l string) { slog.Info("acme", "site", e.Name(), "msg", l) })
			if err != nil {
				slog.Error("acme renew failed", "site", e.Name(), "err", err)
				continue
			}
			renewed = true
		}
		if renewed {
			reload()
		}
		t.Reset(12 * time.Hour)
	}
}
