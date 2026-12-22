package overview

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ClaudeStats struct {
	HasInput, HasOutput, HasCacheRead, HasCacheWrite, HasSessions bool
	Input, Output, CacheRead, CacheWrite, Sessions                int64
	Updated                                                       time.Time
}
type ClaudeCollector struct {
	URL         string
	server      *http.Server
	mu          sync.Mutex
	stats       ClaudeStats
	last        map[[32]byte]sample
	dailyTokens map[string]int64
}
type sample struct {
	value int64
	at    uint64
}
type attr struct {
	Key   string
	Value struct{ StringValue string }
}
type point struct {
	Attributes                      []attr
	StartTimeUnixNano, TimeUnixNano string
	AsInt                           json.RawMessage
	AsDouble                        *float64
}
type metric struct {
	Name string
	Sum  *struct {
		AggregationTemporality int
		DataPoints             []point
	}
}
type payload struct {
	ResourceMetrics []struct {
		Resource     struct{ Attributes []attr }
		ScopeMetrics []struct{ Metrics []metric }
	}
}

func NewClaudeCollector() (*ClaudeCollector, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	c := &ClaudeCollector{last: map[[32]byte]sample{}}
	endpoint := "/" + rand.Text() + "/v1/metrics"
	c.URL = "http://" + listener.Addr().String() + endpoint
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+endpoint, c.ingest)
	c.server = &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = c.server.Serve(listener) }()
	return c, nil
}
func (c *ClaudeCollector) Close()             { _ = c.server.Close() }
func (c *ClaudeCollector) Stats() ClaudeStats { c.mu.Lock(); defer c.mu.Unlock(); return c.stats }

func (c *ClaudeCollector) addPhoneUsage(out *PhoneUsage, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	today, monday := HanoiUsageDates(now)
	if value, ok := c.dailyTokens[today]; ok && out.Today == nil {
		out.Today = &value
	}
	var week int64
	var known bool
	for date, value := range c.dailyTokens {
		if date >= monday && date <= today {
			week += value
			known = true
		}
	}
	if known && out.WeekTokens == nil {
		out.WeekTokens = &week
	}
	if known && c.stats.Updated.After(out.Updated) {
		out.Updated = c.stats.Updated
	}
}
func (c *ClaudeCollector) ingest(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "Expected OTLP JSON", http.StatusUnsupportedMediaType)
		return
	}
	var p payload
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&p) != nil {
		http.Error(w, "Invalid metrics", 400)
		return
	}
	c.add(p)
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, "{}")
}

func (c *ClaudeCollector) add(p payload) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, res := range p.ResourceMetrics {
		for _, scope := range res.ScopeMetrics {
			for _, m := range scope.Metrics {
				if m.Sum == nil || (m.Sum.AggregationTemporality != 1 && m.Sum.AggregationTemporality != 2) {
					continue
				}
				for _, pt := range m.Sum.DataPoints {
					var dest *int64
					switch m.Name {
					case "claude_code.session.count":
						dest = &c.stats.Sessions
					case "claude_code.token.usage":
						for _, a := range pt.Attributes {
							if a.Key == "type" {
								switch a.Value.StringValue {
								case "input":
									dest = &c.stats.Input
								case "output":
									dest = &c.stats.Output
								case "cacheRead":
									dest = &c.stats.CacheRead
								case "cacheCreation":
									dest = &c.stats.CacheWrite
								}
							}
						}
					}
					if dest == nil {
						continue
					}
					value, err := strconv.ParseInt(strings.Trim(string(pt.AsInt), "\""), 10, 64)
					if err != nil {
						if pt.AsDouble == nil || *pt.AsDouble < 0 || *pt.AsDouble > 1e12 {
							continue
						}
						value = int64(*pt.AsDouble)
					}
					if value < 0 || value > 1e12 {
						continue
					}
					at, err := strconv.ParseUint(pt.TimeUnixNano, 10, 64)
					if err != nil || at == 0 {
						continue
					}
					// Store only an opaque stream identifier, timestamp and counter in RAM.
					h := sha256.New()
					for _, v := range []any{m.Name, res.Resource.Attributes, pt.Attributes} {
						b, _ := json.Marshal(v)
						h.Write(b)
					}
					if m.Sum.AggregationTemporality == 2 {
						h.Write([]byte(pt.StartTimeUnixNano))
					}
					var key [32]byte
					copy(key[:], h.Sum(nil))
					before, exists := c.last[key]
					if (exists && at <= before.at) || (!exists && len(c.last) >= 4096) {
						continue
					}
					c.last[key] = sample{value, at}
					if m.Sum.AggregationTemporality == 2 && exists && value >= before.value {
						value -= before.value
					}
					*dest += value
					if m.Name == "claude_code.token.usage" {
						c.addDailyTokens(at, value)
					}
					switch dest {
					case &c.stats.Input:
						c.stats.HasInput = true
					case &c.stats.Output:
						c.stats.HasOutput = true
					case &c.stats.CacheRead:
						c.stats.HasCacheRead = true
					case &c.stats.CacheWrite:
						c.stats.HasCacheWrite = true
					case &c.stats.Sessions:
						c.stats.HasSessions = true
					}
					c.stats.Updated = time.Now()
				}
			}
		}
	}
}

func (c *ClaudeCollector) addDailyTokens(at uint64, value int64) {
	now := time.Now().In(hanoiTime)
	when := time.Unix(0, int64(at)).In(hanoiTime)
	oldest := now.AddDate(0, 0, -7).Format(time.DateOnly)
	date := when.Format(time.DateOnly)
	if date < oldest || when.After(now.Add(time.Minute)) {
		return
	}
	if c.dailyTokens == nil {
		c.dailyTokens = make(map[string]int64)
	}
	for day := range c.dailyTokens {
		if day < oldest {
			delete(c.dailyTokens, day)
		}
	}
	c.dailyTokens[date] += value
}
