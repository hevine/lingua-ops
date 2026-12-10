package deploy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
)

func testConfig() config.Config {
	return config.Config{
		DeployDryRun:  true,
		DeployTimeout: 10 * time.Minute,
	}
}

func fullTarget() domain.DeployTarget {
	return domain.DeployTarget{
		ID:      "aliyun-hk",
		Name:    "测试目标",
		Host:    "47.1.2.3",
		User:    "root",
		Port:    22,
		AppDir:  "/opt/waiyu-baodian",
		Branch:  "main",
		RepoURL: "https://github.com/hevine/language-study-full-stack.git",
		Scope:   domain.DeployScope{Code: true, SDK: true, Data: true, Env: true},
		Sources: domain.DeploySources{
			RepoDir: "../waiyu-baodian",
			SDKRoot: "..",
			DataDir: "../waiyu-baodian/.data",
			EnvFile: "../waiyu-baodian/.env",
		},
	}
}

func TestValidateTargetRejectsInjection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.DeployTarget)
	}{
		{"host with semicolon", func(x *domain.DeployTarget) { x.Host = "1.2.3.4;rm -rf /" }},
		{"relative appDir", func(x *domain.DeployTarget) { x.AppDir = "opt/app" }},
		{"http repo", func(x *domain.DeployTarget) { x.RepoURL = "http://evil.example/x" }},
		{"shell in source path", func(x *domain.DeployTarget) { x.Sources.EnvFile = "../a&&whoami" }},
		{"bad app user", func(x *domain.DeployTarget) { x.AppUser = "root;id" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := fullTarget()
			tc.mutate(&target)
			if err := ValidateTarget(target); err == nil {
				t.Fatalf("expected rejection for %s", tc.name)
			}
		})
	}
	if err := ValidateTarget(fullTarget()); err != nil {
		t.Fatalf("valid target rejected: %v", err)
	}
}

func TestPlannedStepsFollowScope(t *testing.T) {
	full := PlannedSteps(domain.DeployScope{Code: true, SDK: true, Data: true, Env: true})
	if len(full) != 8 {
		t.Fatalf("full scope should have 8 stages, got %d", len(full))
	}
	codeOnly := PlannedSteps(domain.DeployScope{Code: true})
	if len(codeOnly) != 5 {
		t.Fatalf("code-only should have 5 stages (preflight/bootstrap-env/code/bootstrap/verify), got %d", len(codeOnly))
	}
	for _, s := range codeOnly {
		if s.Key == "sdk" || s.Key == "data" || s.Key == "env" {
			t.Fatalf("code-only scope must not include %s", s.Key)
		}
	}
	// A virgin ECS has no Node/user/dir: bootstrap-env must come before sdk.
	if full[1].Key != "bootstrap-env" {
		t.Fatalf("bootstrap-env must be the second stage, got %s", full[1].Key)
	}
	firstNonEnv := 2
	for firstNonEnv < len(full) && (full[firstNonEnv].Key == "sdk" || full[firstNonEnv].Key == "code") {
		firstNonEnv++
	}
	if firstNonEnv < len(full) && full[firstNonEnv].Key == "bootstrap-env" {
		t.Fatal("bootstrap-env must not run after sdk/code")
	}
}

func TestBootstrapEnvPreparesNodeUserAndDir(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	cmds, err := r.commandsFor("bootstrap-env", target, domain.DeployJob{Scope: target.Scope})
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 {
		t.Fatalf("expected 1 bootstrap-env command, got %d", len(cmds))
	}
	joined := strings.Join(cmds[0].args, " ")
	for _, want := range []string{"setup_24.x", "useradd", "waiyu", "mkdir -p /opt/waiyu-baodian", "chown"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("bootstrap-env missing %q: %s", want, joined)
		}
	}
}

func TestPreflightDoesNotHardFailOnMissingNode(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	cmds, err := r.commandsFor("preflight", target, domain.DeployJob{Scope: target.Scope})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmds[0].args, " ")
	if strings.Contains(joined, "node -p") || strings.Contains(joined, "-ge 24") {
		t.Fatal("preflight must not hard-check Node on a virgin ECS: " + joined)
	}
	if !strings.Contains(joined, "df -h") {
		t.Fatal("preflight should still check disk capacity")
	}
}

func TestSDKStageChecksBuiltArtifacts(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	cmds, err := r.commandsFor("sdk", target, domain.DeployJob{Scope: target.Scope})
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 9 { // 3 SDKs x (rsync + build + test -f)
		t.Fatalf("expected 9 sdk commands, got %d", len(cmds))
	}
	foundArtifactCheck := false
	for _, c := range cmds {
		joined := strings.Join(c.args, " ")
		if strings.Contains(joined, "test -f") && strings.Contains(joined, "/dist/") {
			foundArtifactCheck = true
		}
	}
	if !foundArtifactCheck {
		t.Fatal("SDK dist artifact check missing — this is the #1 deployment pitfall")
	}
	for _, mod := range sdkModules {
		found := false
		for _, c := range cmds {
			if strings.Contains(strings.Join(c.args, " "), mod.dir) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("SDK %s not shipped", mod.dir)
		}
	}
}

func TestDataStageUsesConsistentSnapshot(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	cmds, err := r.commandsFor("data", target, domain.DeployJob{Scope: target.Scope})
	if err != nil {
		t.Fatal(err)
	}
	var joined strings.Builder
	for _, c := range cmds {
		joined.WriteString(c.name + " " + strings.Join(c.args, " ") + "\n")
	}
	text := joined.String()
	if !strings.Contains(text, ".backup") {
		t.Fatal("data stage must use sqlite3 .backup instead of copying app.db with live WAL")
	}
	if !strings.Contains(text, "--exclude app.db") {
		t.Fatal("rsync must exclude the live db and its WAL")
	}
	if !strings.Contains(text, "waiyu:waiyu") {
		t.Fatal("data dir must be chowned to the service user")
	}
}

func TestDryRunRehearsalNeverExecutes(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	job := domain.DeployJob{Scope: target.Scope, DryRun: true}
	for _, step := range PlannedSteps(target.Scope) {
		_, output, err := r.RunStage(context.Background(), step.Key, target, job)
		if err != nil {
			t.Fatalf("dry-run stage %s failed: %v", step.Key, err)
		}
		if !strings.Contains(output, "DRY-RUN") {
			t.Fatalf("dry-run stage %s produced no rehearsal output: %s", step.Key, output)
		}
	}
}

func TestBootstrapChosenForFullRun(t *testing.T) {
	r := New(testConfig())
	target := normalizeTarget(fullTarget())
	cmds, err := r.commandsFor("bootstrap", target, domain.DeployJob{Scope: target.Scope})
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, c := range cmds {
		joined += c.name + " " + strings.Join(c.args, " ") + "\n"
	}
	if !strings.Contains(joined, "bootstrap-aliyun-hk.sh") {
		t.Fatal("full deployment must call the repo's bootstrap script")
	}
	// GitHub clone ships a trimmed deploy/; bootstrap assets must be re-synced
	// from the local repo, otherwise every fresh ECS fails at this stage.
	if !strings.Contains(joined, "scp") || !strings.Contains(joined, "nginx.conf") ||
		!strings.Contains(joined, "waiyu-baodian.service") {
		t.Fatal("bootstrap must re-sync deploy assets missing from the GitHub clone")
	}
	codeOnly := domain.DeployScope{Code: true}
	cmds, err = r.commandsFor("bootstrap", target, domain.DeployJob{Scope: codeOnly})
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 || !strings.Contains(strings.Join(cmds[0].args, " "), "deploy.sh") {
		t.Fatal("code-only deployment must call deploy.sh")
	}
}
