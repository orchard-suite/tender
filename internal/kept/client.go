package kept

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/orchard-suite/tender/internal/assertion"
)

const (
	// maxAnswer is the largest answer read: a signed list and the ids of
	// the tools the person holds.
	maxAnswer = 8 << 20
	// silent is how long Toolshed may send nothing before Tender gives up
	// on it. A large file may take longer than that in all.
	silent = 60 * time.Second
)

// client asks Toolshed as this device.
type client struct{ Keeper }

func (c client) Tools(ctx context.Context, mark string) (body []byte, now string, unchanged bool, err error) {
	res, stop, err := c.get(ctx, mark, "tools")
	if err != nil {
		return nil, "", false, err
	}
	defer stop()
	if mark != "" && res.StatusCode == http.StatusNotModified {
		return nil, mark, true, nil
	}
	body, err = io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err == nil && len(body) > maxAnswer {
		err = errors.New("the answer is too long")
	}
	return body, res.Header.Get("ETag"), false, err
}

func (c client) File(ctx context.Context, sha256 string, to io.Writer) error {
	res, stop, err := c.get(ctx, "", "files", sha256)
	if err != nil {
		return err
	}
	defer stop()
	_, err = io.Copy(to, res.Body)
	return err
}

// get makes one signed request. The answer's body fails once nothing has
// come for a while; stop ends the request.
func (c client) get(ctx context.Context, mark string, path ...string) (*http.Response, func(), error) {
	key, err := c.Key(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("identity: %w", err)
	}
	u := c.Endpoint.URL.JoinPath(path...)
	tok, err := assertion.Sign(key, http.MethodGet, u, nil, c.Now())
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	req.Header.Set("Authorization", assertion.Scheme+" "+tok)
	req.Header.Set("User-Agent", c.UserAgent)
	if mark != "" {
		req.Header.Set("If-None-Match", mark)
	}
	quiet := time.AfterFunc(silent, cancel)
	stop := func() { quiet.Stop(); cancel() }
	// The assertion names this address, so an answer that sends Tender
	// elsewhere is refused.
	hc := &http.Client{Transport: c.HTTP, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := hc.Do(req)
	if err != nil {
		stop()
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, nil, err
	}
	res.Body = &lively{ReadCloser: res.Body, quiet: quiet}
	done := func() { stop(); res.Body.Close() }
	if res.StatusCode != http.StatusOK && (mark == "" || res.StatusCode != http.StatusNotModified) {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 200))
		done()
		return nil, nil, fmt.Errorf("status %d: %s", res.StatusCode, b)
	}
	return res, done, nil
}

// lively starts the quiet timer again each time bytes come.
type lively struct {
	io.ReadCloser
	quiet *time.Timer
}

func (l *lively) Read(b []byte) (int, error) {
	n, err := l.ReadCloser.Read(b)
	if n > 0 {
		l.quiet.Reset(silent)
	}
	return n, err
}
