package store

import (
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// defaultServices is the architecture blueprint of 外语学习宝典. It ships as the
// seeded registry so the console is immediately meaningful; replace the cwd /
// repo / command fields with real values when wiring actual processes.
func defaultServices() []domain.Service {
	now := time.Now().AddDate(0, 0, -14)
	list := []domain.Service{
		def("nginx-edge", "边缘接入网关", domain.KindEdge, "接入层", 0, 443, []string{"gateway-api"},
			"TLS 终止、静态资源、/ws 升级转发；对外唯一入口", "P0", "nginx"),
		def("gateway-api", "统一 API 网关", domain.KindBackend, "业务中台", 1, 8080,
			[]string{"user-service", "content-service", "practice-service", "progress-service", "order-service", "redis-cache"},
			"BFF 聚合层，鉴权、限流、参数校验与业务服务编排", "P0", "Go"),
		def("user-service", "用户与权益服务", domain.KindBackend, "业务中台", 2, 8101,
			[]string{"postgres-main", "redis-cache"},
			"账号、登录态、会员权益与学习目标", "P0", "Go"),
		def("content-service", "课程内容服务", domain.KindBackend, "业务中台", 2, 8102,
			[]string{"postgres-main", "minio-oss"},
			"课文、词库、题库与音频资源元数据", "P0", "Go"),
		def("practice-service", "练习与口语作业", domain.KindBackend, "业务中台", 2, 8103,
			[]string{"asr-gateway", "llm-orchestrator", "postgres-main"},
			"听说读写练习提交、批改编排与错题归集", "P0", "Go"),
		def("progress-service", "学习进度服务", domain.KindBackend, "业务中台", 2, 8104,
			[]string{"postgres-main", "redis-cache"},
			"学习时长、连续打卡、复习曲线计算", "P1", "Go"),
		def("order-service", "支付与订单", domain.KindBackend, "业务中台", 2, 8105,
			[]string{"postgres-main", "notify-worker"},
			"课程购买、订阅续费、退款与对账", "P1", "Java"),
		def("notify-worker", "消息触达 Worker", domain.KindWorker, "业务中台", 2, 0,
			[]string{"redis-cache"},
			"站内信、学习提醒、支付回调异步消费", "P2", "Go"),
		def("asr-gateway", "语音识别网关", domain.KindASR, "智能语音", 3, 8300,
			[]string{"asr-stream", "pron-score"},
			"WebSocket 音频接入、分片路由、结果回写", "P0", "Go"),
		def("asr-stream", "流式识别引擎", domain.KindASR, "智能语音", 3, 8301,
			[]string{"redis-cache", "minio-oss"},
			"SenseVoice/FunASR 流式解码，RTF 实时率核心指标", "P0", "Python"),
		def("pron-score", "发音评测服务", domain.KindASR, "智能语音", 3, 8302,
			[]string{"redis-cache"},
			"GOP 音素级打分、流利度与重音评估", "P0", "Python"),
		def("tts-service", "语音合成服务", domain.KindModel, "模型推理", 3, 8210,
			[]string{"minio-oss"},
			"CosyVoice 多音色合成，缓存命中音频直出", "P1", "Python"),
		def("llm-orchestrator", "大模型编排层", domain.KindModel, "模型推理", 3, 8200,
			[]string{"tutor-llm", "translate-model", "grammar-checker", "redis-cache"},
			"Prompt 组装、工具调用、多模型路由与降级", "P0", "Python"),
		def("tutor-llm", "AI 口语陪练模型", domain.KindModel, "模型推理", 3, 8201, nil,
			"Qwen2.5-7B-Instruct vLLM 推理，独占 GPU0", "P0", "vLLM"),
		def("translate-model", "翻译模型服务", domain.KindModel, "模型推理", 3, 8202, nil,
			"中英互译 CTranslate2 INT8，批量低延迟", "P1", "CT2"),
		def("grammar-checker", "语法批改模型", domain.KindModel, "模型推理", 3, 8203, nil,
			"作文语法纠错与改写建议", "P1", "ONNX"),
		def("postgres-main", "主数据库", domain.KindStorage, "数据与中间件", 4, 5432, nil,
			"PostgreSQL 16 主库，业务数据唯一事实源", "P0", "Postgres"),
		def("redis-cache", "缓存与队列", domain.KindStorage, "数据与中间件", 4, 6379, nil,
			"会话、热词、ASR 分片缓冲与限流计数", "P0", "Redis"),
		def("minio-oss", "对象存储", domain.KindStorage, "数据与中间件", 4, 9000, nil,
			"用户录音、合成音频与导出文件", "P1", "MinIO"),
	}

	versions := map[string]string{
		"tutor-llm":         "v3.8.2",
		"asr-stream":        "v3.8.1",
		"gateway-api":       "v3.8.1",
		"practice-service":  "v3.8.0",
		"pron-score":        "v3.7.9",
		"llm-orchestrator":  "v3.8.1",
		"content-service":   "v3.8.0",
		"nginx-edge":        "v3.8.1",
	}
	for i := range list {
		s := &list[i]
		s.Mode = domain.ModeDemo
		s.Owner = ownerFor(s.Kind)
		s.Version = versions[s.ID]
		if s.Version == "" {
			s.Version = "v3.8.0"
		}
		s.Cwd = "/Users/zhua/Projects/lingua/" + s.ID
		s.RepoURL = "git@git.pcxx.internal:lingua/" + s.ID + ".git"
		s.Branch = "main"
		s.HealthPath = "/healthz"
		s.CreatedAt = now
		s.UpdatedAt = now
	}
	return list
}

func def(id, name string, kind domain.Kind, group string, tier, port int, deps []string, desc string, tags ...string) domain.Service {
	if deps == nil {
		deps = []string{}
	}
	return domain.Service{
		ID:          id,
		Name:        name,
		Kind:        kind,
		Group:       group,
		Description: desc,
		Tier:        tier,
		Port:        port,
		DependsOn:   deps,
		Tags:        tags,
	}
}

func ownerFor(kind domain.Kind) string {
	switch kind {
	case domain.KindASR:
		return "语音算法组"
	case domain.KindModel:
		return "模型平台组"
	case domain.KindStorage, domain.KindEdge:
		return "基础架构组"
	case domain.KindWorker:
		return "业务研发组"
	default:
		return "业务研发组"
	}
}

// seedReleases gives the delivery view real history on first boot.
func seedReleases() []domain.Release {
	now := time.Now()
	mk := func(id, svc, svcName, ver, prev, env, status, commit, author, note string, start time.Time, steps []domain.ReleaseStep) domain.Release {
		r := domain.Release{
			ID: id, ServiceID: svc, ServiceName: svcName, Version: ver, PrevVersion: prev,
			Env: env, Status: status, Commit: commit, Author: author, Note: note,
			StartedAt: start, Steps: steps,
		}
		if status == "succeeded" || status == "failed" {
			fin := start.Add(6 * time.Minute)
			r.FinishedAt = &fin
		}
		return r
	}


	base := now.Add(-26 * time.Hour)
	steps1 := []domain.ReleaseStep{
		{Key: "build", Label: "构建镜像", Status: "success", Detail: "sha-9f3c1a → lingua/tutor-llm:" + "v3.8.2", DurationMs: 96000},
		{Key: "test", Label: "单元测试", Status: "success", Detail: "214 passed, 0 failed", DurationMs: 41000},
		{Key: "canary", Label: "灰度 10%", Status: "success", Detail: "TTFT P95 312ms, 错误率 0.2%", DurationMs: 240000},
		{Key: "rollout", Label: "全量发布", Status: "success", Detail: "4/4 实例已更新", DurationMs: 128000},
		{Key: "verify", Label: "健康校验", Status: "success", Detail: "探针通过 · GPU 显存 8.1GiB/12GiB", DurationMs: 18000},
	}
	steps2 := []domain.ReleaseStep{
		{Key: "build", Label: "构建镜像", Status: "success", Detail: "sha-71ab20 → lingua/asr-stream:v3.8.1", DurationMs: 88000},
		{Key: "test", Label: "单元测试", Status: "success", Detail: "96 passed, 0 failed", DurationMs: 33000},
		{Key: "canary", Label: "灰度 10%", Status: "failed", Detail: "RTF 0.94 超过阈值 0.6，自动中止", DurationMs: 76000},
		{Key: "rollback", Label: "自动回滚", Status: "success", Detail: "已回退至 v3.8.0", DurationMs: 42000},
	}
	steps3 := []domain.ReleaseStep{
		{Key: "build", Label: "构建镜像", Status: "success", Detail: "sha-2c8de4 → lingua/gateway-api:v3.8.1", DurationMs: 62000},
		{Key: "test", Label: "单元测试", Status: "success", Detail: "318 passed, 0 failed", DurationMs: 51000},
		{Key: "canary", Label: "灰度 10%", Status: "success", Detail: "P99 88ms, 无 5xx 增量", DurationMs: 210000},
		{Key: "rollout", Label: "全量发布", Status: "success", Detail: "6/6 实例已更新", DurationMs: 94000},
		{Key: "verify", Label: "健康校验", Status: "success", Detail: "探针通过", DurationMs: 12000},
	}

	return []domain.Release{
		mk("rel-20261122-01", "tutor-llm", "AI 口语陪练模型", "v3.8.2", "v3.8.1", "prod", "succeeded",
			"9f3c1a2", "陈一鸣", "切换到 vLLM 0.9 连续批处理，TTFT 下降 18%", now.Add(-3*time.Hour), steps1),
		mk("rel-20261121-03", "asr-stream", "流式识别引擎", "v3.8.1", "v3.8.0", "prod", "rolled_back",
			"71ab207", "林可", "流式分片调优，灰度 RTF 超标已回滚", base, steps2),
		mk("rel-20261121-02", "gateway-api", "统一 API 网关", "v3.8.1", "v3.8.0", "prod", "succeeded",
			"2c8de41", "赵星", "补齐 BFF 限流与幂等键", base.Add(-5*time.Hour), steps3),
	}
}


// seedEvents gives the activity feed a believable first screen before any real
// operation happens. They are in-memory only and never written back to disk.
func seedEvents() []domain.Event {
	now := time.Now()
	at := func(hoursAgo float64) time.Time {
		return now.Add(-time.Duration(hoursAgo * float64(time.Hour)))
	}
	type row struct {
		svc, name, typ, sev, msg string
		hoursAgo                float64
	}
	rows := []row{
		{"nginx-edge", "边缘接入网关", "service.start", domain.SeverityInfo, "边缘接入网关 配置热重载完成，证书剩余 68 天", 9.4},
		{"gateway-api", "统一 API 网关", "release.deployed", domain.SeverityInfo, "统一 API 网关 已发布 v3.8.1（prod）", 8.6},
		{"asr-stream", "流式识别引擎", "service.degraded", domain.SeverityWarning, "流式识别引擎 RTF 0.94 超过 SLO 0.6，已自动限流", 6.2},
		{"asr-stream", "流式识别引擎", "release.rolled_back", domain.SeverityWarning, "流式识别引擎 已回滚至 v3.8.0", 5.9},
		{"asr-stream", "流式识别引擎", "service.recovered", domain.SeverityInfo, "流式识别引擎 已恢复正常，RTF 回落至 0.31", 5.4},
		{"pron-score", "发音评测服务", "service.degraded", domain.SeverityWarning, "发音评测服务 健康检查连续 3 次超时", 3.8},
		{"pron-score", "发音评测服务", "service.recovered", domain.SeverityInfo, "发音评测服务 探针恢复，GPU 显存回落", 3.2},
		{"tutor-llm", "AI 口语陪练模型", "release.deployed", domain.SeverityInfo, "AI 口语陪练模型 已发布 v3.8.2（prod），TTFT -18%", 2.9},
		{"progress-service", "学习进度服务", "service.restart", domain.SeverityWarning, "学习进度服务 例行重启完成，学习曲线任务恢复", 1.6},
		{"redis-cache", "缓存与队列", "service.degraded", domain.SeverityWarning, "缓存与队列 P99 延迟 12ms，超过阈值 8ms", 0.7},
		{"tts-service", "语音合成服务", "service.start", domain.SeverityInfo, "语音合成服务 预热完成，音色模型已加载（8 个）", 0.4},
	}
	out := make([]domain.Event, 0, len(rows))
	for i, r := range rows {
		out = append(out, domain.Event{
			ID:          "evt-seed-" + string(rune('a'+i)),
			ServiceID:   r.svc,
			ServiceName: r.name,
			Type:        r.typ,
			Severity:    r.sev,
			Message:     r.msg,
			At:          at(r.hoursAgo),
		})
	}
	return out
}
