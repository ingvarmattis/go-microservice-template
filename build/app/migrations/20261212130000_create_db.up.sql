create schema if not exists example;

create table if not exists example.services
(
    service_name text primary key,
    created_at   timestamptz not null default now()
);
