package tests

import (
	"fmt"
	"sort"
	"time"

	"github.com/jl-cloud/poc-tsdb/gen"
)

func perfSpec() gen.Spec {
	s := gen.DefaultSpec()
	s.Devices = 20
	s.ChansPerDev = 8
	s.SamplesPerCh = 2000 // 160 序列 × 2000 = 320k 点
	return s
}

// T5 乱序写入代价：分别测量顺序写与完全打散写的吞吐。
func (r *Runner) t5OutOfOrderCost() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	spec.SamplesPerCh = 1000 // 160k 点每轮
	batch := gen.Batch(spec)

	_ = s.Reset()
	wIn := s.WriteNaive(batch)
	m["in_order_ms"] = wIn.DurationMs
	m["in_order_pts_per_sec"] = rate(len(batch), wIn.DurationMs)
	m["in_order_err"] = errStr(wIn.Err)

	_ = s.Reset()
	shuffled := gen.Shuffle(batch, 99)
	wOut := s.WriteNaive(shuffled)
	m["shuffled_ms"] = wOut.DurationMs
	m["shuffled_pts_per_sec"] = rate(len(shuffled), wOut.DurationMs)
	m["shuffled_err"] = errStr(wOut.Err)

	if wIn.DurationMs > 0 && wOut.DurationMs > 0 {
		m["slowdown_ratio"] = round2(float64(wOut.DurationMs) / float64(wIn.DurationMs))
	}

	cnt, _ := s.CountAll()
	m["rows_after_shuffled"] = cnt
	m["rows_expected"] = len(batch)

	if cnt != int64(len(batch)) {
		return m, "OBSERVE", fmt.Sprintf("乱序写入后行数 %d ≠ 写入点数 %d，存在覆盖/丢失/重复，需结合 T1/T2 结论解读。", cnt, len(batch))
	}
	return m, "OBSERVE", "对比顺序/乱序吞吐比值。乱序是补传与边缘场景的常态，比值 >2x 视为显著代价。"
}

// T6 补传写入：先写"新"数据，再写 1 小时前的缺口数据。
func (r *Runner) t6Backfill() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	spec.SamplesPerCh = 1000
	main := gen.Batch(spec)

	_ = s.Reset()
	wMain := s.WriteNaive(main)
	m["main_write_ms"] = wMain.DurationMs
	m["main_pts_per_sec"] = rate(len(main), wMain.DurationMs)

	// 补传：比主批次早 500 个采样点的缺口
	bfSpec := spec
	backfill := gen.BackfillBatch(bfSpec, 500)
	wBf := s.WriteNaive(backfill)
	m["backfill_write_ms"] = wBf.DurationMs
	m["backfill_pts_per_sec"] = rate(len(backfill), wBf.DurationMs)
	m["backfill_err"] = errStr(wBf.Err)

	if wMain.DurationMs > 0 && wBf.DurationMs > 0 {
		m["backfill_vs_main_ratio"] = round2(float64(wBf.DurationMs) / float64(wMain.DurationMs) * float64(len(main)) / float64(len(backfill)))
	}

	cnt, _ := s.CountAll()
	m["rows_total"] = cnt
	m["expected_total"] = len(main) + len(backfill)
	return m, "OBSERVE", "补传写入吞吐与主写入对比。比值折算为同点数口径，>1.5x 说明旧数据写入存在显著惩罚。"
}

// T7 qualityMask 开销：全 0 质量码 vs 混合质量码的存储对比。
func (r *Runner) t7QualityOverhead() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	batch := gen.Batch(spec)

	_ = s.Reset()
	s.WriteNaive(batch)
	sz0, _ := s.StorageBytes()
	m["storage_bytes_quality_zero"] = sz0
	m["bytes_per_point_zero"] = round2(float64(sz0) / float64(len(batch)))

	// 混合质量码：模拟真实场景 —— 大部分 VALID，少量带标记
	mixed := make([]gen.Point, len(batch))
	copy(mixed, batch)
	for i := range mixed {
		switch {
		case i%97 == 0:
			mixed[i].Quality = gen.QRetransmitted
		case i%89 == 0:
			mixed[i].Quality = gen.QOutOfOrder
		case i%53 == 0:
			mixed[i].Quality = 1 << 10 // LATE
		default:
			mixed[i].Quality = gen.QValid
		}
	}
	_ = s.Reset()
	s.WriteNaive(mixed)
	sz1, _ := s.StorageBytes()
	m["storage_bytes_quality_mixed"] = sz1
	m["bytes_per_point_mixed"] = round2(float64(sz1) / float64(len(mixed)))
	if sz0 > 0 {
		m["overhead_ratio"] = round2(float64(sz1) / float64(sz0))
	}
	return m, "OBSERVE", "qualityMask 列在全 0（高压缩）与混合分布下的存储对比。注：未压缩的baseline差异接近常数，列存压缩库差异会放大。"
}

// T8 规模存储效率：较大批量写入后测 bytes/point。
func (r *Runner) t8StorageEfficiency() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	spec.SamplesPerCh = 20000 // 160 序列 × 20000 = 3.2M 点
	batch := gen.Batch(spec)

	_ = s.Reset()
	start := time.Now()
	w := s.WriteNaive(batch)
	m["write_ms"] = w.DurationMs
	m["write_pts_per_sec"] = rate(len(batch), w.DurationMs)
	m["write_err"] = errStr(w.Err)
	m["points"] = len(batch)
	_ = start

	sz, _ := s.StorageBytes()
	m["storage_bytes"] = sz
	if len(batch) > 0 {
		m["bytes_per_point"] = round2(float64(sz) / float64(len(batch)))
	}
	cnt, _ := s.CountAll()
	m["rows_in_db"] = cnt

	return m, "OBSERVE", "默认配置（未调压缩/分层）的存储效率基线。Timescale 需单独评估开启压缩后的数字。"
}

// T9 查询延迟：在 T8 数据基础上测量三种典型查询。
func (r *Runner) t9QueryLatency() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	spec.SamplesPerCh = 20000
	// 确保数据存在（T8 刚写过则跳过重建）
	cnt, _ := s.CountAll()
	if cnt < 1000000 {
		batch := gen.Batch(spec)
		_ = s.Reset()
		s.WriteNaive(batch)
	}
	series := spec.Series()
	one := series[0]
	startMs := spec.StartMs
	endMs := spec.StartMs + int64(spec.SamplesPerCh)*spec.IntervalMs

	// 1. 单序列全范围扫描
	lat1 := []int64{}
	for i := 0; i < 21; i++ {
		t0 := time.Now()
		pts, err := s.QueryRange(one, startMs, endMs)
		_ = pts
		if err != nil {
			m["range_err"] = err.Error()
			break
		}
		lat1 = append(lat1, time.Since(t0).Milliseconds())
	}
	m["range_p50_ms"], m["range_p99_ms"] = percentile(lat1)

	// 2. 最新值查询
	lat2 := []int64{}
	for i := 0; i < 51; i++ {
		t0 := time.Now()
		_, err := s.QueryLatest(series[i%len(series)])
		if err != nil {
			m["latest_err"] = err.Error()
			break
		}
		lat2 = append(lat2, time.Since(t0).Microseconds())
	}
	p50us, p99us := percentile(lat2)
	m["latest_p50_us"] = p50us
	m["latest_p99_us"] = p99us

	// 3. 16 序列聚合
	lat3 := []int64{}
	for i := 0; i < 21; i++ {
		t0 := time.Now()
		_, err := s.QueryAvgMulti(series[:16], startMs, endMs)
		if err != nil {
			m["agg_err"] = err.Error()
			break
		}
		lat3 = append(lat3, time.Since(t0).Milliseconds())
	}
	m["agg16_p50_ms"], m["agg16_p99_ms"] = percentile(lat3)

	return m, "OBSERVE", "笔记本单机指标的相对参照，非生产容量结论。关注各库间的数量级差异。"
}

func rate(points int, ms int64) int64 {
	if ms <= 0 {
		return int64(points) * 1000
	}
	return int64(points) * 1000 / ms
}

func percentile(lat []int64) (int64, int64) {
	if len(lat) == 0 {
		return 0, 0
	}
	cp := make([]int64, len(lat))
	copy(cp, lat)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	p50 := cp[len(cp)/2]
	p99idx := int(float64(len(cp)) * 0.99)
	if p99idx >= len(cp) {
		p99idx = len(cp) - 1
	}
	return p50, cp[p99idx]
}

func round2(f float64) float64 {
	return float64(int(f*100)) / 100
}


// T10 写入路径成本对比：朴素写 vs FWW 写（全部新键场景）。
// 量化各库为首值不可变支付的写入吞吐代价。
func (r *Runner) t10WritePathCost() (map[string]any, string, string) {
	s := r.store
	m := map[string]any{}
	spec := perfSpec()
	spec.SamplesPerCh = 1000
	batch := gen.Batch(spec)

	_ = s.Reset()
	wN := s.WriteNaive(batch)
	m["naive_ms"] = wN.DurationMs
	m["naive_pts_per_sec"] = rate(len(batch), wN.DurationMs)

	_ = s.Reset()
	wF := s.WriteFWW(batch)
	m["fww_ms"] = wF.DurationMs
	m["fww_pts_per_sec"] = rate(len(batch), wF.DurationMs)
	m["fww_path"] = wF.Note
	m["fww_err"] = errStr(wF.Err)

	cnt, _ := s.CountAll()
	m["rows_after_fww"] = cnt
	m["rows_expected"] = len(batch)

	if wN.DurationMs > 0 && wF.DurationMs > 0 {
		m["fww_cost_ratio"] = round2(float64(wF.DurationMs) / float64(wN.DurationMs))
	}
	return m, "OBSERVE", "全部新键场景下 FWW 相对朴素写的吞吐比。该比值是为首值不可变支付的常驻写入税。"
}
