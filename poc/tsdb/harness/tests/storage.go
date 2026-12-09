package tests

import (
	"github.com/jl-cloud/poc-tsdb/gen"
)

// RunStorageOnly 只做存储装载：reset 后写入 T8 规模数据集。
// 存储尺寸在容器外以 du 测量（TSDB 无统一 SQL 尺寸接口）。
func (r *Runner) RunStorageLoad() {
	r.run("S1", "存储测量装载（3.2M 点）", func() (map[string]any, string, string) {
		s := r.store
		m := map[string]any{}
		spec := gen.DefaultSpec()
		spec.Devices = 20
		spec.ChansPerDev = 8
		spec.SamplesPerCh = 20000 // 3.2M 点
		batch := gen.Batch(spec)
		_ = s.Reset()
		w := s.WriteNaive(batch)
		m["write_ms"] = w.DurationMs
		m["points"] = len(batch)
		cnt, _ := s.CountAll()
		m["rows_in_db"] = cnt
		return m, "OBSERVE", "装载完成，外部 du 测量"
	})
}
