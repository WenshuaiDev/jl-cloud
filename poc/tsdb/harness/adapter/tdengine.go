package adapter

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "github.com/taosdata/driver-go/v3/taosWS"
	"github.com/jl-cloud/poc-tsdb/gen"
)

// TDengine 适配器。
// schema：超表 points(ts, val, quality)，tag 为 series_key；每序列一子表。
// 已知行为（实证）：3.x 重复 ts 覆盖写（last-write-wins），无 UPDATE 选项。
type TDengine struct {
	db  *sql.DB
	dsn string
}

func NewTDengineStore(dsn string) *TDengine { return &TDengine{dsn: dsn} }

func (t *TDengine) Name() string { return "tdengine" }

func (t *TDengine) Connect() error {
	db, err := sql.Open("taosWS", t.dsn)
	if err != nil {
		return err
	}
	t.db = db
	// 建库（不加数据库名到 DSN，先建库）
	if _, err := t.db.Exec("CREATE DATABASE IF NOT EXISTS poc KEEP 3650d PRECISION 'ms'"); err != nil {
		return fmt.Errorf("create database: %w", err)
	}
	if _, err := t.db.Exec("USE poc"); err != nil {
		return err
	}
	return t.Reset()
}

func (t *TDengine) Reset() error {
	stmts := []string{
		"DROP STABLE IF EXISTS points",
		"CREATE STABLE IF NOT EXISTS points (ts TIMESTAMP, val DOUBLE, quality INT) TAGS (series_key NCHAR(64))",
	}
	for _, s := range stmts {
		if _, err := t.db.Exec(s); err != nil {
			return fmt.Errorf("exec %q: %w", s, err)
		}
	}
	return nil
}

func (t *TDengine) Close() error { return t.db.Close() }

// tableName 将 series 映射为合法子表名。
func tableName(series string) string {
	var sb strings.Builder
	sb.WriteString("p_")
	for _, r := range series {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	return sb.String()
}

// buildMultiInsert 构造多表自动建表批量 INSERT。
func buildMultiInsert(batch []gen.Point) string {
	bySeries := map[string][]gen.Point{}
	order := []string{}
	for _, p := range batch {
		if _, ok := bySeries[p.Series]; !ok {
			order = append(order, p.Series)
		}
		bySeries[p.Series] = append(bySeries[p.Series], p)
	}
	sort.Strings(order)
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	first := true
	for _, series := range order {
		pts := bySeries[series]
		sort.Slice(pts, func(i, j int) bool { return pts[i].Time < pts[j].Time })
		if !first {
			sb.WriteByte(' ')
		}
		first = false
		fmt.Fprintf(&sb, "%s USING points TAGS('%s') VALUES ", tableName(series), series)
		for i, p := range pts {
			if i > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, "(%d,%v,%d)", p.Time, p.Value, p.Quality)
		}
	}
	return sb.String()
}

func (t *TDengine) WriteNaive(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "多表 USING 自动建表批量 INSERT（无冲突处理）"}
	for _, chunk := range ChunkPoints(batch, 500) {
		tag, err := t.db.Exec(buildMultiInsert(chunk))
		if err != nil {
			if res.Err == nil {
				res.Err = err
				res.ErrString = trunc(err.Error(), 200)
			}
			continue
		}
		n, _ := tag.RowsAffected()
		res.Affected += int(n)
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// WriteFWW：TDengine 3.x 无存储层首值不可变机制（实证：覆盖写）。
// 最优可实现路径 = 应用侧读前检测：先查已存在的 ts，仅插入缺失键。
// 注意：该路径存在 check-then-act 竞态（并发写同键仍可能覆盖），成本显著，
// 这些局限本身就是 POC 结论。
func (t *TDengine) WriteFWW(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "应用侧读前检测（SELECT 已存在键→仅插缺失）+ 批量 INSERT；存在竞态"}
	var toInsert []gen.Point
	// 按 series 分组查存在性
	bySeries := map[string][]gen.Point{}
	for _, p := range batch {
		bySeries[p.Series] = append(bySeries[p.Series], p)
	}
	for series, pts := range bySeries {
		exist := map[int64]bool{}
		for _, chunk := range ChunkPoints(pts, 500) {
			tsList := make([]string, len(chunk))
			for i, p := range chunk {
				tsList[i] = fmt.Sprintf("%d", p.Time)
			}
			query := fmt.Sprintf("SELECT ts FROM %s WHERE ts IN (%s)", tableName(series), strings.Join(tsList, ","))
			rows, err := t.db.Query(query)
			if err != nil {
				continue // 表不存在等错误视为无已存在键
			}
			for rows.Next() {
				var ts time.Time
				if rows.Scan(&ts) == nil {
					exist[ts.UnixMilli()] = true
				}
			}
			rows.Close()
		}
		for _, p := range pts {
			if !exist[p.Time] {
				toInsert = append(toInsert, p)
			}
		}
	}
	if len(toInsert) > 0 {
		w := t.WriteNaive(toInsert)
		res.Affected = w.Affected
		res.Err = w.Err
		res.ErrString = w.ErrString
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// DetectConflicts：按序列批量查已存储值并比对。
func (t *TDengine) DetectConflicts(batch []gen.Point) ConflictCheck {
	start := time.Now()
	chk := ConflictCheck{}
	bySeries := map[string][]gen.Point{}
	for _, p := range batch {
		bySeries[p.Series] = append(bySeries[p.Series], p)
	}
	for series, pts := range bySeries {
		stored := map[int64]float64{}
		for _, chunk := range ChunkPoints(pts, 500) {
			tsList := make([]string, len(chunk))
			for i, p := range chunk {
				tsList[i] = fmt.Sprintf("%d", p.Time)
			}
			query := fmt.Sprintf("SELECT ts, val FROM %s WHERE ts IN (%s)", tableName(series), strings.Join(tsList, ","))
			rows, err := t.db.Query(query)
			if err != nil {
				continue
			}
			for rows.Next() {
				var ts time.Time
				var v float64
				if rows.Scan(&ts, &v) == nil {
					stored[ts.UnixMilli()] = v
				}
			}
			rows.Close()
		}
		for _, p := range pts {
			chk.Checked++
			v, ok := stored[p.Time]
			switch {
			case !ok:
				chk.NotFound++
			case v != p.Value:
				chk.Conflicts++
			default:
				chk.Duplicates++
			}
		}
	}
	chk.DurationMs = time.Since(start).Milliseconds()
	return chk
}

func (t *TDengine) CountAt(series string, ts int64) (int, error) {
	var n int
	err := t.db.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s WHERE ts=%d", tableName(series), ts)).Scan(&n)
	return n, err
}

func (t *TDengine) ReadAt(series string, ts int64) ([]gen.Point, error) {
	rows, err := t.db.Query(fmt.Sprintf("SELECT ts, val, quality FROM %s WHERE ts=%d", tableName(series), ts))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTDRows(rows, series)
}

func (t *TDengine) CountSeries(series string) (int64, error) {
	var n int64
	err := t.db.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s", tableName(series))).Scan(&n)
	return n, err
}

func (t *TDengine) CountAll() (int64, error) {
	var n int64
	err := t.db.QueryRow("SELECT count(*) FROM points").Scan(&n)
	return n, err
}

func (t *TDengine) QueryRange(series string, startMs, endMs int64) ([]gen.Point, error) {
	rows, err := t.db.Query(fmt.Sprintf(
		"SELECT ts, val, quality FROM %s WHERE ts>=%d AND ts<=%d ORDER BY ts",
		tableName(series), startMs, endMs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTDRows(rows, series)
}

func (t *TDengine) QueryLatest(series string) (gen.Point, error) {
	var p gen.Point
	p.Series = series
	rows, err := t.db.Query(fmt.Sprintf("SELECT ts, val, quality FROM %s ORDER BY ts DESC LIMIT 1", tableName(series)))
	if err != nil {
		return p, err
	}
	defer rows.Close()
	pts, err := scanTDRows(rows, series)
	if err != nil {
		return p, err
	}
	if len(pts) == 0 {
		return p, fmt.Errorf("no data")
	}
	return pts[0], nil
}

func (t *TDengine) QueryAvgMulti(series []string, startMs, endMs int64) (map[string]float64, error) {
	quoted := make([]string, len(series))
	for i, s := range series {
		quoted[i] = fmt.Sprintf("'%s'", s)
	}
	query := fmt.Sprintf(
		"SELECT series_key, avg(val) FROM points WHERE series_key IN (%s) AND ts>=%d AND ts<=%d PARTITION BY series_key",
		strings.Join(quoted, ","), startMs, endMs)
	rows, err := t.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var s string
		var v float64
		if err := rows.Scan(&s, &v); err == nil {
			out[s] = v
		}
	}
	return out, nil
}

func (t *TDengine) StorageBytes() (int64, error) {
	// TDengine 无 SQL 级表尺寸接口，存储测量在容器外以 du 执行，见 RESULTS.md。
	return -1, nil
}

func scanTDRows(rows *sql.Rows, series string) ([]gen.Point, error) {
	out := []gen.Point{}
	for rows.Next() {
		var ts time.Time
		var v float64
		var q int32
		if err := rows.Scan(&ts, &v, &q); err != nil {
			return nil, err
		}
		out = append(out, gen.Point{
			Series:  series,
			Time:    ts.UnixMilli(),
			Value:   v,
			Quality: uint32(q),
		})
	}
	return out, nil
}
