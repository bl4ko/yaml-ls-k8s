# 2. Permissive placeholders in multi-document composite schemas

## Status

Accepted

## Context

A file with several `---` separated documents gets one schema: an `anyOf` composite of the schema of each document (`internal/schema/composite.go`). Some CRDs have no schema in the datreeio catalog and return 404. If such a document were left out of the composite, yamlls would validate it against the schemas of the other documents and report false errors.

## Decision

In `detectAndNotify` (`internal/proxy/detect.go`), a 404 for one document of a multi-document file adds the permissive `{}` schema from `Cache.PermissiveSchemaURI` to the composite, so that document always matches one branch of the `anyOf`. If no document has a real schema, the file gets no schema at all instead of a composite of only permissive schemas. Composite file names are a SHA-256 of the sorted, deduplicated schema URIs, so the same set reuses one file.

## Consequences

Documents without a known schema get no validation or completion, and do not cause false diagnostics. A file of only unknown CRDs is left without a new assignment, so a schema the proxy assigned earlier stays.
