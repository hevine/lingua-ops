// Package sim produces plausible telemetry for services registered in demo mode.
// Everything is deterministic per (service, day) so the console stays coherent
// across restarts, and every sample is tagged dataSource=sim so the UI can label
// it honestly instead of pretending it is production data.
package sim

import (
	"fmt"
	"strings"
	"hash/fnv"
	"math"
	"math/rand"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// Profile describes the resource fingerprint of a workload class.
type Profile struct {
	BaseCPU     float64
	CPUVar      float64
	BaseMemMB   float64
	MemVarMB    float64
	Threads     int
	LatencyMs   int
	ErrRatePct  float64
	MemLimitMB  float64
}

// serviceScale derives a stable per-instance multiplier from the service id, so
// two services of the same kind do not report byte-identical footprints. Real
// fleets differ by build size, cache warmth and replica count; without this every
// backend would land on the same number and the console would look fabricated.
func serviceScale(id string) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return 0.74 + float64(h.Sum32()%1000)/1000*0.62 // 0.74 – 1.36
}

// ProfileForScaled derives the workload fingerprint in the units the fleet will
// actually report. memScale lets a small host run the same blueprint without the
// demo fleet claiming more RAM than the machine has; because it is baked into the
// profile (base, variance and limit alike) every derived number stays coherent.
func ProfileForScaled(s domain.Service, memScale float64) Profile {
	p := profileClass(s)
	// Provision each instance with its own headroom. A single class-wide limit makes
	// every replica sit at the same fraction of quota, so the memory rule either
	// fires for the whole fleet or for none of it — neither is a useful signal.
	if p.BaseMemMB > 0 {
		q := 1.28 + float64(hashOf(s.ID+"|quota")%1000)/1000*0.5 // limit = 1.28–1.78x footprint
		p.MemLimitMB = p.BaseMemMB * q
	}
	if memScale > 0 && memScale != 1 {
		p.BaseMemMB *= memScale
		p.MemVarMB *= memScale
		p.MemLimitMB *= memScale
	}
	return p
}

// ProfileFor derives a stable profile from the service identity at full scale.
func ProfileFor(s domain.Service) Profile { return ProfileForScaled(s, 1) }

func profileClass(s domain.Service) Profile {
	var p Profile
	switch s.Kind {
	case domain.KindModel:
		p = Profile{BaseCPU: 34, CPUVar: 16, BaseMemMB: 6000, MemVarMB: 380, Threads: 64, LatencyMs: 320, ErrRatePct: 0.6, MemLimitMB: 12288}
	case domain.KindASR:
		p = Profile{BaseCPU: 22, CPUVar: 12, BaseMemMB: 3200, MemVarMB: 240, Threads: 32, LatencyMs: 140, ErrRatePct: 0.9, MemLimitMB: 8192}
	case domain.KindEdge:
		p = Profile{BaseCPU: 3.2, CPUVar: 2.4, BaseMemMB: 620, MemVarMB: 40, Threads: 12, LatencyMs: 6, ErrRatePct: 0.1, MemLimitMB: 1024}
	case domain.KindStorage:
		p = Profile{BaseCPU: 6.5, CPUVar: 4, BaseMemMB: 2400, MemVarMB: 160, Threads: 24, LatencyMs: 2, ErrRatePct: 0.05, MemLimitMB: 4096}
	case domain.KindWorker:
		p = Profile{BaseCPU: 2.4, CPUVar: 3, BaseMemMB: 700, MemVarMB: 60, Threads: 8, LatencyMs: 12, ErrRatePct: 0.3, MemLimitMB: 1024}
	default:
		p = Profile{BaseCPU: 7.5, CPUVar: 6, BaseMemMB: 1200, MemVarMB: 90, Threads: 16, LatencyMs: 42, ErrRatePct: 0.3, MemLimitMB: 2048}
	}

	// Spread the footprint per instance while keeping the class ordering intact.
	k := serviceScale(s.ID)
	p.BaseMemMB *= k
	p.BaseCPU *= 0.72 + k*0.24
	p.Threads = int(float64(p.Threads) * (0.8 + k*0.22))
	if p.Threads < 2 {
		p.Threads = 2
	}
	return p
}

// Diurnal scales load with the study-app daily curve: quiet at dawn, busy in the
// evening self-study window.
func Diurnal(t time.Time) float64 {
	h := float64(t.Hour()) + float64(t.Minute())/60
	base := 0.55 + 0.45*math.Sin((h-4)/24*2*math.Pi)
	evening := 0.35 * math.Exp(-math.Pow((h-20.5)/2.4, 2))
	return math.Max(0.18, base+evening)
}

// NextSample walks the previous sample with bounded noise, so charts look like a
// real time series instead of white noise. prev must be in the same units as the
// profile (i.e. the value this function returned last time) — mixing scaled and
// unscaled history makes the autoregressive term collapse onto the floor.
func NextSample(s domain.Service, prev *domain.MetricSample, now time.Time, r *rand.Rand, memScale float64) domain.MetricSample {
	p := ProfileForScaled(s, memScale)
	load := Diurnal(now)

	cpu := p.BaseCPU*load + r.NormFloat64()*p.CPUVar*0.5
	if prev != nil {
		cpu = prev.CPU*0.72 + cpu*0.28
	}
	cpu = clamp(cpu, 0.2, 99.4)

	mem := p.BaseMemMB*(1+0.12*load) + r.NormFloat64()*p.MemVarMB*0.35
	if prev != nil {
		mem = (float64(prev.Mem)/(1<<20))*0.86 + mem*0.14
	}
	mem = math.Max(mem, p.BaseMemMB*0.55)
	bytes := int64(mem * (1 << 20))

	threads := p.Threads + int(r.NormFloat64()*2) + int(load*4)
	if threads < 2 {
		threads = 2
	}

	return domain.MetricSample{
		T:         now.UnixMilli(),
		CPU:       round1(cpu),
		Mem:       bytes,
		MemPct:    round1(mem / p.MemLimitMB * 100),
		Threads:   threads,
		LatencyMs: int(float64(p.LatencyMs)/math.Max(load, 0.2)) + r.Intn(9),
		Status:    domain.StatusRunning,
	}
}

// Health simulates a probe result: mostly ok, occasionally slow.
// Health reports a probe result. A failed probe is always the consequence of an
// ongoing incident (failing=true). A service whose CPU, memory and dependencies
// are fine does not randomly time out every few minutes — modelling that made
// every one of the nineteen services flap to degraded and back around the clock,
// which turns the event stream into noise and trains operators to ignore it.
func Health(s domain.Service, now time.Time, r *rand.Rand, failing bool) domain.Health {
	p := ProfileFor(s)
	if failing {
		return domain.Health{State: "fail", Message: "健康检查超时（1.5s）", LatencyMs: 1500, CheckedAt: now}
	}
	lat := int(float64(p.LatencyMs)*0.25) + r.Intn(8) + 1
	return domain.Health{State: "ok", Message: "探针通过", LatencyMs: lat, CheckedAt: now}
}

// hashOf is a stable small integer for a key, used to give each instance its own
// quota and footprint without storing anything.
func hashOf(key string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return h.Sum32()
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func seedOf(parts ...string) int64 {	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
	}
	return int64(h.Sum64() & 0x7fffffffffffffff)
}

// ---- synthetic logs --------------------------------------------------------

var levelWeights = []struct {
	Level string
	W     int
}{
	{"INFO", 76}, {"WARN", 13}, {"ERROR", 5}, {"DEBUG", 6},
}

var messages = map[domain.Kind][]string{
	domain.KindBackend: {
		"GET /api/v1/lessons/%d 200 %dms user=u_%04d",
		"POST /api/v1/practice/submit 201 %dms accuracy=0.%d",
		"GET /api/v1/review/queue?size=20 200 %dms items=%d",
		"cache miss key=lesson:%d fallback=postgres",
		"upstream slow: progress-service %dms > 800ms budget",
		"context deadline exceeded calling content-service (retry 1/3)",
		"token refreshed for user=u_%04d ttl=1800s",
		"rate limit applied route=/api/v1/tts bucket=free",
	},
	domain.KindModel: {
		"infer model=qwen2.5-7b-instruct in=%d out=%d ttft=%dms tps=%.1f",
		"infer model=translate-ct2 src=zh tgt=en chars=%d latency=%dms",
		"kv-cache usage %d%% requests_queued=%d",
		"grammar-check tokens=%d issues=%d latency=%dms",
		"gpu0 util=%d%% mem=%.1fGiB temp=%dC",
		"batch_decode batch=%d seq_len=%d window=%d",
		"model warmup finished shards=4 took=%dms",
	},
	domain.KindASR: {
		"asr stream=ws-%04x audio=16k dur=%.1fs rtf=0.%d chars=%d",
		"vad silence_ratio=0.%d level=-%ddB trimmed=%dms",
		"pron score=%.1f fluency=%.1f gop_avg=0.%d phone_errors=%d",
		"asr partial seg=%d text_len=%d latency=%dms",
		"decode failed: audio too short (0.%ds) stream=ws-%04x",
		"endpoint detected silence=%dms finalize=%d",
	},
	domain.KindStorage: {
		"checkpoint complete lsn=%d flushed=%dMB",
		"slow query %dms rows=%d plan=seq_scan table=study_record",
		"connection pool active=%d idle=%d waiting=%d",
		"evicted %d keys memory=%dMB policy=lru",
		"replica lag %dms",
		"object put bucket=audio key=u_%04d/%d.webm size=%dKB",
	},
	domain.KindEdge: {
		`%s /api/v1/%s 200 %dms ua="LinguaStudy/3.%d"`,
		`%s /ws/asr 101 upgrade %dms conns=%d`,
		"upstream gateway-api connect %dms keepalive=on",
		"TLS handshake ok sni=api.lingua.local cipher=TLS_AES_128_GCM_SHA256",
		"client closed request status=499 bytes=%d",
	},
	domain.KindWorker: {
		"consume topic=notify.dispatch partition=%d offset=%d batch=%d",
		"job review.reminder user=u_%04d scheduled_at=%s",
		"retry attempt=%d job=%s backoff=%ds",
		"dead letter job=%s reason=upstream_unavailable",
		"cron daily-report generated rows=%d took=%dms",
	},
}

// GenerateDay returns the log stream of a service for a given day, truncated at
// `until`. The generator is seeded by (service, day) and walks timestamps
// forward, so calling it repeatedly yields a growing, consistent tail.
func GenerateDay(s domain.Service, day time.Time, until time.Time) []domain.LogLine {
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	dayEnd := dayStart.Add(24 * time.Hour)
	if until.After(dayEnd) {
		until = dayEnd
	}
	if !until.After(dayStart) {
		return nil
	}

	r := rand.New(rand.NewSource(seedOf(s.ID, dayStart.Format("2006-01-02"))))
	msgs := messages[s.Kind]
	if len(msgs) == 0 {
		msgs = messages[domain.KindBackend]
	}

	// Roughly one record every 6-14s during the day for chatty services.
	base := 9 * time.Second
	switch s.Kind {
	case domain.KindStorage, domain.KindEdge:
		base = 5 * time.Second
	case domain.KindWorker:
		base = 22 * time.Second
	case domain.KindModel:
		base = 7 * time.Second
	}

	out := make([]domain.LogLine, 0, 512)
	t := dayStart.Add(time.Duration(r.Intn(120)) * time.Second)
	for t.Before(until) {
		jitter := time.Duration(r.Float64() * float64(base) * 2.2)
		t = t.Add(base/2 + jitter)

		lvl := pickLevel(r)
		msg := format(msgs[r.Intn(len(msgs))], r)
		out = append(out, domain.LogLine{
			At:      t,
			Level:   lvl,
			Source:  sourceFor(s),
			Message: msg,
		})
		if len(out) > 20000 {
			break
		}
	}
	return out
}

func pickLevel(r *rand.Rand) string {
	total := 0
	for _, lw := range levelWeights {
		total += lw.W
	}
	n := r.Intn(total)
	for _, lw := range levelWeights {
		if n < lw.W {
			return lw.Level
		}
		n -= lw.W
	}
	return "INFO"
}

func sourceFor(s domain.Service) string {
	switch s.Kind {
	case domain.KindModel:
		return "engine"
	case domain.KindASR:
		return "stream"
	case domain.KindEdge:
		return "access"
	default:
		return "app"
	}
}

func format(tpl string, r *rand.Rand) string {
	kinds := verbs(tpl)
	args := make([]any, 0, len(kinds))
	for _, k := range kinds {
		args = append(args, valueFor(k, r))
	}
	return fmt.Sprintf(tpl, args...)
}

// verbs extracts the conversion character of every real verb, skipping the %%
// escape and any width/precision flags.
func verbs(tpl string) []byte {
	out := make([]byte, 0, 8)
	for i := 0; i < len(tpl); i++ {
		if tpl[i] != '%' {
			continue
		}
		if i+1 < len(tpl) && tpl[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		for j < len(tpl) && strings.ContainsRune("+-# 0123456789.", rune(tpl[j])) {
			j++
		}
		if j < len(tpl) {
			out = append(out, tpl[j])
		}
		i = j
	}
	return out
}

func valueFor(kind byte, r *rand.Rand) any {
	switch kind {
	case 's':
		choices := []string{"GET", "POST", "PUT", "DELETE"}
		return choices[r.Intn(len(choices))]
	case 'f':
		return 0.5 + r.Float64()*4
	case 'x':
		return r.Intn(0xffff)
	case 'd':
		if r.Intn(3) == 0 {
			return r.Intn(1400) + 1
		}
		return r.Intn(95) + 1
	}
	return 0
}
