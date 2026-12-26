// 资源域准入：按「厂商 × 模型类型」二维隔离，类型内部再做快慢分离。
//
// 设计约定（lingua-ops / languageTV / 外语考证宝典三项目统一）：
//
//	lockKey = "${vendor}:${modelType}"                 // 二维，类型层必选
//	lockKey = "${vendor}:${modelType}:${modelId}"      // 性能差异大时细化到模型
//
// 同一厂商下 llm / image / tts / asr / video 争抢的是不同资源池
// （LLM 是流式长连接、生图是 GPU 显存/队列、TTS/ASR 是短高并发、视频是重异步任务），
// 因此绝不能共享同一把厂商级锁或信号量。
//
// 类型内部再分 fast/slow 两个独立信号量：慢模型（思考模型、海外长响应）
// 只占慢桶的小容量，不会饿死快桶；快桶的高频短请求也不会把视频/生图的
// 调度窗口占满。异步任务（生图/视频）只在「提交」这一刻持有许可，
// 提交返回 task_id 后立刻释放，轮询阶段不持任何调度锁。
package pool

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// LockKey 返回三项目统一约定的资源锁键字符串。
// modelID 为空时退化为二维 "${vendor}:${modelType}"。
func LockKey(vendor, modelType, modelID string) string {
	if modelID = strings.TrimSpace(modelID); modelID != "" {
		return fmt.Sprintf("%s:%s:%s", vendor, modelType, modelID)
	}
	return fmt.Sprintf("%s:%s", vendor, modelType)
}

// ResourceTier 是类型内部的快慢档位，各自拥有独立信号量。
type ResourceTier string

const (
	TierFast ResourceTier = "fast"
	TierSlow ResourceTier = "slow"
)

// SlowModelSuffixes / SlowModelNames 是慢模型判定规则。
// 命中任一即进 slow 桶（容量小，与快桶隔离）；也可由调用方显式指定 tier。
var (
	SlowModelNames = map[string]bool{
		"gemini-4-hydrogen": true,
		"gemini-helium":     true,
		"o1":                true,
		"o3":                true,
		"o3-mini":           true,
		"deepseek-r1":       true,
	}
	SlowModelSuffixes = []string{"-thinking", "-reasoner", "-r1", "-max", "-hydrogen", "-helium"}
)

// TierForModel 判定模型快慢档。默认 fast；显式名单或特征命中进 slow。
func TierForModel(modelType, model string) ResourceTier {
	lower := strings.ToLower(strings.TrimSpace(model))
	if SlowModelNames[lower] {
		return TierSlow
	}
	for _, suffix := range SlowModelSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return TierSlow
		}
	}
	// 视频和 3D 天然是分钟级重任务，无论模型名都走慢桶。
	if modelType == ModalityVideo || modelType == Modality3D {
		return TierSlow
	}
	return TierFast
}

// resourceCapacityFor 返回单个资源域（vendor:modelType:tier）的并发上限。
// 快慢分离：慢桶永远比快桶小；不同模态按各自的瓶颈资源定容量。
func resourceCapacityFor(modelType string, tier ResourceTier) int {
	if tier == TierSlow {
		if modelType == ModalityImage {
			return 2 // 生图队列可同时提交 2 个，轮询不占锁
		}
		return 1
	}
	switch modelType {
	case ModalityLLM, ModalityOmni:
		return 4
	case ModalityTTS, ModalityASR, ModalityEmbedding, ModalityReranker:
		return 8
	case ModalityImage:
		return 2
	case ModalityVideo, Modality3D:
		return 1
	default:
		return 4
	}
}

type resourceKey struct {
	vendor    string
	modelType string
	tier      ResourceTier
}

func (k resourceKey) String() string {
	return fmt.Sprintf("%s:%s:%s", k.vendor, k.modelType, k.tier)
}

type resourceGate struct {
	key      resourceKey
	capacity int
	sem      chan struct{}
}

func (g *resourceGate) tryAcquire() (func(), bool) {
	select {
	case g.sem <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-g.sem }) }, true
	default:
		return nil, false
	}
}

// acquire 排队获取许可，供异步任务「提交」阶段使用（阻塞仅在提交窗口内）。
func (g *resourceGate) acquire() func() {
	g.sem <- struct{}{}
	var once sync.Once
	return func() { once.Do(func() { <-g.sem }) }
}

// ResourceLimiter 是资源域信号量表：不同 (vendor, modelType, tier) 完全独立。
type ResourceLimiter struct {
	gates sync.Map // map[resourceKey]*resourceGate
}

func (l *ResourceLimiter) gate(vendor, modelType string, tier ResourceTier) *resourceGate {
	if modelType == "" {
		modelType = ModalityLLM
	}
	if tier == "" {
		tier = TierForModel(modelType, "")
	}
	key := resourceKey{vendor: vendor, modelType: modelType, tier: tier}
	v, _ := l.gates.LoadOrStore(key, &resourceGate{
		key:      key,
		capacity: resourceCapacityFor(modelType, tier),
		sem:      make(chan struct{}, resourceCapacityFor(modelType, tier)),
	})
	return v.(*resourceGate)
}

// TryAcquire 非阻塞申请资源域许可（用于测通等需要快速失败的场景）。
func (l *ResourceLimiter) TryAcquire(vendor, modelType, model string) (func(), bool) {
	return l.gate(vendor, modelType, TierForModel(modelType, model)).tryAcquire()
}

// AcquireSubmit 为异步任务（生图/视频）申请「提交瞬间」的并发配额。
// 调用方必须在 HTTP 提交返回后立即调用返回的 release，轮询阶段不持锁。
func (l *ResourceLimiter) AcquireSubmit(vendor, modelType, model string) func() {
	return l.gate(vendor, modelType, TierForModel(modelType, model)).acquire()
}

// GateInfo 供面板/诊断接口查看当前资源域水位（只读快照），按 key 排序保证前端渲染稳定。
func (l *ResourceLimiter) GateInfo() []map[string]any {
	out := []map[string]any{}
	l.gates.Range(func(_, v any) bool {
		g := v.(*resourceGate)
		out = append(out, map[string]any{
			"key":      g.key.String(),
			"vendor":   g.key.vendor,
			"type":     g.key.modelType,
			"tier":     string(g.key.tier),
			"capacity": g.capacity,
			"inUse":    len(g.sem),
		})
		return true
	})
	sort.Slice(out, func(i, j int) bool {
		return fmt.Sprint(out[i]["key"]) < fmt.Sprint(out[j]["key"])
	})
	return out
}
