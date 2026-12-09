package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/joho/godotenv"
)

type configFlags struct {
	baseURL         *url.URL
	sessionID       int
	requests        int
	expectedCreated int
	password        string
	tokensFile      string
	jwtSecret       string
	jwtIssuer       string
	timeout         time.Duration
}

type attemptResult struct {
	statusCode int
	duration   time.Duration
	err        error
}

type registerEnvelope struct {
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Data    model.User `json:"data"`
}

type loginEnvelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    model.TokenPair `json:"data"`
}

func main() {
	_ = godotenv.Load()

	cfg, err := parseFlags()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Konfigurasi tidak valid: %v\n", err)
		os.Exit(2)
	}
	if cfg.sessionID <= 0 || cfg.requests <= 0 {
		fmt.Fprintln(os.Stderr, "Penggunaan: go run ./tools/loadtest -session-id=<ID> [-base-url=http://localhost:3000/api/v1] [-requests=100] [-expected-created=20]")
		os.Exit(2)
	}

	client := &http.Client{
		Timeout: cfg.timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			MaxIdleConns:        cfg.requests + 10,
			MaxIdleConnsPerHost: cfg.requests + 10,
		},
	}

	tokens, err := prepareTokens(client, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Gagal menyiapkan token peserta: %v\n", err)
		os.Exit(1)
	}

	results := runConcurrentBurst(client, cfg, tokens)
	ok := printReport(cfg, results)
	if !ok {
		os.Exit(1)
	}
}

func parseFlags() (configFlags, error) {
	var (
		cfg        configFlags
		rawBaseURL string
	)
	flag.StringVar(&rawBaseURL, "base-url", "http://localhost:3000/api/v1", "Base URL REST API EventSeat")
	flag.IntVar(&cfg.sessionID, "session-id", 0, "ID sesi target uji konkurensi (wajib > 0)")
	flag.IntVar(&cfg.requests, "requests", 100, "Jumlah request pendaftaran simultan")
	flag.IntVar(&cfg.expectedCreated, "expected-created", 20, "Jumlah 201 Created yang diharapkan sesuai kuota tersedia")
	flag.StringVar(&cfg.password, "password", "Ev3ntS3at!Load99", "Password untuk akun peserta loadtest")
	flag.StringVar(&cfg.tokensFile, "tokens-file", "", "Opsional: path file berisi daftar Bearer token (1 per baris)")
	flag.StringVar(&cfg.jwtSecret, "jwt-secret", os.Getenv("JWT_SECRET"), "JWT secret untuk menerbitkan token user hasil /auth/register (menghindari rate limit /auth/login)")
	flag.StringVar(&cfg.jwtIssuer, "jwt-issuer", envOrDefault("JWT_ISSUER", "backend-event-seat"), "JWT issuer")
	flag.DurationVar(&cfg.timeout, "timeout", 15*time.Second, "Timeout per HTTP request")
	flag.Parse()

	parsedURL, err := validateBaseURL(rawBaseURL)
	if err != nil {
		return configFlags{}, err
	}
	cfg.baseURL = parsedURL
	return cfg, nil
}

func validateBaseURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("parse base-url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("base-url harus berupa URL http/https yang valid: %q", raw)
	}
	return u, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func prepareTokens(client *http.Client, cfg configFlags) ([]string, error) {
	if strings.TrimSpace(cfg.tokensFile) != "" {
		return readTokensFile(cfg.tokensFile, cfg.requests)
	}

	var jwtMgr *helper.JWTManager
	if strings.TrimSpace(cfg.jwtSecret) != "" {
		jwtMgr = helper.NewJWTManager(cfg.jwtSecret, cfg.jwtIssuer, 15*time.Minute)
	}

	tokens := make([]string, cfg.requests)
	runID := time.Now().Unix()

	fmt.Printf("Menyiapkan %d akun peserta via %s/auth/register...\n", cfg.requests, cfg.baseURL.String())
	for i := 0; i < cfg.requests; i++ {
		username := fmt.Sprintf("lt_%d_%03d", runID, i+1)
		email := fmt.Sprintf("%s@example.com", username)

		user, err := registerUser(client, cfg.baseURL, model.RegisterReq{
			Username: username,
			Email:    email,
			Password: cfg.password,
		})
		if err != nil {
			return nil, fmt.Errorf("register user %d: %w", i+1, err)
		}

		if jwtMgr != nil {
			tok, err := jwtMgr.GenerateAccessToken(user)
			if err != nil {
				return nil, fmt.Errorf("generate token user %d: %w", i+1, err)
			}
			tokens[i] = tok
			continue
		}

		tok, err := loginUser(client, cfg.baseURL, model.LoginReq{
			Username: username,
			Password: cfg.password,
		})
		if err != nil {
			return nil, fmt.Errorf("login user %d (aktifkan -jwt-secret atau -tokens-file jika > 5 req/menit): %w", i+1, err)
		}
		tokens[i] = tok
	}

	return tokens, nil
}

func readTokensFile(path string, needed int) ([]string, error) {
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(filepath.Dir(absPath))
	if err != nil {
		return nil, err
	}
	defer root.Close()

	f, err := root.Open(filepath.Base(absPath))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	tokens := make([]string, 0, needed)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		tokens = append(tokens, line)
		if len(tokens) == needed {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(tokens) < needed {
		return nil, fmt.Errorf("file token hanya berisi %d baris, butuh %d", len(tokens), needed)
	}
	return tokens, nil
}

func registerUser(client *http.Client, baseURL *url.URL, reqBody model.RegisterReq) (model.User, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return model.User{}, err
	}

	endpoint := baseURL.JoinPath("auth", "register")
	req := &http.Request{
		Method: http.MethodPost,
		URL:    endpoint,
		Header: http.Header{"Content-Type": []string{"application/json"}},
		Body:   io.NopCloser(bytes.NewReader(raw)),
	}

	resp, err := client.Do(req)
	if err != nil {
		return model.User{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		return model.User{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var env registerEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return model.User{}, fmt.Errorf("decode respons register: %w", err)
	}
	if env.Data.ID <= 0 {
		return model.User{}, errors.New("respons register tidak memuat user id")
	}
	return env.Data, nil
}

func loginUser(client *http.Client, baseURL *url.URL, reqBody model.LoginReq) (string, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	endpoint := baseURL.JoinPath("auth", "login")
	req := &http.Request{
		Method: http.MethodPost,
		URL:    endpoint,
		Header: http.Header{"Content-Type": []string{"application/json"}},
		Body:   io.NopCloser(bytes.NewReader(raw)),
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var env loginEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return "", fmt.Errorf("decode respons login: %w", err)
	}
	return env.Data.AccessToken, nil
}

func runConcurrentBurst(client *http.Client, cfg configFlags, tokens []string) []attemptResult {
	endpoint := cfg.baseURL.JoinPath("sessions", fmt.Sprintf("%d", cfg.sessionID), "register")
	results := make([]attemptResult, len(tokens))

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(len(tokens))

	for i, token := range tokens {
		go func(idx int, bearer string) {
			defer wg.Done()
			req := &http.Request{
				Method: http.MethodPost,
				URL:    endpoint,
				Header: http.Header{"Authorization": []string{"Bearer " + bearer}},
			}

			<-start
			started := time.Now()
			resp, err := client.Do(req)
			elapsed := time.Since(started)
			if err != nil {
				results[idx] = attemptResult{duration: elapsed, err: err}
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()

			results[idx] = attemptResult{
				statusCode: resp.StatusCode,
				duration:   elapsed,
			}
		}(i, token)
	}

	fmt.Printf("Menembakkan %d request simultan ke %s...\n", len(tokens), endpoint.String())
	close(start)
	wg.Wait()
	return results
}

func printReport(cfg configFlags, results []attemptResult) bool {
	counts := make(map[int]int)
	netErrors := 0
	durations := make([]time.Duration, 0, len(results))
	var totalDuration time.Duration

	for _, r := range results {
		if r.err != nil {
			netErrors++
			continue
		}
		counts[r.statusCode]++
		durations = append(durations, r.duration)
		totalDuration += r.duration
	}

	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })

	created := counts[http.StatusCreated]
	conflict := counts[http.StatusConflict]
	other := len(results) - netErrors - created - conflict

	fmt.Println("\n=== HASIL LOAD TEST KONKURENSI EVENTSEAT ===")
	fmt.Printf("Total Requests  : %d\n", len(results))
	fmt.Printf("201 Created     : %d (target: %d)\n", created, cfg.expectedCreated)
	fmt.Printf("409 Conflict    : %d (target: %d)\n", conflict, cfg.requests-cfg.expectedCreated)
	fmt.Printf("Status Lainnya  : %d\n", other)
	fmt.Printf("Network Errors  : %d\n", netErrors)

	if len(durations) > 0 {
		avg := totalDuration / time.Duration(len(durations))
		fmt.Printf("Latency Min/Avg/Max : %s / %s / %s\n", durations[0], avg, durations[len(durations)-1])
	}

	for code, total := range counts {
		if code != http.StatusCreated && code != http.StatusConflict {
			fmt.Printf("Detail HTTP %d : %d\n", code, total)
		}
	}

	passed := created == cfg.expectedCreated &&
		conflict == (cfg.requests-cfg.expectedCreated) &&
		other == 0 &&
		netErrors == 0

	if passed {
		fmt.Println("STATUS          : PASS (nol overbooking)")
	} else {
		fmt.Println("STATUS          : FAIL (distribusi status tidak sesuai ekspektasi)")
	}
	return passed
}
