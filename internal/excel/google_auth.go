package excel

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

var googleScopes = []string{"https://www.googleapis.com/auth/spreadsheets"}

// OAuth client baked into release builds via -ldflags "-X .../excel.googleClientID=... -X .../excel.googleClientSecret=...".
// Google treats desktop-app client secrets as non-confidential.
var (
	googleClientID     = ""
	googleClientSecret = ""
)

var (
	googleClientMu sync.Mutex
	googleClient   *http.Client
)

func googleConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "excel-mcp-server"), nil
}

// googleOAuthConfig picks the OAuth client: env vars, then client_secret.json in the config dir, then the built-in one.
func googleOAuthConfig(dir string) (*oauth2.Config, error) {
	id, secret := os.Getenv("GOOGLE_OAUTH_CLIENT_ID"), os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET")
	if id == "" {
		if b, err := os.ReadFile(filepath.Join(dir, "client_secret.json")); err == nil {
			return google.ConfigFromJSON(b, googleScopes...)
		}
		id, secret = googleClientID, googleClientSecret
	}
	if id == "" {
		return nil, fmt.Errorf("no Google OAuth client configured: set GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET, or put client_secret.json in %s", dir)
	}
	return &oauth2.Config{ClientID: id, ClientSecret: secret, Endpoint: google.Endpoint, Scopes: googleScopes}, nil
}

// googleHTTPClient returns an authorized client, signing in through the browser on first use.
func googleHTTPClient(ctx context.Context) (*http.Client, error) {
	googleClientMu.Lock()
	defer googleClientMu.Unlock()
	if googleClient != nil {
		return googleClient, nil
	}
	dir, err := googleConfigDir()
	if err != nil {
		return nil, err
	}
	cfg, err := googleOAuthConfig(dir)
	if err != nil {
		return nil, err
	}
	tokenPath := filepath.Join(dir, "google-token.json")
	token, err := readToken(tokenPath)
	if err != nil {
		if token, err = googleBrowserLogin(ctx, cfg); err != nil {
			return nil, err
		}
		if err := writeToken(tokenPath, token); err != nil {
			return nil, err
		}
	}
	ts := &savingTokenSource{base: cfg.TokenSource(context.Background(), token), path: tokenPath, last: token}
	googleClient = oauth2.NewClient(context.Background(), ts)
	return googleClient, nil
}

type savingTokenSource struct {
	mu   sync.Mutex
	base oauth2.TokenSource
	path string
	last *oauth2.Token
}

func (s *savingTokenSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.base.Token()
	if err != nil {
		if strings.Contains(err.Error(), "invalid_grant") {
			// refresh token expired or revoked: forget it so the next call signs in again
			os.Remove(s.path)
			googleClientMu.Lock()
			googleClient = nil
			googleClientMu.Unlock()
			return nil, fmt.Errorf("Google sign-in expired or was revoked, call the tool again to sign in: %w", err)
		}
		return nil, err
	}
	if t.AccessToken != s.last.AccessToken {
		s.last = t
		if err := writeToken(s.path, t); err != nil {
			log.Printf("could not save refreshed Google token: %v", err)
		}
	}
	return t, nil
}

func readToken(path string) (*oauth2.Token, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	t := &oauth2.Token{}
	return t, json.Unmarshal(b, t)
}

func writeToken(path string, t *oauth2.Token) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// googleBrowserLogin runs the installed-app flow: loopback redirect on 127.0.0.1 plus PKCE.
func googleBrowserLogin(ctx context.Context, cfg *oauth2.Config) (*oauth2.Token, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	cfg.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)
	verifier := oauth2.GenerateVerifier()
	state := oauth2.GenerateVerifier()
	authURL := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "consent"))

	codes := make(chan string, 1)
	failures := make(chan error, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "unexpected request", http.StatusBadRequest) // e.g. /favicon.ico
			return
		}
		if e := q.Get("error"); e != "" {
			fmt.Fprintf(w, "Google sign-in failed: %s. You can close this tab.", e)
			select {
			case failures <- fmt.Errorf("Google sign-in failed: %s", e):
			default:
			}
			return
		}
		fmt.Fprint(w, "Signed in to Google. You can close this tab and return to Claude.")
		select {
		case codes <- q.Get("code"):
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	log.Printf("Opening browser for Google sign-in: %s", authURL)
	openBrowser(authURL)
	select {
	case code := <-codes:
		return cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	case err := <-failures:
		return nil, err
	case <-time.After(3 * time.Minute):
		return nil, fmt.Errorf("Google sign-in timed out; open this URL in a browser and try again: %s", authURL)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("could not open browser: %v", err)
	}
}
