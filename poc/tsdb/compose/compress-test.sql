-- TimescaleDB 压缩实验：对 T8 数据集的 3.2M 点启用压缩并对比存储
-- 生产推荐配置：按 series 分段、按 ts 排序
ALTER TABLE points SET (
  timescaledb.compress,
  timescaledb.compress_segmentby = 'series',
  timescaledb.compress_orderby = 'ts'
);

-- 压缩所有既有 chunk
SELECT chunk_name, pg_size_pretty(pg_total_relation_size(chunk_name::regclass)) AS before_size
FROM timescaledb_information.chunks WHERE hypertable_name='points' ORDER BY chunk_name LIMIT 3;

SELECT count(*) AS chunks_before FROM timescaledb_information.chunks WHERE hypertable_name='points';
