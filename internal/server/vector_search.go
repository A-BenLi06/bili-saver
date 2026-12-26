package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type embeddingSettings struct {
	Base  string `json:"api_base"`
	Key   string `json:"api_key"`
	Model string `json:"model"`
}

// Query the same configured provider and model used to index video embeddings.
func (s *Server) handleVectorSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		errJSON(w, 400, errStr("请输入搜索内容"))
		return
	}
	var cfg embeddingSettings
	if s.Deps.Cfg.View().Plugins.Enabled {
		rows, err := s.Deps.St.ListPlugins()
		if err != nil {
			errJSON(w, 500, err)
			return
		}
		for _, row := range rows {
			if !row.Enabled || row.ID != "ai-search" {
				continue
			}
			var manifest struct {
				Config embeddingSettings `json:"config"`
			}
			if json.Unmarshal([]byte(row.ManifestJSON), &manifest) != nil {
				errJSON(w, 500, errStr("无法读取向量搜索配置"))
				return
			}
			cfg = manifest.Config
			if row.ConfigJSON != "" && json.Unmarshal([]byte(row.ConfigJSON), &cfg) != nil {
				errJSON(w, 500, errStr("无法读取向量搜索配置"))
				return
			}
			break
		}
	}
	if cfg.Base == "" || cfg.Model == "" {
		writeJSON(w, 200, map[string]any{"available": false, "items": []any{}, "note": "请启用并配置 ai-search 插件"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"input": q, "model": cfg.Model})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Base, "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		errJSON(w, 500, errStr("向量服务地址无效"))
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		errJSON(w, 502, errStr("无法连接向量服务"))
		return
	}
	defer resp.Body.Close()
	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result) != nil || len(result.Data) != 1 || len(result.Data[0].Embedding) == 0 {
		errJSON(w, 502, errStr("向量服务未返回有效结果"))
		return
	}
	vectors, err := s.Deps.St.ListVideoEmbeddings(cfg.Model)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	s.writeVectorMatches(w, "", cfg.Model, result.Data[0].Embedding, vectors)
}
