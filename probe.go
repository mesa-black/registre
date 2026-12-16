package registre

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Target is one site the probe measures.
type Target struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// LoadTargets reads targets.json.
func LoadTargets(path string) ([]Target, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ts []Target
	if err := json.Unmarshal(data, &ts); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, t := range ts {
		if t.Name == "" || !strings.HasPrefix(t.URL, "https://") {
			return nil, fmt.Errorf("%s: each target needs a name and an https:// URL", path)
		}
	}
	return ts, nil
}

// Timeout bounds one attempt, from the DNS question to the last byte read.
const Timeout = 15 * time.Second

// Retry is the pause before the second attempt: a site is counted down only
// when two attempts, this far apart, both fail.
var Retry = 10 * time.Second

// Probe measures one target: a GET of its URL with Go's default TLS settings,
// which offer X25519MLKEM768 first, as a current browser does. It follows no
// redirect: what the address itself answers is what is measured.
func Probe(ctx context.Context, t Target, from string) Entry {
	e := measure(ctx, t)
	if !e.Up {
		select {
		case <-ctx.Done():
		case <-time.After(Retry):
			e = measure(ctx, t)
		}
	}
	e.From = from
	return e
}

func measure(ctx context.Context, t Target) Entry {
	e := Entry{At: time.Now().UTC().Truncate(time.Second), Target: t.Name}
	client := &http.Client{
		Timeout: Timeout,
		Transport: &http.Transport{
			Proxy:             nil,
			DialContext:       (&net.Dialer{Timeout: Timeout}).DialContext,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
			DisableKeepAlives: true,
			ForceAttemptHTTP2: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		e.Error = err.Error()
		return e
	}
	req.Header.Set("User-Agent", "registre (+https://registre.mesa.black/)")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		e.Error = reason(err)
		return e
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	e.Millis = time.Since(start).Milliseconds()
	e.Status = resp.StatusCode
	if cs := resp.TLS; cs != nil {
		e.TLS = tls.VersionName(cs.Version)
		e.Group = cs.CurveID.String()
		if len(cs.PeerCertificates) > 0 {
			leaf := cs.PeerCertificates[0]
			sum := sha256.Sum256(leaf.Raw)
			e.CertSHA = hex.EncodeToString(sum[:])
			e.CertDays = int(time.Until(leaf.NotAfter).Hours() / 24)
		}
	}
	e.Up = resp.StatusCode >= 200 && resp.StatusCode < 400
	if !e.Up {
		e.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return e
}

// reason says why a request failed, in a few words rather than Go's chain of
// wrapped errors, which would put the runner's addresses in the journal.
func reason(err error) string {
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var opErr *net.OpError
	switch {
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout"):
		return "timeout"
	case errors.As(err, &dnsErr):
		if dnsErr.IsNotFound {
			return "dns: no such host"
		}
		return "dns: " + dnsErr.Err
	case errors.As(err, &certErr):
		return "tls: certificate not trusted"
	case strings.Contains(err.Error(), "tls:"):
		return "tls: handshake failed"
	case errors.As(err, &opErr):
		if strings.Contains(opErr.Err.Error(), "refused") {
			return "connection refused"
		}
		return "network: " + opErr.Op
	}
	return "error"
}
