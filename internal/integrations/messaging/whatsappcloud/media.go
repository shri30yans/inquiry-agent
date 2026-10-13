package whatsappcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// FetchMedia implements messaging.MediaFetcher.
//
// Two calls, because that is what the provider does: the media id from the webhook
// resolves to a short-lived download URL, and only that URL serves the bytes. The
// id is looked up against the Graph API and the file is fetched from a separate
// host, so the returned stream is not authenticated by this function any further:
// the caller stores it and closes it.
//
// Limits.MaxMediaBytes is enforced while streaming, not only against the size the
// provider advertised, because an advertised size is advice. Exceeding it fails the
// read instead of truncating it: a half-stored attachment presented to an agent as
// complete is worse than a fetch error the inbox can show.
func (a *Adapter) FetchMedia(ctx context.Context, acct messaging.Account, creds messaging.Credentials, media messaging.MediaRef) (messaging.MediaStream, error) {
	settings, err := settingsFor(acct)
	if err != nil {
		return messaging.MediaStream{}, err
	}
	if err := requireCredential(creds); err != nil {
		return messaging.MediaStream{}, err
	}
	if media.ID == "" {
		return messaging.MediaStream{}, errors.New("whatsappcloud: media download needs the provider media id; a webhook carries an id, never the bytes")
	}

	result := a.do(ctx, http.MethodGet, settings.mediaEndpoint(media.ID), creds.AccessToken, nil)
	if result.StatusCode != http.StatusOK || result.Cause != nil {
		return messaging.MediaStream{}, connectionProblemFor(result)
	}
	var meta mediaMetadata
	if err := json.Unmarshal(result.Body, &meta); err != nil {
		return messaging.MediaStream{}, fmt.Errorf("whatsappcloud: decode media metadata: %w", err)
	}
	if meta.URL == "" {
		return messaging.MediaStream{}, fmt.Errorf("whatsappcloud: the provider returned no download url for media %s", media.ID)
	}
	if err := a.rejectTooLarge(meta.FileSize.bytes()); err != nil {
		return messaging.MediaStream{}, err
	}
	downloadURL, err := a.validateMediaURL(meta.URL)
	if err != nil {
		return messaging.MediaStream{}, err
	}

	resp, err := a.openStream(ctx, downloadURL, creds.AccessToken)
	if err != nil {
		return messaging.MediaStream{}, err
	}
	return messaging.MediaStream{
		Filename:    firstNonEmpty(media.Filename, nameFromURL(downloadURL)),
		ContentType: firstNonEmpty(meta.MimeType, media.MimeType, "application/octet-stream"),
		SizeBytes:   meta.FileSize.bytes(),
		Content:     &cappedReader{src: resp.Body, remaining: a.deps.Limits.MaxMediaBytes},
	}, nil
}

// mediaMetadata is the answer to GET /{media-id}. It names only what the download
// needs: the bytes live behind the short-lived url, and the digest and size are
// already on the webhook payload the caller stored.
type mediaMetadata struct {
	ID       string  `json:"id"`
	URL      string  `json:"url"`
	MimeType string  `json:"mime_type"`
	SHA256   string  `json:"sha256"`
	FileSize flexInt `json:"file_size"`
}

// validateMediaURL refuses to fetch a media URL that is not https, with the same
// loopback exception AccountSettings.Normalized allows for tests.
//
// The URL came from the provider, but it names a host this process is about to
// connect to, and a response that points at an internal endpoint is exactly the
// shape of a server-side request forgery. Trusting the scheme is the cheap check
// that keeps that class of bug out of the deployment.
func (a *Adapter) validateMediaURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("whatsappcloud: media url is not a valid URL: %w", err)
	}
	if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return "", fmt.Errorf("whatsappcloud: media url %q must use https", redact(raw))
	}
	if u.Host == "" {
		return "", errors.New("whatsappcloud: media url has no host")
	}
	return u.String(), nil
}

// openStream starts a download and hands the caller an open body. Every path that
// does not return the stream closes it here instead.
func (a *Adapter) openStream(ctx context.Context, endpoint, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("whatsappcloud: build media request: %w", err)
	}
	// The download host is not the Graph host, and Meta still requires the bearer
	// token on it.
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := a.rt.RoundTrip(req)
	if err != nil {
		return nil, connectionProblemFor(classifyTransportError(err))
	}
	if resp.StatusCode >= statusBadRequest {
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, a.deps.Limits.MaxResponseBytes))
		return nil, connectionProblemFor(apiResult{
			Stage:       stageAnswered,
			StatusCode:  resp.StatusCode,
			Body:        data,
			ProviderErr: parseProviderError(data, resp.StatusCode),
		})
	}
	return resp, nil
}

// errMediaTooLarge says the stream was abandoned because it exceeded the ceiling.
// It is a distinct error so the caller can store fetch_status 'too_large' on the
// attachment row rather than a generic failure.
var errMediaTooLarge = errors.New("whatsappcloud: media is larger than the configured ceiling")

// cappedReader enforces the media ceiling while streaming.
type cappedReader struct {
	src       io.ReadCloser
	remaining int64
	overflow  bool
}

// Read implements io.Reader. It asks for one byte beyond the ceiling so a body of
// exactly the ceiling is accepted and one byte more fails loudly.
func (c *cappedReader) Read(p []byte) (int, error) {
	if c.overflow {
		return 0, errMediaTooLarge
	}
	if len(p) == 0 {
		return c.src.Read(p)
	}
	n := len(p)
	if int64(n) > c.remaining+1 {
		n = int(c.remaining) + 1
	}
	read, err := c.src.Read(p[:n])
	if int64(read) > c.remaining {
		c.overflow = true
		return read, errMediaTooLarge
	}
	c.remaining -= int64(read)
	return read, err
}

// Close implements io.Closer, which is what lets the caller honour the
// messaging.MediaStream contract without knowing about this wrapper.
func (c *cappedReader) Close() error { return c.src.Close() }

// rejectTooLarge uses the provider's own number to fail early, so an obviously
// oversized attachment never starts a download.
func (a *Adapter) rejectTooLarge(advertised int64) error {
	if advertised > a.deps.Limits.MaxMediaBytes {
		return fmt.Errorf("%w: the provider reports %d bytes and the ceiling is %d",
			errMediaTooLarge, advertised, a.deps.Limits.MaxMediaBytes)
	}
	return nil
}

// nameFromURL takes the last path segment of a download URL as a filename
// fallback, because Meta's media URLs end in the name the sender used. A segment
// that long is not a filename an inbox can show, so it is dropped rather than
// truncated.
func nameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Path == "" {
		return ""
	}
	name := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if len(name) > 200 {
		return ""
	}
	return name
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
