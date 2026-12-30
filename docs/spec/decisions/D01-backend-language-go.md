# D01 — Backend language: Go

## Context

Need high concurrency for proxy + serialization for WARP rotation + small deployment footprint.

## Options

Go, Python, Rust.

## Decision

Go.

## Rationale

Goroutines + mutex are lightweight for the request-path rotation; static binary deployment; mature JSON:API + OpenAPI codegen; `warp-cli` serialization is natural with mutex.
