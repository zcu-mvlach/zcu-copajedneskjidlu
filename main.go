package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var DefaultTimeout time.Duration = 10 * time.Second
var DefaultRetries int = 3
var DefaultBackoff time.Duration = 300 * time.Millisecond

// Config holds settings for the Client.
type Config struct {
	BaseURL       string
	Timeout       time.Duration
	Retries       int
	Backoff       time.Duration    // base backoff (e.g., 300ms), grows exponentially
	RetryStatuses map[int]struct{} // e.g., 429, 500, 502, 503, 504
	DefaultHeader map[string]string
}

// Client is a simple HTTP client for JSON APIs with retries.
type Client struct {
	cfg     Config
	httpCli *http.Client
}

// PriceType represents a price with its type (e.g., "Student", "Employee").
type PriceType struct {
	Type  string      `json:"type"`
	Price json.Number `json:"price"` // keeps numeric precision; parse later
}

// Meal represents a meal with its number, name, and prices.
type Meal struct {
	Number json.Number `json:"number"` // keeps numeric precision; parse later
	Name   string      `json:"name"`
	Price  []PriceType `json:"prices"`
}

// Payload represents the full response containing main courses and soups.
type Payload struct {
	MainCourses []Meal `json:"mainCourses"`
	Soups       []Meal `json:"soups"`
}

// NewClient creates a new Client with the given configuration.
func NewClient(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Backoff <= 0 {
		cfg.Backoff = DefaultBackoff
	}
	if cfg.RetryStatuses == nil {
		cfg.RetryStatuses = map[int]struct{}{
			429: {}, 500: {}, 502: {}, 503: {}, 504: {},
		}
	}

	return &Client{
		cfg:     cfg,
		httpCli: &http.Client{Timeout: cfg.Timeout},
	}
}

// WithBearer sets the Authorization header to use a Bearer token.
func (c *Client) WithBearer(token string) *Client {
	if c.cfg.DefaultHeader == nil {
		c.cfg.DefaultHeader = map[string]string{}
	}
	c.cfg.DefaultHeader["Authorization"] = "Bearer " + token
	return c
}

// fullURL constructs the full URL from the base URL and the given path or URL.
func (c *Client) fullURL(pathOrURL string) (string, error) {
	if c.cfg.BaseURL == "" || strings.HasPrefix(strings.ToLower(pathOrURL), "http") {
		return pathOrURL, nil
	}
	base, err := url.Parse(c.cfg.BaseURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(pathOrURL)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(ref).String(), nil
}

// isRetryStatus checks if the status code is in the retry list.
func (c *Client) isRetryStatus(code int) bool {
	_, ok := c.cfg.RetryStatuses[code]
	return ok
}

// GetJSON performs a GET request to the given path or URL with optional query parameters and headers,
func (c *Client) GetJSON(ctx context.Context, pathOrURL string, params map[string]string, headers map[string]string) (Payload, error) {
	var returned Payload

	u, err := c.fullURL(pathOrURL)
	if err != nil {
		return Payload{}, err
	}

	// attach query
	if len(params) > 0 {
		pu, err := url.Parse(u)
		if err != nil {
			return Payload{}, err
		}
		q := pu.Query()
		for k, v := range params {
			q.Set(k, v)
		}
		pu.RawQuery = q.Encode()
		u = pu.String()
	}

	attempt := 0
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return Payload{}, err
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range c.cfg.DefaultHeader {
			req.Header.Set(k, v)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}

		resp, err := c.httpCli.Do(req)
		if err != nil {
			if attempt < c.cfg.Retries {
				time.Sleep(c.cfg.Backoff * (1 << attempt))
				attempt++
				continue
			}
			return Payload{}, err
		}

		func() {
			defer resp.Body.Close()

			if c.isRetryStatus(resp.StatusCode) && attempt < c.cfg.Retries {
				io.Copy(io.Discard, resp.Body)
				time.Sleep(c.cfg.Backoff * (1 << attempt))
				attempt++
				err = errors.New("retryable status")
				return
			}

			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
				err = fmt.Errorf("HTTP %d %s - %s", resp.StatusCode, u, strings.TrimSpace(string(b)))
				return
			}

			dec := json.NewDecoder(resp.Body)
			dec.UseNumber()

			var p Payload
			if err = dec.Decode(&p); err != nil {
				fmt.Println("decode error:", err)
				return
			}
			returned = p
		}()

		if err != nil {
			if err.Error() == "retryable status" && attempt <= c.cfg.Retries {
				continue
			}
			return Payload{}, err
		}
		return returned, nil
	}
}

func main() {
	cfg := Config{
		BaseURL: "https://dumbledore.zcu.cz/",
	}
	cli := NewClient(cfg)

	p, err := cli.GetJSON(context.Background(), "canteen/data/B", map[string]string{}, nil)
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	// main courses
	var number int64
	var name string
	var studentPriceValue int64
	for _, m := range p.MainCourses {
		number, _ = m.Number.Int64()
		name = m.Name
		studentPriceValue = -1
		prices := m.Price

		for _, p := range prices {
			if p.Type == "Student" {
				studentPriceValue, _ = p.Price.Int64()
				break
			}
		}
		if studentPriceValue == -1 {
			continue
		}

		fmt.Printf("%3d: %-80s %4d Kč\n", number, name, studentPriceValue)
	}

	// soups
	fmt.Println("\nSoups:")
	for _, m := range p.Soups {
		number, _ = m.Number.Int64()
		name = m.Name
		studentPriceValue = -1
		prices := m.Price
		for _, p := range prices {
			if p.Type == "Student" {
				studentPriceValue, _ = p.Price.Int64()
				break
			}
		}
		if studentPriceValue == -1 {
			continue
		}
		fmt.Printf("%-50s %4d Kč\n", name, studentPriceValue)
	}
}
