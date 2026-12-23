package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rss-ai/internal/config"
	"rss-ai/internal/database"
)

func TestHealthEndpoint(t *testing.T) {
	router := NewRouter()
	server := httptest.NewServer(router)

	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestReadyEndpoint(t *testing.T) {
	router := NewRouter()
	server := httptest.NewServer(router)

	resp, err := http.Get(server.URL + "/ready")
	if err != nil {
		t.Fatalf("GET /ready error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestListFeedsEndpoint(t *testing.T) {
	router := NewRouter()
	server := httptest.NewServer(router)

	resp, err := http.Get(server.URL + "/api/feeds")
	if err != nil {
		t.Fatalf("GET /api/feeds error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestCreateFeedEndpoint(t *testing.T) {
	router := NewRouter()
	server := httptest.NewServer(router)

	resp, err := http.Post(server.URL+"/api/feeds", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /api/feeds error: %v", err)
	}
	defer resp.Body.Close()

	// 应该返回 400 因为没有 body
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestNotFoundEndpoint(t *testing.T) {
	router := NewRouter()
	server := httptest.NewServer(router)

	resp, err := http.Get(server.URL + "/nonexistent")
	if err != nil {
		t.Fatalf("GET /nonexistent error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestRouterGrouping(t *testing.T) {
	router := NewRouter()

	// 验证路由器已创建
	if router == nil {
		t.Error("NewRouter should not return nil")
	}
}

func TestSaveConfigToFileServerPassword(t *testing.T) {
	oldCfg, oldPath := appConfig, configFilePath
	defer func() { appConfig, configFilePath = oldCfg, oldPath }()

	base := "server:\n  host: \"127.0.0.1\"\n  port: 8080\n\ndatabase:\n  path: \"./data/rss.db\"\n\npush:\n  email:\n    password: \"smtp-pass\"\n"

	t.Run("server段无password行则插入", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
			t.Fatal(err)
		}
		appConfig = &config.Config{}
		appConfig.Server.Password = "new-pass"
		appConfig.Push.Email.Password = "smtp-pass" // 与文件现值一致，避免既有 email 段更新逻辑干扰断言
		configFilePath = path
		if err := saveConfigToFile(); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(path)
		s := string(out)
		if !strings.Contains(s, "server:\n  password: \"new-pass\"\n") {
			t.Errorf("password 未正确插入 server 段:\n%s", s)
		}
		if !strings.Contains(s, "password: \"smtp-pass\"") {
			t.Errorf("email password 被误改:\n%s", s)
		}
	})

	t.Run("server段已有password行则行内更新", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := "server:\n  host: \"0.0.0.0\"\n  password: \"old\"\ndatabase:\n  path: \"/data/rss.db\"\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		appConfig = &config.Config{}
		appConfig.Server.Password = ""
		configFilePath = path
		if err := saveConfigToFile(); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(path)
		s := string(out)
		if !strings.Contains(s, "password: \"\"") || strings.Contains(s, "\"old\"") {
			t.Errorf("password 未正确更新为空:\n%s", s)
		}
		// reader_password 行会被一并补插（新行为），按行首精确断言 password 不重复
		if strings.Count(s, "\n  password:") != 1 || strings.Count(s, "\n  reader_password:") != 1 {
			t.Errorf("password/reader_password 行数异常:\n%s", s)
		}
	})

	t.Run("push段无dingtalk子段则插入", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := "server:\n  password: \"x\"\n\npush:\n  email:\n    password: \"smtp-pass\"\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		appConfig = &config.Config{}
		appConfig.Push.DingTalk.Enabled = true
		appConfig.Push.DingTalk.WebhookURL = "https://oapi.dingtalk.com/robot/send?access_token=tok"
		appConfig.Push.DingTalk.Secret = "SEC123"
		configFilePath = path
		if err := saveConfigToFile(); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(path)
		s := string(out)
		// 应插入 push 段内（缩进子段），而非顶级段
		if !strings.Contains(s, "push:\n  dingtalk:\n    enabled: true\n") {
			t.Errorf("dingtalk 子段未插入 push 段:\n%s", s)
		}
		if strings.Count(s, "dingtalk:") != 1 {
			t.Errorf("dingtalk 段出现多次:\n%s", s)
		}
		if !strings.Contains(s, "secret: \"SEC123\"") {
			t.Errorf("dingtalk secret 未写入:\n%s", s)
		}
	})
}

func TestSaveConfigToFileLLMFallback(t *testing.T) {
	oldCfg, oldPath := appConfig, configFilePath
	defer func() { appConfig, configFilePath = oldCfg, oldPath }()

	t.Run("llm段无fallback子段则插入完整块", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := "ai:\n    llm:\n        model: \"main\"\n        timeout: 60s\n    embedding:\n        model: \"emb\"\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		appConfig = &config.Config{}
		appConfig.AI.LLM.Model = "main"
		appConfig.AI.LLM.Fallback = config.LLMFallbackConfig{BaseURL: "https://b.com/v1", APIKey: "bk", Model: "backup"}
		appConfig.AI.Embedding.Model = "emb" // 与文件现值一致，避免既有 embedding 段更新逻辑干扰断言
		configFilePath = path
		if err := saveConfigToFile(); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(path)
		s := string(out)
		want := "        model: \"main\"\n" +
			"        fallback:\n" +
			"          base_url: \"https://b.com/v1\"\n" +
			"          api_key: \"bk\"\n" +
			"          model: \"backup\"\n"
		if !strings.Contains(s, want) {
			t.Errorf("fallback 子段未按缩进插入:\n%s", s)
		}
		if !strings.Contains(s, "        timeout: 60s") {
			t.Errorf("timeout 行受影响:\n%s", s)
		}
	})

	t.Run("llm段已有fallback子段则行内更新", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := "ai:\n  llm:\n    model: \"main\"\n    base_url: \"https://a.com/v1\"\n    fallback:\n      base_url: \"https://old.com/v1\"\n      api_key: \"oldk\"\n      model: \"old\"\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		appConfig = &config.Config{}
		appConfig.AI.LLM.Model = "main"
		appConfig.AI.LLM.BaseURL = "https://a.com/v1"
		appConfig.AI.LLM.Fallback = config.LLMFallbackConfig{BaseURL: "https://new.com/v1", APIKey: "newk", Model: "new"}
		configFilePath = path
		if err := saveConfigToFile(); err != nil {
			t.Fatal(err)
		}
		out, _ := os.ReadFile(path)
		s := string(out)
		if !strings.Contains(s, "base_url: \"https://new.com/v1\"") || strings.Contains(s, "old.com") || strings.Contains(s, "\"old\"") {
			t.Errorf("fallback 子段未正确更新:\n%s", s)
		}
		if strings.Count(s, "fallback:") != 1 || strings.Count(s, "base_url:") != 2 {
			t.Errorf("行数异常:\n%s", s)
		}
	})
}

func TestFetchModels(t *testing.T) {
	// 模拟 OpenAI 兼容 /models 接口
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"data": []map[string]string{{"id": "model-a"}, {"id": "model-b"}},
		})
	}))
	defer srv.Close()

	router := NewRouter()
	ts := httptest.NewServer(router)
	defer ts.Close()

	// 正常拉取
	resp, err := http.Post(ts.URL+"/api/settings/models", "application/json",
		strings.NewReader(`{"base_url":"`+srv.URL+`/v1","api_key":"k"}`))
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Success bool     `json:"success"`
		Models  []string `json:"models"`
		Message string   `json:"message"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()
	if !result.Success || len(result.Models) != 2 || result.Models[0] != "model-a" {
		t.Errorf("FetchModels = %+v, want 2 models", result)
	}

	// 缺参数
	resp2, err := http.Post(ts.URL+"/api/settings/models", "application/json",
		strings.NewReader(`{"base_url":""}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp2.StatusCode)
	}
}

func TestCleanupDataVectorsAndCache(t *testing.T) {
	db, err := database.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	oldDB := appDB
	appDB = db
	defer func() { appDB = oldDB }()

	if _, err := db.Exec("INSERT INTO feeds (title, url) VALUES ('f', 'http://example.com/rss')"); err != nil {
		t.Fatal(err)
	}
	vec := []byte("[0.1,0.2]")
	oldFetched := time.Now().UTC().AddDate(0, 0, -40).Format("2006-01-02 15:04:05")
	newFetched := time.Now().UTC().Format("2006-01-02 15:04:05")
	for _, a := range []struct {
		link, fetched string
	}{
		{"http://example.com/old", oldFetched},
		{"http://example.com/new", newFetched},
	} {
		if _, err := db.Exec(`INSERT INTO articles (feed_id, title, link, fetched_at, embedding, summary_embedding)
			VALUES (1, ?, ?, ?, ?, ?)`, a.link, a.link, a.fetched, vec, vec); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Unix()
	if _, err := db.Exec(`INSERT INTO llm_cache (key_hash, result, model, task_type, created_at, expires_at)
		VALUES ('expired', '[0.1]', '', '', ?, ?), ('fresh', '[0.2]', '', '', ?, ?)`,
		now-7200, now-3600, now, now+3600); err != nil {
		t.Fatal(err)
	}

	call := func(values url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/data/cleanup", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		CleanupData(rec, req)
		return rec
	}

	count := func(query string) int {
		var n int
		if err := db.SQL().QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// 非法 days 必须拒绝，不拼进 SQL
	if rec := call(url.Values{"type": {"old_articles"}, "days": {"30; DROP TABLE articles"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid days status = %d, want 400", rec.Code)
	}

	// 清理 30 天前的文章：行与两个向量列一并删除，过期缓存清理、未过期保留
	if rec := call(url.Values{"type": {"old_articles"}, "days": {"30"}}); rec.Code != http.StatusOK {
		t.Fatalf("old_articles status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := count("SELECT COUNT(*) FROM articles"); got != 1 {
		t.Fatalf("articles left = %d, want 1", got)
	}
	if got := count("SELECT COUNT(embedding) FROM articles"); got != 1 {
		t.Fatalf("embedding left = %d, want 1", got)
	}
	if got := count("SELECT COUNT(summary_embedding) FROM articles"); got != 1 {
		t.Fatalf("summary_embedding left = %d, want 1", got)
	}
	if got := count("SELECT COUNT(*) FROM llm_cache WHERE key_hash='expired'"); got != 0 {
		t.Fatalf("expired cache left = %d, want 0", got)
	}
	if got := count("SELECT COUNT(*) FROM llm_cache WHERE key_hash='fresh'"); got != 1 {
		t.Fatalf("fresh cache left = %d, want 1", got)
	}

	// 清理向量缓存：两个向量列都要清空
	if rec := call(url.Values{"type": {"embeddings"}}); rec.Code != http.StatusOK {
		t.Fatalf("embeddings status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := count("SELECT COUNT(embedding) FROM articles"); got != 0 {
		t.Fatalf("embedding after clear = %d, want 0", got)
	}
	if got := count("SELECT COUNT(summary_embedding) FROM articles"); got != 0 {
		t.Fatalf("summary_embedding after clear = %d, want 0", got)
	}
}
