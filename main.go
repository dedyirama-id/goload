package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type Result struct {
	latency time.Duration
	status  int
	err     error
}

type Percentiles struct {
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
}

type Report struct {
	URL                  string      `json:"url"`
	TotalRequests        int         `json:"total_requests"`
	Concurrency          int         `json:"concurrency"`
	TotalDurationSeconds float64     `json:"total_duration_seconds"`
	RequestsPerSec       float64     `json:"requests_per_sec"`
	FastestSeconds       float64     `json:"fastest_seconds"`
	SlowestSeconds       float64     `json:"slowest_seconds"`
	AverageSeconds       float64     `json:"average_seconds"`
	Percentiles          Percentiles `json:"percentiles"`
	StatusCodes          map[int]int `json:"status_codes"`
	Errors               int         `json:"errors"`
}

func main() {
	u := flag.String("url", "", "Target URL")
	n := flag.Int("n", 100, "Requests count")
	c := flag.Int("c", 10, "Concurency number")
	m := flag.String("m", "GET", "HTTP method")
	timeout := flag.Duration("timeout", 10*time.Second, "Requests timeout")
	body := flag.String("body", "", "Request body")
	header := flag.String("header", "", "Request header")
	o := flag.String("o", "text", "Output format")

	flag.Parse()

	if *u == "" {
		log.Fatal("Error: --url is required")
	}

	parsedUrl, err := url.Parse(*u)
	if err != nil {
		log.Fatal("Error: Cannot parse URL")
	}

	switch strings.ToLower(parsedUrl.Scheme) {
	case "http", "https":
	default:
		log.Fatal("Error: --url should starts with http or https")
	}

	if parsedUrl.Host == "" {
		log.Fatal("Error: --url is invalid")
	}

	if *n <= 0 {
		log.Fatal("Error: --n should greater than zero")
	}

	if *c <= 0 || *c > *n {
		log.Fatal("Error: --c should greater than zero and less than n")
	}

	*m = strings.ToUpper(*m)
	switch *m {
	case "GET", "POST", "PUT", "DELETE":
	default:
		log.Fatal("Error: --m should one of GET, POST, PUT, and DELETE")
	}

	if *timeout <= 0 {
		log.Fatal("Error: --timeout should greater than zero")
	}

	var headerKey string
	var headerValue string
	if *header != "" {
		key, value, found := strings.Cut(*header, ":")

		headerKey = strings.TrimSpace(key)
		headerValue = strings.TrimSpace(value)

		if !found || headerKey == "" {
			log.Fatal("Error: --header is invalid")
		}
	}

	*o = strings.ToLower(*o)
	switch *o {
	case "text", "json":
	default:
		log.Fatal("Error: --o should one of 'text' or 'json'")
	}

	client := &http.Client{Timeout: *timeout, Transport: &http.Transport{MaxIdleConns: *c, MaxIdleConnsPerHost: *c}}

	jobs := make(chan int, *n)
	results := make(chan Result, *n)

	var wg sync.WaitGroup
	for i := 0; i < *c; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range jobs {
				results <- sendRequest(client, *m, *u, *body, headerKey, headerValue)
			}
		}()
	}

	startTime := time.Now()
	for i := 0; i < *n; i++ {
		jobs <- *n
	}
	close(jobs)
	wg.Wait()
	close(results)
	totalDurations := time.Since(startTime)

	errorCount := 0
	statusCounts := make(map[int]int)
	var latencies []time.Duration
	var totalLatencies time.Duration
	for res := range results {
		if res.err != nil {
			errorCount++
			continue
		}

		statusCounts[res.status]++
		latencies = append(latencies, res.latency)
		totalLatencies += res.latency
	}

	slices.Sort(latencies)

	report := Report{
		URL:                  *u,
		TotalRequests:        *n,
		Concurrency:          *c,
		TotalDurationSeconds: totalDurations.Seconds(),
		StatusCodes:          statusCounts,
		Errors:               errorCount,
	}

	if len(latencies) > 0 {
		report.FastestSeconds = latencies[0].Seconds()
		report.SlowestSeconds = latencies[len(latencies)-1].Seconds()
		report.AverageSeconds = totalLatencies.Seconds() / float64(len(latencies))

		report.Percentiles.P50 = getPercentiles(latencies, 0.5)
		report.Percentiles.P90 = getPercentiles(latencies, 0.9)
		report.Percentiles.P95 = getPercentiles(latencies, 0.95)
		report.Percentiles.P99 = getPercentiles(latencies, 0.99)
	}

	if totalDurations.Seconds() > 0 {
		report.RequestsPerSec = float64(len(latencies)) / report.TotalDurationSeconds
	}

	switch *o {
	case "json":
		res, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			log.Fatal("Error: Failed to create json result")
		}

		fmt.Println(string(res))
	case "text":
		codeKeys := slices.Sorted(maps.Keys(report.StatusCodes))

		fmt.Println("+-------------------- Config --------------------+")
		fmt.Println("Target: " + *u)
		fmt.Printf("Total Requests: %d\n", *n)
		fmt.Printf("Concurrency: %d\n", *c)
		fmt.Println("+------------------ Performance -----------------+")
		fmt.Printf("Total Duration: %.2fs\n", report.TotalDurationSeconds)
		fmt.Printf("Requests Per Second: %.4f req/s\n", report.RequestsPerSec)
		fmt.Printf("Fastest: %.4fs\n", report.FastestSeconds)
		fmt.Printf("Slowest: %.4fs\n", report.SlowestSeconds)
		fmt.Printf("Average: %.4fs\n", report.AverageSeconds)
		fmt.Println("+------------------- Latencies ------------------+")
		fmt.Printf("P50: %.4fs\n", report.Percentiles.P50)
		fmt.Printf("P90: %.4fs\n", report.Percentiles.P90)
		fmt.Printf("P95: %.4fs\n", report.Percentiles.P95)
		fmt.Printf("P99: %.4fs\n", report.Percentiles.P99)

		fmt.Println("+------------------ Status Code -----------------+")
		for _, key := range codeKeys {
			fmt.Printf("[%d]: %d\n", key, report.StatusCodes[key])
		}

		fmt.Println("+--------------------- Error --------------------+")
		fmt.Printf("Total Error: %d\n", report.Errors)
	}
}

func getPercentiles(sorted []time.Duration, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}

	pIndex := int(math.Ceil(p*float64(len(sorted)))) - 1
	if pIndex < 0 {
		pIndex = 0
	} else if pIndex > len(sorted)-1 {
		pIndex = len(sorted) - 1
	}

	return sorted[pIndex].Seconds()
}

func sendRequest(client *http.Client, method, url, body, headerKey, headerValue string) Result {
	var reqBody io.Reader
	if body != "" && (method == "POST" || method == "PUT") {
		reqBody = strings.NewReader(body)
	}

	startTime := time.Now()

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return Result{
			latency: time.Since(startTime),
			err:     err,
		}
	}

	if headerKey != "" {
		req.Header.Add(headerKey, headerValue)
	}

	resp, err := client.Do(req)
	if err != nil {
		return Result{
			latency: time.Since(startTime),
			err:     err,
		}
	}

	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return Result{
		latency: time.Since(startTime),
		status:  resp.StatusCode,
		err:     nil,
	}
}
