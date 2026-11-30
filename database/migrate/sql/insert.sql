SET SESSION cte_max_recursion_depth = 60000;

INSERT INTO url_maps (id, long_url, short_url, is_custom, expired_at)
WITH RECURSIVE seq(n) AS (
SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 50000
)
SELECT
9000000000 + n,
CONCAT(
'https://www.example.com/article/2026/11/loadtest',
LPAD(n, 8, '0'),
'?from=bench&utm_source=stress&utm_medium=local&id=', n,
'&ref=', MD5(n)
),
CONCAT('c', LPAD(n, 7, '0')),
0,
DATE_ADD(NOW(), INTERVAL 60 DAY)
FROM seq;

