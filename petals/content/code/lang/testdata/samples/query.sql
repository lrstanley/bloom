-- users
SELECT u.id, count(*) AS n, 'it''s' || "Name"
FROM users u LEFT JOIN orders o ON o.user_id = u.id
WHERE u.created_at > now() - interval '1 day' AND u.x IS NOT NULL
/* block
*/ LIMIT 10.5;
create table t (id bigserial primary key, name varchar(20) default 'x');
