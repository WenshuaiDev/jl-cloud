package adapter

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jl-cloud/poc-tsdb/gen"
)

// Timescale 适配器。
// schema：超表 points(series text, ts timestamptz, value double, quality int)，
// 主键 (series, ts) —— Timescale 要求唯一约束必须包含分区列 ts，此处满足。
type Timescale struct {
	pool *pgxpool.Pool
	dsn  string
}

func NewTimescale(dsn string) *Timescale { return &Timescale{dsn: dsn} }

func (t *Timescale) Name() string { return "timescaledb" }

func (t *Timescale) Connect() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := pgxpool.New(ctx, t.dsn)
	if err != nil {
		return err
	}
	t.pool = p
	return t.Reset()
}

func (t *Timescale) Reset() error {
	ctx := context.Background()
	stmts := []string{
		`DROP TABLE IF EXISTS points`,
		`CREATE TABLE points(
			series text NOT NULL,
			ts timestamptz NOT NULL,
			value double precision,
			quality integer,
			PRIMARY KEY(series, ts)
		)`,
		`SELECT create_hypertable('points','ts')`,
	}
	for _, s := range stmts {
		if _, err := t.pool.Exec(ctx, s); err != nil {
			return fmt.Errorf("exec %q: %w", s, err)
		}
	}
	return nil
}

func (t *Timescale) Close() error {
	t.pool.Close()
	return nil
}

func ts2time(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func (t *Timescale) WriteNaive(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "plain INSERT（无冲突处理），遇重复键即报错"}
	ctx := context.Background()
	for _, chunk := range ChunkPoints(batch, 2000) {
		n, err := t.insertChunk(ctx, chunk, "")
		res.Affected += n
		if err != nil && res.Err == nil {
			res.Err = err
			res.ErrString = trunc(err.Error(), 200)
			break // 朴素路径遇错即停，模拟未做幂等设计的写入方
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func (t *Timescale) insertChunk(ctx context.Context, chunk []gen.Point, suffix string) (int, error) {
	var sb strings.Builder
	sb.WriteString("INSERT INTO points(series,ts,value,quality) VALUES ")
	args := make([]interface{}, 0, len(chunk)*4)
	for i, p := range chunk {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d)", i*4+1, i*4+2, i*4+3, i*4+4)
		args = append(args, p.Series, ts2time(p.Time), p.Value, int32(p.Quality))
	}
	sb.WriteString(suffix)
	tag, err := t.pool.Exec(ctx, sb.String(), args...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// WriteFWW：首值不可变路径。
// 机制：INSERT ... ON CONFLICT (series,ts) DO NOTHING —— 唯一约束保证同键不覆盖，
// RowsAffected 直接给出真实插入数，差值即被跳过数。
func (t *Timescale) WriteFWW(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "INSERT ... ON CONFLICT (series,ts) DO NOTHING（单 roundtrip/批，无额外读）"}
	ctx := context.Background()
	for _, chunk := range ChunkPoints(batch, 2000) {
		n, err := t.insertChunk(ctx, chunk, " ON CONFLICT (series,ts) DO NOTHING")
		res.Affected += n
		if err != nil && res.Err == nil {
			res.Err = err
			res.ErrString = trunc(err.Error(), 200)
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// DetectConflicts：VALUES-join 一次性比对，单 roundtrip。
// 这是写入侧冲突检测的成本载体：每批额外一次 SELECT。
func (t *Timescale) DetectConflicts(batch []gen.Point) ConflictCheck {
	start := time.Now()
	chk := ConflictCheck{}
	ctx := context.Background()
	for _, chunk := range ChunkPoints(batch, 2000) {
		var sb strings.Builder
		args := make([]interface{}, 0, len(chunk)*4)
		sb.WriteString(`SELECT i.series, i.ts, i.value, p.value IS NULL AS missing,
			p.value IS DISTINCT FROM i.value AS diff
			FROM (VALUES `)
		for i, p := range chunk {
			if i > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, "($%d::text,$%d::timestamptz,$%d::float8,$%d::int4)", i*4+1, i*4+2, i*4+3, i*4+4)
			args = append(args, p.Series, ts2time(p.Time), p.Value, int32(p.Quality))
		}
		sb.WriteString(`) AS i(series,ts,value,quality)
			LEFT JOIN points p ON p.series=i.series AND p.ts=i.ts`)
		rows, err := t.pool.Query(ctx, sb.String(), args...)
		if err != nil {
			fmt.Printf("DetectConflicts query error: %v\n", err)
			continue
		}
		for rows.Next() {
			var s string
			var ts time.Time
			var v float64
			var missing, diff bool
			if rows.Scan(&s, &ts, &v, &missing, &diff) != nil {
				continue
			}
			chk.Checked++
			switch {
			case missing:
				chk.NotFound++
			case diff:
				chk.Conflicts++
			default:
				chk.Duplicates++
			}
		}
		rows.Close()
	}
	chk.DurationMs = time.Since(start).Milliseconds()
	return chk
}

func (t *Timescale) CountAt(series string, ts int64) (int, error) {
	var n int
	err := t.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM points WHERE series=$1 AND ts=$2", series, ts2time(ts)).Scan(&n)
	return n, err
}

func (t *Timescale) ReadAt(series string, ts int64) ([]gen.Point, error) {
	rows, err := t.pool.Query(context.Background(),
		"SELECT series, (extract(epoch from ts)*1000)::bigint, value, quality FROM points WHERE series=$1 AND ts=$2",
		series, ts2time(ts))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

func (t *Timescale) CountSeries(series string) (int64, error) {
	var n int64
	err := t.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM points WHERE series=$1", series).Scan(&n)
	return n, err
}

func (t *Timescale) CountAll() (int64, error) {
	var n int64
	err := t.pool.QueryRow(context.Background(), "SELECT count(*) FROM points").Scan(&n)
	return n, err
}

func (t *Timescale) QueryRange(series string, startMs, endMs int64) ([]gen.Point, error) {
	rows, err := t.pool.Query(context.Background(),
		"SELECT series, (extract(epoch from ts)*1000)::bigint, value, quality FROM points WHERE series=$1 AND ts BETWEEN $2 AND $3 ORDER BY ts",
		series, ts2time(startMs), ts2time(endMs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

func (t *Timescale) QueryLatest(series string) (gen.Point, error) {
	var p gen.Point
	err := t.pool.QueryRow(context.Background(),
		"SELECT series, (extract(epoch from ts)*1000)::bigint, value, quality FROM points WHERE series=$1 ORDER BY ts DESC LIMIT 1",
		series).Scan(&p.Series, &p.Time, &p.Value, &p.Quality)
	return p, err
}

func (t *Timescale) QueryAvgMulti(series []string, startMs, endMs int64) (map[string]float64, error) {
	rows, err := t.pool.Query(context.Background(),
		"SELECT series, avg(value) FROM points WHERE series = ANY($1) AND ts BETWEEN $2 AND $3 GROUP BY series",
		series, ts2time(startMs), ts2time(endMs))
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

func (t *Timescale) StorageBytes() (int64, error) {
	var n int64
	err := t.pool.QueryRow(context.Background(),
		`SELECT COALESCE(sum(pg_total_relation_size(c.oid)),0)
		 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
		 WHERE c.relname LIKE 'points%' OR c.relname LIKE '\_hyper%'`).Scan(&n)
	return n, err
}

func scanRows(rows interface {
	Next() bool
	Scan(...interface{}) error
}) ([]gen.Point, error) {
	out := []gen.Point{}
	for rows.Next() {
		var p gen.Point
		var q int32
		if err := rows.Scan(&p.Series, &p.Time, &p.Value, &q); err != nil {
			return nil, err
		}
		p.Quality = uint32(q)
		out = append(out, p)
	}
	return out, nil
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
