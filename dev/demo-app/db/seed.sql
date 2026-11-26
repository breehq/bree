CREATE DATABASE demo;
\c demo
CREATE TABLE widgets (id bigint PRIMARY KEY, name text NOT NULL);
INSERT INTO widgets SELECT g, 'widget ' || g FROM generate_series(1, 50000) g;
