package plugin

// 事件总线 + 进程插件执行器。

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bili-saver/internal/archivepath"
	"bili-saver/internal/fileio"
	"bili-saver/internal/store"
)

// 事件名常量（collector/downloader 与此保持一致）。
const (
	EventVideoArchived    = "video.archived"
	EventVideoDiscovered  = "video.discovered"
	EventVideoDownloaded  = "video.downloaded"
	EventVideoGone        = "video.gone"
	EventCommentsResynced = "comments.resynced"
	EventSubtitleMissing  = "subtitle.missing"
	EventDailyTick        = "daily.tick"
	EventSearchQuery      = "search.query"
)

// Event 是派发给插件的事件载荷。
type Event struct {
	ID      int64          `json:"event_id,omitempty"`
	Event   string         `json:"event"`
	Payload map[string]any `json:"payload"`
	Config  map[string]any `json:"config"`
	Context Context        `json:"context"`
}

// Context 提供插件回写数据所需的连接信息。
type Context struct {
	DataDir string `json:"data_dir"`
	APIBase string `json:"api_base"`
	Token   string `json:"token"`
}

// op 是插件回传的一行 JSON 指令。
type op struct {
	Op     string          `json:"op"`
	Params json.RawMessage `json:"params"`
}

// Writer 把插件产物写入 derived 层。
type Writer interface {
	AddSummary(sm *store.Summary) error
	UpsertSubtitle(sub *store.Subtitle) error
	AddTags(bvid string, names []string, origin string) error
	AddRelation(r *store.Relation) error
	AddEmbedding(entityType, entityID, model string, vec []float32, origin string) error
}

// PluginRowStore 提供插件注册表读写。
type PluginStore interface {
	SyncPluginRegistry([]*store.PluginRow) error
	UpsertPlugin(p *store.PluginRow) error
	ListPlugins() ([]*store.PluginRow, error)
	SetPluginEnabled(id string, enabled bool) error
	SetPluginConfig(id, configJSON string) error
	AddPluginRun(r *store.PluginRun) error
}

// Bus 管理插件注册与事件派发。
type Bus struct {
	lifecycle    context.Context
	cancel       context.CancelFunc
	st           PluginStore
	writer       Writer
	dir          string
	log          *slog.Logger
	reloadMu     sync.Mutex
	mu           sync.RWMutex
	manifest     map[string]*Manifest
	ctx          Context
	asyncWG      sync.WaitGroup
	processSlots chan struct{}
	asyncSlots   chan struct{}
}

func NewBus(st PluginStore, writer Writer, dir string, log *slog.Logger, ctx Context) *Bus {
	if log == nil {
		log = slog.Default()
	}
	lifecycle, cancel := context.WithCancel(context.Background())
	return &Bus{lifecycle: lifecycle, cancel: cancel, st: st, writer: writer, dir: dir, log: log, manifest: map[string]*Manifest{}, ctx: ctx, processSlots: make(chan struct{}, 4), asyncSlots: make(chan struct{}, 16)}
}

// Reload 重新扫描插件目录并同步注册表。
func (b *Bus) Reload() error {
	b.reloadMu.Lock()
	defer b.reloadMu.Unlock()
	ms, errs := LoadAll(b.dir)
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	rows := make([]*store.PluginRow, 0, len(ms))
	next := map[string]*Manifest{}
	for _, m := range ms {
		body, err := json.Marshal(m)
		if err != nil {
			return err
		}
		rows = append(rows, &store.PluginRow{ID: m.ID, Version: m.Version, Enabled: true, ManifestJSON: string(body), ConfigJSON: "{}"})
		next[m.ID] = m
	}
	if err := b.st.SyncPluginRegistry(rows); err != nil {
		return fmt.Errorf("persist plugin registry: %w", err)
	}
	b.mu.Lock()
	b.manifest = next
	b.mu.Unlock()
	return nil
}

// Emit 同步派发事件给所有订阅且启用的插件（每个插件独立超时与审计）。
// 内部并发执行，等待全部结束后返回。
func (b *Bus) Emit(event string, payload map[string]any) {
	b.mu.RLock()
	var targets []*Manifest
	for _, m := range b.manifest {
		if !manifestSubscribes(m, event) {
			continue
		}
		targets = append(targets, m)
	}
	b.mu.RUnlock()
	if len(targets) == 0 {
		return
	}
	// 每个事件一次读取，同时获取启用状态与配置，避免每个插件重复扫表。
	rowsByID := map[string]*store.PluginRow{}
	rows, err := b.st.ListPlugins()
	if err != nil {
		b.log.Error("cannot read plugin registry", "event", event, "err", err)
		return
	}
	for _, r := range rows {
		rowsByID[r.ID] = r
	}
	var wg sync.WaitGroup
	for _, m := range targets {
		row := rowsByID[m.ID]
		if row == nil || !row.Enabled {
			continue
		}
		cfg := mergeConfig(m.Config, row.ConfigJSON)
		select {
		case b.processSlots <- struct{}{}:
		case <-b.lifecycle.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(m *Manifest, cfg map[string]any) {
			defer func() { <-b.processSlots }()
			defer wg.Done()
			b.runPlugin(m, event, payload, cfg)
		}(m, cfg)
	}
	wg.Wait()
}

// EmitAsync 异步派发，最多 16 个在途事件；满时背压而不丢失，Wait 等待完成。
func (b *Bus) EmitAsync(event string, payload map[string]any) {
	b.mu.RLock()
	subscribed := false
	for _, m := range b.manifest {
		if manifestSubscribes(m, event) {
			subscribed = true
			break
		}
	}
	b.mu.RUnlock()
	if !subscribed {
		return
	}
	select {
	case b.asyncSlots <- struct{}{}:
	case <-b.lifecycle.Done():
		return
	}
	b.asyncWG.Add(1)
	go func() {
		defer b.asyncWG.Done()
		defer func() { <-b.asyncSlots }()
		b.Emit(event, payload)
	}()
}

// Wait 等待所有异步派发完成（短生命周期进程退出前调用）。
func (b *Bus) Wait() { b.asyncWG.Wait() }

func manifestSubscribes(m *Manifest, event string) bool {
	for _, e := range m.Events {
		if e == event || e == "*" {
			return true
		}
	}
	return false
}

// runPlugin 启动插件进程，写事件 JSON，逐行读取 op 并执行。
func (b *Bus) runPlugin(m *Manifest, event string, payload map[string]any, cfg map[string]any) {
	start := time.Now()
	runErr := b.execPlugin(m, event, payload, cfg)
	dur := time.Since(start).Milliseconds()
	pr := &store.PluginRun{PluginID: m.ID, Event: event, DurationMs: dur, CreatedAt: store.Now()}
	if runErr != nil {
		pr.Error = runErr.Error()
		b.log.Warn("插件执行失败", "plugin", m.ID, "event", event, "err", runErr)
	} else {
		pr.Ok = true
	}
	if err := b.st.AddPluginRun(pr); err != nil {
		b.log.Error("cannot persist plugin audit", "plugin", m.ID, "event", event, "err", err)
	}
}

func mergeConfig(defaults map[string]any, persistedJSON string) map[string]any {
	var persisted map[string]any
	if persistedJSON == "" || persistedJSON == "{}" || json.Unmarshal([]byte(persistedJSON), &persisted) != nil || len(persisted) == 0 {
		return defaults
	}
	merged := make(map[string]any, len(defaults)+len(persisted))
	for k, v := range defaults {
		merged[k] = v
	}
	for k, v := range persisted {
		merged[k] = v
	}
	return merged
}

func (b *Bus) execPlugin(m *Manifest, event string, payload map[string]any, cfg map[string]any, delivery ...int64) error {
	ctx, cancel := context.WithTimeout(b.lifecycle, time.Duration(m.TimeoutSec)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.Entry[0], m.Entry[1:]...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = filepath.Join(b.dir, m.ID)
	// The line-JSON protocol is UTF-8, including Python redirected stdout on Windows.
	cmd.Env = m.processEnvironment()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stopPipeClose := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stopPipeClose()
	cmd.Stderr = &pluginStderr{b: b, id: m.ID}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动插件: %w", err)
	}

	ev := Event{Event: event, Payload: payload, Config: cfg, Context: b.ctx}
	if len(delivery) > 1 {
		ev.ID = delivery[1]
	}
	evJSON, _ := json.Marshal(ev)
	if _, err := stdin.Write(append(evJSON, '\n')); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	_ = stdin.Close()

	// 逐行读 op
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 32*1024), 64*1024*1024)
	var opErrors []error
	opFailureCount := 0
	recordFailure := func(err error) {
		opFailureCount++
		if len(opErrors) < 8 {
			opErrors = append(opErrors, err)
		}
	}
	opIndex := 0
	for sc.Scan() {
		opIndex++
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var o op
		if err := json.Unmarshal(line, &o); err != nil {
			if opFailureCount < 8 {
				b.log.Warn("插件输出无法解析", "plugin", m.ID)
			}
			recordFailure(err)
			continue
		}
		if len(delivery) > 0 {
			ctx = context.WithValue(ctx, deliveryContext{}, deliveryOperation{delivery[0], opIndex})
		}
		if err := b.applyOp(ctx, m, o); err != nil {
			recordFailure(err)
			if opFailureCount <= 8 {
				b.log.Warn("插件 op 执行失败", "plugin", m.ID, "op", o.Op, "err", err)
			}
		}
	}
	if err := sc.Err(); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("读取插件输出: %w", err)
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("插件超时（%ds）", m.TimeoutSec)
		}
		return waitErr
	}
	if opFailureCount > len(opErrors) {
		opErrors = append(opErrors, fmt.Errorf("%d additional plugin protocol failures", opFailureCount-len(opErrors)))
	}
	return errors.Join(opErrors...)
}

type pluginStderr struct {
	b  *Bus
	id string
}

func (p *pluginStderr) Write(d []byte) (int, error) {
	p.b.log.Info("插件日志", "plugin", p.id, "msg", string(d))
	return len(d), nil
}

// applyOp 执行插件回传的数据写入指令（只能写 derived 层）。
func (b *Bus) applyOp(ctx context.Context, m *Manifest, o op) error {
	origin := "plugin:" + m.ID
	switch o.Op {
	case "log":
		var p struct {
			Msg string `json:"msg"`
		}
		_ = json.Unmarshal(o.Params, &p)
		b.log.Info("插件", "plugin", m.ID, "msg", p.Msg)
		return nil
	case "save_summary":
		var p store.Summary
		if err := json.Unmarshal(o.Params, &p); err != nil {
			return err
		}
		if p.Bvid == "" {
			return fmt.Errorf("bvid 必填")
		}
		p.ID, p.Origin, p.CreatedAt = 0, origin, store.Now()
		if d, ok := ctx.Value(deliveryContext{}).(deliveryOperation); ok {
			p.DeliveryID = d.id
			p.OpIndex = d.index
		}
		if p.Generator == "" {
			p.Generator = origin
		}
		return b.writer.AddSummary(&p)
	case "save_subtitle":
		var p struct {
			Bvid     string `json:"bvid"`
			Cid      string `json:"cid"`
			Lang     string `json:"lang"`
			LangDoc  string `json:"lang_doc"`
			Format   string `json:"format"`
			FilePath string `json:"file_path"`
			Content  string `json:"content"`
			Model    string `json:"model"`
		}
		if err := json.Unmarshal(o.Params, &p); err != nil {
			return err
		}
		if p.Bvid == "" || p.Bvid == "." || p.Bvid == ".." || sanitizeID(p.Bvid) != p.Bvid {
			return fmt.Errorf("invalid subtitle video identity")
		}
		// 允许插件直接传 content，由核心落盘
		if p.FilePath == "" && p.Content != "" {
			// 需要知道 dataDir；通过 ctx
			dir, err := archivepath.Resolve(b.ctx.DataDir, filepath.ToSlash(filepath.Join("derived", sanitizeID(p.Bvid))))
			if err != nil {
				return err
			}
			_ = os.MkdirAll(dir, 0o755)
			ext := "srt"
			if p.Format == "vtt" {
				ext = "vtt"
			}
			path := filepath.Join(dir, fmt.Sprintf("%s-%s.%s.%s", sanitizeID(p.Cid), sanitizeID(p.Lang), origin2short(origin), ext))
			if _, err := fileio.WriteBytes(path, []byte(p.Content)); err != nil {
				return err
			}
			p.FilePath = path
		}
		if p.FilePath == "" {
			return fmt.Errorf("file_path 或 content 必填")
		}
		key, err := archivepath.Key(b.ctx.DataDir, p.FilePath)
		if err != nil || !strings.HasPrefix(key, "derived/") {
			return fmt.Errorf("plugin subtitles must be inside derived/")
		}
		if _, err = archivepath.Resolve(b.ctx.DataDir, key); err != nil {
			return err
		}
		p.FilePath = key
		var cid int64
		fmt.Sscanf(p.Cid, "%d", &cid)
		return b.writer.UpsertSubtitle(&store.Subtitle{
			Bvid: p.Bvid, Cid: cid, Lang: p.Lang, LangDoc: p.LangDoc,
			Origin: origin, Format: orDefaultStr(p.Format, "srt"),
			FilePath: p.FilePath, Model: p.Model, CreatedAt: store.Now(),
		})
	case "save_tag":
		var p struct {
			Bvid string   `json:"bvid"`
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(o.Params, &p); err != nil {
			return err
		}
		return b.writer.AddTags(p.Bvid, p.Tags, origin)
	case "save_relation":
		var p store.Relation
		if err := json.Unmarshal(o.Params, &p); err != nil {
			return err
		}
		p.ID, p.Origin, p.CreatedAt = 0, origin, store.Now()
		if d, ok := ctx.Value(deliveryContext{}).(deliveryOperation); ok {
			p.DeliveryID = d.id
			p.OpIndex = d.index
		}
		return b.writer.AddRelation(&p)
	case "save_embedding":
		var p struct {
			EntityType string    `json:"entity_type"`
			EntityID   string    `json:"entity_id"`
			Model      string    `json:"model"`
			Vec        []float32 `json:"vec"`
		}
		if err := json.Unmarshal(o.Params, &p); err != nil {
			return err
		}
		return b.writer.AddEmbedding(p.EntityType, p.EntityID, p.Model, p.Vec, origin)
	}
	return fmt.Errorf("未知 op %q", o.Op)
}

// Manifests 返回当前注册的插件清单。
func (b *Bus) Manifests() []*Manifest {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]*Manifest, 0, len(b.manifest))
	for _, m := range b.manifest {
		out = append(out, m)
	}
	return out
}

func origin2short(origin string) string {
	for i := 0; i < len(origin); i++ {
		if origin[i] == ':' {
			return origin[i+1:]
		}
	}
	return origin
}

func orDefaultStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func sanitizeID(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "unknown"
	}
	return string(out)
}

func (b *Bus) Cancel() {
	if b.cancel != nil {
		b.cancel()
	}
}

type deliveryContext struct{}
type deliveryOperation struct {
	id    int64
	index int
}

// Deliver executes one recorded subscription. Successful append operations are
// deduplicated transactionally by delivery ID and output line number.
func (b *Bus) Deliver(pluginID string, deliveryID, eventID int64, event string, payload map[string]any) error {
	b.mu.RLock()
	m := b.manifest[pluginID]
	b.mu.RUnlock()
	if m == nil {
		return fmt.Errorf("plugin %s is unavailable", pluginID)
	}
	rows, err := b.st.ListPlugins()
	if err != nil {
		return err
	}
	var row *store.PluginRow
	for _, r := range rows {
		if r.ID == pluginID {
			row = r
			break
		}
	}
	if row == nil || !row.Enabled {
		return fmt.Errorf("plugin %s is disabled", pluginID)
	}
	select {
	case b.processSlots <- struct{}{}:
	case <-b.lifecycle.Done():
		return b.lifecycle.Err()
	}
	defer func() { <-b.processSlots }()
	start := time.Now()
	err = b.execPlugin(m, event, payload, mergeConfig(m.Config, row.ConfigJSON), deliveryID, eventID)
	run := &store.PluginRun{PluginID: pluginID, Event: event, DurationMs: time.Since(start).Milliseconds(), CreatedAt: store.Now(), Ok: err == nil}
	if err != nil {
		run.Error = err.Error()
	}
	if auditErr := b.st.AddPluginRun(run); auditErr != nil {
		return errors.Join(err, auditErr)
	}
	return err
}
