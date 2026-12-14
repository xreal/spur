// Command spur-load drives a running spur-ingest over real HTTP with
// realistic storefront beacons and reports throughput and latency, both as
// seen by the clients and by the server's own /metrics.
//
//	go run ./cmd/spur-load -url http://127.0.0.1:8088 -site pk_load -origin https://shop.example
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

type config struct {
	url      string
	site     string
	origin   string
	duration time.Duration
	workers  int
	batch    int
	rate     int
}

func main() {
	var cfg config
	flag.StringVar(&cfg.url, "url", "http://127.0.0.1:8088", "ingest base URL")
	flag.StringVar(&cfg.site, "site", "pk_load", "site public key")
	flag.StringVar(&cfg.origin, "origin", "https://shop.example", "Origin header, must match the site's domain")
	flag.DurationVar(&cfg.duration, "duration", 30*time.Second, "how long to send")
	flag.IntVar(&cfg.workers, "workers", 64, "concurrent keep-alive clients")
	flag.IntVar(&cfg.batch, "batch", 5, "events per beacon")
	flag.IntVar(&cfg.rate, "rate", 0, "target events/s across all workers, 0 for as fast as possible")
	flag.Parse()

	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: cfg.workers, MaxConnsPerHost: cfg.workers},
	}

	before, err := scrape(client, cfg.url)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.duration)
	defer cancel()

	var failed atomic.Int64
	latencies := make([][]time.Duration, cfg.workers)
	var wg sync.WaitGroup
	start := time.Now()
	for w := range cfg.workers {
		wg.Go(func() {
			latencies[w] = drive(ctx, client, cfg, pacing(cfg), &failed)
		})
	}
	wg.Wait()
	elapsed := time.Since(start)

	all := slices.Concat(latencies...)
	slices.Sort(all)
	sent := len(all) * cfg.batch

	fmt.Printf("clients     %d workers, %d events/beacon, %s\n", cfg.workers, cfg.batch, elapsed.Round(time.Millisecond))
	fmt.Printf("sent        %d beacons, %d events, %d failed requests\n", len(all), sent, failed.Load())
	fmt.Printf("throughput  %.0f events/s, %.0f requests/s\n", float64(sent)/elapsed.Seconds(), float64(len(all))/elapsed.Seconds())
	fmt.Printf("client      p50 %s  p99 %s  p99.9 %s  max %s\n",
		quantile(all, 0.50), quantile(all, 0.99), quantile(all, 0.999), quantile(all, 1))

	// Let the shards' last flush land before reading the sink counters.
	time.Sleep(2500 * time.Millisecond)
	after, err := scrape(client, cfg.url)
	if err != nil {
		return err
	}
	report(before, after)

	return nil
}

// pacing spreads the target rate over the workers; zero means no pacing.
func pacing(cfg config) time.Duration {
	if cfg.rate <= 0 {
		return 0
	}

	return time.Duration(float64(time.Second) * float64(cfg.workers*cfg.batch) / float64(cfg.rate))
}

func drive(ctx context.Context, client *http.Client, cfg config, every time.Duration, failed *atomic.Int64) []time.Duration {
	var observed []time.Duration
	var body bytes.Buffer
	next := time.Now()
	for ctx.Err() == nil {
		if every > 0 {
			next = next.Add(every)
			time.Sleep(time.Until(next))
		}

		body.Reset()
		writeBeacon(&body, cfg.site, cfg.batch)
		req, _ := http.NewRequest(http.MethodPost, cfg.url+"/e", &body)
		req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		req.Header.Set("Origin", cfg.origin)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("X-Forwarded-For", visitorIP())

		began := time.Now()
		res, err := client.Do(req)
		if err != nil {
			failed.Add(1)
			continue
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			failed.Add(1)
			continue
		}
		observed = append(observed, time.Since(began))
	}

	return observed
}

// visitorIP draws from the 65,536 addresses of 198.18.0.0/16 (reserved for
// benchmarking) so sessions repeat the way real traffic does.
func visitorIP() string {
	n := rand.IntN(1 << 16)

	return fmt.Sprintf("198.18.%d.%d", n>>8, n&0xff)
}

var products = []string{"tee-black", "tee-white", "hoodie-grey", "cap-navy", "socks-3pk", "mug-logo", "tote-natural", "beanie-red"}

// writeBeacon writes a storefront journey slice: a page view followed by
// product views, cart adds, searches and the odd purchase.
func writeBeacon(w *bytes.Buffer, site string, n int) {
	now := time.Now().UnixMilli()
	fmt.Fprintf(w, `{"site":%q,"sent":%d,"events":[`, site, now)
	for i := range n {
		if i > 0 {
			w.WriteByte(',')
		}
		sku := products[rand.IntN(len(products))]
		switch roll := rand.IntN(100); {
		case i == 0 || roll < 40:
			fmt.Fprintf(w, `{"name":"page_view","url":"https://shop.example/p/%s?utm_source=newsletter&utm_medium=email","referrer":"https://www.google.com/","time":%d,"ttfb":%d,"lcp":%d}`,
				sku, now, 80+rand.IntN(300), 600+rand.IntN(2000))
		case roll < 70:
			fmt.Fprintf(w, `{"name":"product_view","url":"https://shop.example/p/%s","sku":%q,"price":2900,"currency":"EUR","category":"Apparel","time":%d}`, sku, sku, now)
		case roll < 85:
			fmt.Fprintf(w, `{"name":"add_to_cart","url":"https://shop.example/p/%s","sku":%q,"price":2900,"qty":%d,"currency":"EUR","time":%d}`, sku, sku, 1+rand.IntN(3), now)
		case roll < 95:
			fmt.Fprintf(w, `{"name":"search","url":"https://shop.example/search","query":"black %s","results":%d,"time":%d}`, sku, rand.IntN(40), now)
		default:
			fmt.Fprintf(w, `{"name":"purchase","url":"https://shop.example/checkout/done","value":5800,"tax":926,"shipping":490,"currency":"EUR","lines":[{"sku":%q,"qty":2,"price":2900}],"time":%d}`, sku, now)
		}
	}
	w.WriteString(`]}`)
}

func quantile(sorted []time.Duration, q float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	i := min(int(q*float64(len(sorted))), len(sorted)-1)

	return sorted[i].Round(time.Microsecond)
}

type metrics map[string]float64

func scrape(client *http.Client, base string) (metrics, error) {
	res, err := client.Get(base + "/metrics")
	if err != nil {
		return nil, fmt.Errorf("reading %s/metrics: %w", base, err)
	}
	defer res.Body.Close()

	m := metrics{}
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		name, value, ok := strings.Cut(lines.Text(), " ")
		if !ok {
			continue
		}
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			m[name] = f
		}
	}

	return m, lines.Err()
}

// report prints the server's view of the run: what it accepted, dropped and
// wrote, and its handler latency histogram.
func report(before, after metrics) {
	delta := func(name string) float64 { return after[name] - before[name] }

	fmt.Printf("server      accepted %.0f events, wrote %.0f rows to ClickHouse, spilled %.0f to the WAL\n",
		delta("ingest_events_accepted_total"), delta("sink_rows_written_total"), delta("sink_rows_spilled_total"))
	for name := range after {
		if strings.HasPrefix(name, "ingest_events_dropped_total") && delta(name) > 0 {
			fmt.Printf("            dropped %.0f %s\n", delta(name), strings.TrimPrefix(name, "ingest_events_dropped_total"))
		}
	}

	requests := delta("ingest_request_seconds_count")
	if requests == 0 {
		return
	}
	fmt.Printf("handler     mean %s over %.0f requests\n",
		time.Duration(delta("ingest_request_seconds_sum")/requests*float64(time.Second)).Round(100*time.Nanosecond), requests)
	for _, bound := range []string{"2.5e-05", "5e-05", "0.0001", "0.0002", "0.0005", "0.001"} {
		name := fmt.Sprintf(`ingest_request_seconds_bucket{le="%s"}`, bound)
		fmt.Printf("            %6.2f%% under %s s\n", 100*delta(name)/requests, bound)
	}
}
