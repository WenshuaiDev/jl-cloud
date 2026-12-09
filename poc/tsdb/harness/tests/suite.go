// Package tests 实现 POC 实验套件。
// 实验产出结构化测量数据（JSON），结论性解读写在 poc/tsdb/RESULTS.md。
package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/jl-cloud/poc-tsdb/adapter"
)

// Experiment 是一次实验的结构化结果。
type Experiment struct {
	ID        string         `json:"id"`
	Title     string         `json:"title"`
	Metrics   map[string]any `json:"metrics"`
	Verdict   string         `json:"verdict"` // 机器可判定的结论：PASS/FAIL/OBSERVE
	Detail    string         `json:"detail"`
	ElapsedMs int64          `json:"elapsed_ms"`
}

// Report 是一个数据库的完整实验报告。
type Report struct {
	DB          string       `json:"db"`
	StartedAt   string       `json:"started_at"`
	Experiments []Experiment `json:"experiments"`
}

// Runner 执行实验并收集结果。
type Runner struct {
	store adapter.Store
	rep   Report
}

func NewRunner(s adapter.Store) *Runner {
	return &Runner{store: s, rep: Report{DB: s.Name(), StartedAt: time.Now().Format(time.RFC3339)}}
}

// run 执行单个实验并记录。
func (r *Runner) run(id, title string, fn func() (map[string]any, string, string)) {
	start := time.Now()
	metrics, verdict, detail := fn()
	if metrics == nil {
		metrics = map[string]any{}
	}
	r.rep.Experiments = append(r.rep.Experiments, Experiment{
		ID:        id,
		Title:     title,
		Metrics:   metrics,
		Verdict:   verdict,
		Detail:    detail,
		ElapsedMs: time.Since(start).Milliseconds(),
	})
	fmt.Printf("[%s] %-40s %s (%dms)\n", id, title, verdict, time.Since(start).Milliseconds())
}

// Save 将报告写入 JSON 文件。
func (r *Runner) Save(path string) error {
	data, err := json.MarshalIndent(r.rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// RunCorrectness 执行正确性语义套件（T1~T4，POC 的门槛项）。
func (r *Runner) RunCorrectness() {
	r.run("T1", "同键同值重复写：朴素路径行为", r.t1NaiveDup)
	r.run("T2", "同键异值写入：朴素路径行为（覆盖/报错/并存）", r.t2NaiveConflict)
	r.run("T3", "首值不可变（first-write-wins）实现路径验证", r.t3FirstWriteWins)
	r.run("T4", "写入侧冲突检测的成本与正确性", r.t4ConflictDetectCost)
}

// RunPerf 执行写入/查询/存储开销套件（T5~T9）。
func (r *Runner) RunPerf() {
	r.run("T5", "乱序写入代价：顺序 vs 打散", r.t5OutOfOrderCost)
	r.run("T6", "补传写入：新数据存在时写旧数据", r.t6Backfill)
	r.run("T7", "per-point qualityMask 存储开销", r.t7QualityOverhead)
	r.run("T8", "规模存储效率（bytes/point）", r.t8StorageEfficiency)
	r.run("T9", "查询延迟：范围/最新值/多序列聚合", r.t9QueryLatency)
	r.run("T10", "写入路径成本：朴素 vs 首值不可变", r.t10WritePathCost)
}
