# 3. Wrap CRD schemas with the core ObjectMeta schema

## Status

Accepted

## Context

CRD schemas from the datreeio catalog define `metadata` as `{"type": "object"}` without properties, so yamlls offers no completion or validation for `name`, `namespace`, `labels`, `annotations`, and the other ObjectMeta fields.

## Decision

`Cache.EnsureCRD` (`internal/schema/cache.go`) downloads the core `pod-v1.json` standalone-strict schema for the configured Kubernetes version once, takes its `properties.metadata`, and writes a copy of the CRD schema with that ObjectMeta as `properties.metadata` to `*_wrapped.json` next to the raw schema. Any failure falls back to the raw CRD schema.

## Consequences

CRD documents get the same metadata completion as core resources. The first CRD lookup also downloads the Pod schema, and the wrapped files use the ObjectMeta of the configured Kubernetes version. If the Pod schema fetch fails, the failure is remembered until the process restarts and every CRD uses its raw schema.
