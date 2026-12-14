-- +goose Up
CREATE TABLE test_table (
    id INT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS test_table;
