package password

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MicahParks/emailauthn/internal/egress"
)

const (
	PwnedPasswordsURL = "https://api.pwnedpasswords.com"
	breachTimeout     = 3 * time.Second
	maxRangeBytes     = 4 << 20
)

type Breach struct {
	Client *http.Client
	URL    string
}

var defaultBreach = sync.OnceValue(func() *Breach {
	return &Breach{Client: egress.NewClient(false, breachTimeout), URL: PwnedPasswordsURL}
})

func (b *Breach) Breached(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(Normalize(password)))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := digest[:5], digest[5:]
	ctx, cancel := context.WithTimeout(ctx, breachTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(b.URL, "/")+"/range/"+prefix, nil)
	if err != nil {
		return false, fmt.Errorf("build breach range request: %w", err)
	}
	req.Header.Set("Add-Padding", "true")
	resp, err := b.Client.Do(req)
	if err != nil {
		return false, fmt.Errorf("reach the breach range API: %w", egress.WithoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("the breach range API answered %s", resp.Status)
	}
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, maxRangeBytes))
	found := false
	for scanner.Scan() {
		candidate, count, ok := strings.Cut(strings.TrimSpace(scanner.Text()), ":")
		if n, err := strconv.Atoi(count); ok && err == nil && n > 0 && strings.EqualFold(candidate, suffix) {
			found = true
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read the breach range API: %w", err)
	}
	return found, nil
}
