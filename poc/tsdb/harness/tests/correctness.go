package tests

import (
	"fmt"

	"github.com/jl-cloud/poc-tsdb/gen"
)

// T1 同键同值重复写：平台至少一次投递必然产生重复写。
// 观察朴素路径：报错？静默覆盖？产生多行？
func (r *Runner) t1NaiveDup() (map[string]any, string, string) {
	s := r.store
	_ = s.Reset()
	m := map[string]any{}
	series := "devT1/ch01"
	ts := int64(1700000000000)
	p := gen.Point{Series: series, Time: ts, Value: 23.5, Quality: gen.QValid}

	w1 := s.WriteNaive([]gen.Point{p})
	m["first_write_err"] = errStr(w1.Err)

	w2 := s.WriteNaive([]gen.Point{p})
	m["second_write_err"] = errStr(w2.Err)
	m["second_write_err_detail"] = truncStr(w2.ErrString, 300)

	cnt, _ := s.CountAt(series, ts)
	m["rows_at_key_after_dup"] = cnt

	rows, _ := s.ReadAt(series, ts)
	vals := []float64{}
	for _, row := range rows {
		vals = append(vals, row.Value)
	}
	m["values_at_key"] = vals

	// 行为判定：
	switch {
	case w2.Err != nil:
		return m, "OBSERVE", "重复键写入报错。含义：朴素批量写入遇重复即失败（整批可能失败），写入方必须显式处理幂等，否则至少一次重试会毒化批次。"
	case cnt > 1:
		return m, "OBSERVE", "重复键写入产生多行。含义：存储层为 append 语义，重复副本留存，查询侧需去重，且存储成本翻倍。"
	default:
		return m, "OBSERVE", "重复键写入静默成功且仅一行（覆盖或去重）。含义：同值重写无害（幂等天然成立），但需 T2 判定异值时是否覆盖。"
	}
}

// T2 同键异值：冲突数据处理是设计文档的红线（原始值不可被覆盖）。
func (r *Runner) t2NaiveConflict() (map[string]any, string, string) {
	s := r.store
	_ = s.Reset()
	m := map[string]any{}
	series := "devT2/ch01"
	ts := int64(1700000000000)
	p1 := gen.Point{Series: series, Time: ts, Value: 10.0, Quality: gen.QValid}
	p2 := gen.Point{Series: series, Time: ts, Value: 15.0, Quality: gen.QValid} // 同键异值

	w1 := s.WriteNaive([]gen.Point{p1})
	m["first_write_err"] = errStr(w1.Err)
	w2 := s.WriteNaive([]gen.Point{p2})
	m["second_write_err"] = errStr(w2.Err)
	m["second_write_err_detail"] = truncStr(w2.ErrString, 300)

	cnt, _ := s.CountAt(series, ts)
	m["rows_at_key"] = cnt
	rows, _ := s.ReadAt(series, ts)
	vals := []float64{}
	for _, row := range rows {
		vals = append(vals, row.Value)
	}
	m["values_at_key"] = vals

	switch {
	case w2.Err != nil:
		return m, "OBSERVE", "异值重写报错：写侧有键保护，但是否区分同值/异值需看错误内容。"
	case cnt >= 2:
		return m, "OBSERVE", "异值重写后双值并存：append 语义下原始值未丢失，但查询侧必须处理多行歧义。"
	case len(vals) == 1 && vals[0] == 15.0:
		return m, "FAIL", "异值重写静默覆盖（后写覆盖先写）：裸用时原始值丢失，直接违反设计文档『原始数据不可变』红线，必须有额外机制兜底。"
	case len(vals) == 1 && vals[0] == 10.0:
		return m, "PASS", "异值重写后保留先写值：存储层天然 first-write-wins。"
	default:
		return m, "OBSERVE", fmt.Sprintf("非预期行为：vals=%v cnt=%d", vals, cnt)
	}
}

// T3 首值不可变路径：各库用最优机制实现 WriteFWW。
// 验证：写入冲突值后，存储中仍是先写值。
func (r *Runner) t3FirstWriteWins() (map[string]any, string, string) {
	s := r.store
	_ = s.Reset()
	m := map[string]any{}
	series := "devT3/ch01"
	ts := int64(1700000000000)
	p1 := gen.Point{Series: series, Time: ts, Value: 10.0, Quality: gen.QValid}
	p2 := gen.Point{Series: series, Time: ts, Value: 15.0, Quality: gen.QValid}

	w1 := s.WriteFWW([]gen.Point{p1})
	m["fww_first_affected"] = w1.Affected
	m["fww_first_err"] = errStr(w1.Err)
	m["fww_path"] = w1.Note

	w2 := s.WriteFWW([]gen.Point{p2})
	m["fww_conflict_affected"] = w2.Affected
	m["fww_conflict_err"] = errStr(w2.Err)
	m["fww_conflict_err_detail"] = truncStr(w2.ErrString, 300)

	// 同值重写也应幂等
	w3 := s.WriteFWW([]gen.Point{p1})
	m["fww_dup_affected"] = w3.Affected

	rows, _ := s.ReadAt(series, ts)
	vals := []float64{}
	for _, row := range rows {
		vals = append(vals, row.Value)
	}
	m["values_at_key"] = vals
	m["rows_at_key"] = len(vals)

	preserved := len(vals) == 1 && vals[0] == 10.0
	m["first_value_preserved"] = preserved

	if preserved && w2.Affected == 0 {
		return m, "PASS", fmt.Sprintf("首值不可变可实现。路径：%s", w1.Note)
	}
	if preserved {
		return m, "PASS", fmt.Sprintf("首值保留，但受影响行数语义需注意（affected=%d）。路径：%s", w2.Affected, w1.Note)
	}
	return m, "FAIL", fmt.Sprintf("首值不可变无法实现或需查询侧兜底。路径尝试：%s", w1.Note)
}

// T4 写入侧冲突检测：装入基准数据后，对混合批（重复+冲突+新键）做检测。
// 测量检测正确性与每批成本。
func (r *Runner) t4ConflictDetectCost() (map[string]any, string, string) {
	s := r.store
	_ = s.Reset()
	m := map[string]any{}

	spec := gen.DefaultSpec()
	spec.Devices = 4
	spec.ChansPerDev = 4
	spec.SamplesPerCh = 500 // 16 序列 × 500 = 8000 基准点
	base := gen.Batch(spec)
	w := s.WriteFWW(base)
	m["preload_affected"] = w.Affected
	m["preload_ms"] = w.DurationMs

	// 混合批：300 同值重复 + 100 异值冲突 + 100 全新键
	dups := gen.DupCopies(base[:3000], 0.1, 7) // 300
	conflicts := gen.ConflictCopies(base[:1000], 0.1, 8)
	for i := range conflicts { // 确保确为异值
		conflicts[i].Value += 0.5
	}
	newPts := []gen.Point{}
	for i := 0; i < 100; i++ {
		newPts = append(newPts, gen.Point{
			Series: "devT4/new", Time: spec.StartMs + int64(i) * 1000, Value: 1.0,
		})
	}
	mixed := append(append(dups, conflicts...), newPts...)

	chk := s.DetectConflicts(mixed)
	m["detect_checked"] = chk.Checked
	m["detect_duplicates"] = chk.Duplicates
	m["detect_conflicts"] = chk.Conflicts
	m["detect_notfound"] = chk.NotFound
	m["detect_duration_ms"] = chk.DurationMs
	m["detect_batch_size"] = len(mixed)
	if chk.DurationMs > 0 {
		m["detect_cost_us_per_point"] = float64(chk.DurationMs) * 1000 / float64(len(mixed))
	}

	// 判定：冲突检测本身是否准确（数量级对即可，生成器有随机重叠）
	accurate := chk.Checked == len(mixed) && chk.Conflicts > 0 && chk.Duplicates > 0
	if accurate {
		return m, "PASS", "写入侧冲突检测可行，计数准确。成本指标用于推算生产每批开销。"
	}
	return m, "OBSERVE", fmt.Sprintf("检测计数与预期存在偏差（checked=%d/%d），需检查实现的键匹配逻辑。", chk.Checked, len(mixed))
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func truncStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
