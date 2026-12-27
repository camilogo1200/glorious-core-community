// Package update verifies a release before handing it off to the same per-user
// installer used for manual upgrades. No executable path comes from the feed.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxSetup = 128 << 20
const stagedName = "CommunityUpdate.exe"

// Schedule leaves sign-in responsive and stops when the app shuts down.
func Schedule(ctx context.Context, check func()) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			check()
			timer.Reset(24 * time.Hour)
		}
	}
}

type Source struct {
	Feed, PublicKey, Current, Dir string
	client                        *http.Client
}

type manifest struct {
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Signature []byte `json:"signature"`
}

type Package struct {
	Version      string
	path, digest string
}

func Filename(version string) string {
	return "GloriousCoreCommunity-" + version + "-windows-x64-Setup.exe"
}

// Only accept canonical stable x.y.z versions representable by VERSIONINFO.
func parseVersion(v string) ([]uint16, error) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil, errors.New("expected a three-part version")
	}
	result := make([]uint16, 3)
	for i, s := range parts {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || strconv.FormatUint(n, 10) != s {
			return nil, errors.New("invalid version number")
		}
		result[i] = uint16(n)
	}
	return result, nil
}

func (m manifest) signedBytes() []byte {
	return []byte(Filename(m.Version) + "\n" + m.SHA256 + "\n")
}

func digest(r io.Reader) (string, error) {
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, maxSetup+1))
	if err != nil {
		return "", err
	}
	if n == 0 || n > maxSetup {
		return "", errors.New("invalid installer size")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Sign is used by the release tool on the final, optionally Authenticode-signed setup.
func Sign(version string, setup io.Reader, key ed25519.PrivateKey) ([]byte, error) {
	if _, err := parseVersion(version); err != nil {
		return nil, err
	}
	sum, err := digest(setup)
	if err != nil {
		return nil, err
	}
	m := manifest{Version: version, SHA256: sum}
	m.Signature = ed25519.Sign(key, m.signedBytes())
	return json.MarshalIndent(m, "", "  ")
}

func (s Source) get(ctx context.Context, name string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.Feed, "/")+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("update server returned %s", resp.Status)
	}
	return resp.Body, nil
}

// Check returns (nil, nil) if this installation is already current.
func (s Source) Check(ctx context.Context) (*Package, error) {
	base, err := url.Parse(s.Feed)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("expected an HTTPS release directory")
	}
	key, err := base64.StdEncoding.DecodeString(s.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("invalid pinned release key")
	}
	current, err := parseVersion(s.Current)
	if err != nil {
		return nil, err
	}
	if s.client == nil {
		s.client = &http.Client{}
	}
	client := *s.client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("invalid update redirect")
		}
		return nil
	}
	s.client = &client
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	body, err := s.get(ctx, "windows-x64.json")
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(body, 8193))
	body.Close()
	if err != nil {
		return nil, err
	}
	var m manifest
	if len(data) > 8192 || json.Unmarshal(data, &m) != nil || !ed25519.Verify(key, m.signedBytes(), m.Signature) {
		return nil, errors.New("could not verify release signature")
	}
	next, err := parseVersion(m.Version)
	if err != nil || slices.Compare(next, current) <= 0 {
		return nil, err
	}
	setup, err := s.get(ctx, Filename(m.Version))
	if err != nil {
		return nil, err
	}
	defer setup.Close()
	tmp, err := os.CreateTemp(s.Dir, "community-*.partial")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	sum, err := digest(io.TeeReader(setup, tmp))
	closeErr := tmp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if sum != m.SHA256 {
		return nil, errors.New("installer checksum mismatch")
	}
	path := filepath.Join(s.Dir, stagedName)
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, err
	}
	return &Package{Version: m.Version, path: path, digest: sum}, nil
}

// A user may spend hours in the editor between download and quit. Recheck
// the on-disk setup against the authenticated digest just before starting it.
func (p *Package) command(resumeTray bool) (*exec.Cmd, error) {
	f, err := os.Open(p.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sum, err := digest(f)
	if err != nil || sum != p.digest {
		return nil, errors.New("staged setup changed")
	}
	args := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/SP-", "/NORESTART", "/NOCLOSEAPPLICATIONS", "/DIR=" + filepath.Dir(p.path)}
	if resumeTray {
		args = append(args, "/RESUMETRAY=1")
	}
	return exec.Command(p.path, args...), nil
}

func (p *Package) Launch(resumeTray bool) error {
	cmd, err := p.command(resumeTray)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
